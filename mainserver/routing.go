package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type NodeView struct {
	ID            string      `json:"server_id"`
	Type          string      `json:"type"`
	Hostname      string      `json:"hostname"`
	Address       string      `json:"address"`
	Port          int         `json:"port"`
	Scheme        string      `json:"scheme"`
	Location      string      `json:"location"`
	Latitude      float64     `json:"latitude"`
	Longitude     float64     `json:"longitude"`
	Status        string      `json:"status"`
	Load          float64     `json:"load"`
	Capacity      int         `json:"capacity"`
	Services      []string    `json:"services"`
	LastHeartbeat int64       `json:"last_heartbeat"`
	Metrics       NodeMetrics `json:"metrics"`
	Revoked       bool        `json:"revoked"`
	Self          bool        `json:"self"`
	Score         float64     `json:"score,omitempty"`
	CreatedAt     int64       `json:"created_at"`
	UpdatedAt     int64       `json:"updated_at"`
}

type Candidate struct {
	ServerID   string             `json:"server_id"`
	Type       string             `json:"type"`
	Location   string             `json:"location"`
	Status     string             `json:"status"`
	Score      float64            `json:"score"`
	DistanceKM float64            `json:"distance_km"`
	LatencyMS  float64            `json:"latency_ms"`
	Load       float64            `json:"load"`
	Capacity   int                `json:"capacity"`
	Services   []string           `json:"services"`
	Self       bool               `json:"self"`
	Reasons    map[string]float64 `json:"reasons,omitempty"`
}

type RouteRequest struct {
	Service         string
	Latitude        float64
	Longitude       float64
	HasLocation     bool
	PreferredNodeID string
	ForceNodeID     string
	Exclude         map[string]bool
	Strategy        string
}

type RouteAttempt struct {
	ServerID  string  `json:"server_id"`
	Type      string  `json:"type"`
	OK        bool    `json:"ok"`
	Error     string  `json:"error,omitempty"`
	LatencyMS float64 `json:"latency_ms"`
}

type RouteResult struct {
	Selected   NodeView       `json:"selected_server"`
	Candidates []Candidate    `json:"candidates"`
	Attempts   []RouteAttempt `json:"attempts"`
	Result     any            `json:"result"`
	Failover   bool           `json:"failover"`
	LatencyMS  float64        `json:"latency_ms"`
}

type RouteDecision struct {
	RequestID      string  `json:"request_id"`
	Service        string  `json:"service"`
	SelectedServer string  `json:"selected_server"`
	SelectedType   string  `json:"selected_type"`
	Routed         bool    `json:"routed"`
	Failover       bool    `json:"failover"`
	Attempts       int     `json:"attempts"`
	LatencyMS      float64 `json:"latency_ms"`
	UserID         string  `json:"user_id,omitempty"`
	ClientID       string  `json:"client_id,omitempty"`
	At             int64   `json:"at"`
}

type SearchResult struct {
	Title   string  `json:"title"`
	URL     string  `json:"url"`
	Snippet string  `json:"snippet,omitempty"`
	Score   float64 `json:"score,omitempty"`
	Source  string  `json:"source,omitempty"`
}

type SearchPayload struct {
	Query    string `json:"query"`
	Limit    int    `json:"limit"`
	Language string `json:"language,omitempty"`
	Safe     bool   `json:"safe,omitempty"`
	UserID   string `json:"user_id,omitempty"`
	ClientID string `json:"client_id,omitempty"`
}

type Router struct {
	cfg      *Config
	store    *Store
	auth     *Auth
	log      *slog.Logger
	http     *http.Client
	control  *http.Client
	chat     *http.Client
	inFlight atomic.Int64
	rr       atomic.Uint64
	start    time.Time
	mu       sync.Mutex
	recent   []RouteDecision
}

func NewRouter(cfg *Config, store *Store, auth *Auth, log *slog.Logger) *Router {
	tr := &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.NodeInsecureTLS},
	}
	controlTimeout := cfg.ForwardTimeout
	if controlTimeout < 35*time.Second {
		controlTimeout = 35 * time.Second
	}
	return &Router{
		cfg: cfg, store: store, auth: auth, log: log,
		http:    &http.Client{Timeout: cfg.ForwardTimeout, Transport: tr},
		control: &http.Client{Timeout: controlTimeout, Transport: tr},
		chat:    &http.Client{Timeout: cfg.ChatTimeout, Transport: tr},
		start:   time.Now(),
		recent:  make([]RouteDecision, 0, 200),
	}
}

func (r *Router) IncInFlight() {
	r.inFlight.Add(1)
}

func (r *Router) DecInFlight() {
	r.inFlight.Add(-1)
}

func (r *Router) Run(ctx context.Context) {
	janitor := time.NewTicker(5 * time.Second)
	self := time.NewTicker(10 * time.Second)
	defer janitor.Stop()
	defer self.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-janitor.C:
			now := nowUnix()
			r.store.MarkStale(now, r.cfg.UnhealthyAfterSec, r.cfg.OfflineAfterSec)
			r.store.Prune(now)
		case <-self.C:
			r.store.UpdateSelf(r.selfLoad(), int(r.inFlight.Load()), int64(time.Since(r.start).Seconds()))
		}
	}
}

func (r *Router) selfLoad() float64 {
	base := r.cfg.SelfLoad
	load := base + float64(r.inFlight.Load())/float64(maxInt(1, r.cfg.Capacity))
	return clamp(load, 0, 1)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (r *Router) nodeView(n *ServerNode) NodeView {
	if n == nil {
		return NodeView{}
	}
	return NodeView{
		ID: n.ID, Type: n.Type, Hostname: n.Hostname, Address: n.Address, Port: n.Port,
		Scheme: n.Scheme, Location: n.Location, Latitude: n.Latitude, Longitude: n.Longitude,
		Status: n.Status, Load: n.Load, Capacity: n.Capacity, Services: copyStrings(n.Services),
		LastHeartbeat: n.LastHeartbeat, Metrics: n.Metrics, Revoked: n.Revoked,
		Self: n.ID == r.store.SelfServerID(), CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
	}
}

func (r *Router) recordDecision(d RouteDecision) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recent = append(r.recent, d)
	if len(r.recent) > 200 {
		r.recent = r.recent[len(r.recent)-200:]
	}
}

func (r *Router) recentDecisions(n int) []RouteDecision {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 || n > len(r.recent) {
		n = len(r.recent)
	}
	out := make([]RouteDecision, n)
	copy(out, r.recent[len(r.recent)-n:])
	return out
}

func (r *Router) Select(req RouteRequest) ([]Candidate, error) {
	nodes := r.store.ListServers()
	selfID := r.store.SelfServerID()
	routing := r.store.GetRouting()
	strategy := strings.ToLower(strings.TrimSpace(req.Strategy))
	if strategy == "" {
		strategy = routing.Strategy
	}
	maxCap := 1
	for _, n := range nodes {
		if n.Capacity > maxCap {
			maxCap = n.Capacity
		}
	}
	out := make([]Candidate, 0)
	for _, n := range nodes {
		if req.Exclude != nil && req.Exclude[n.ID] {
			continue
		}
		if req.ForceNodeID != "" && n.ID != req.ForceNodeID {
			continue
		}
		if n.Revoked || n.Status == "offline" || n.Capacity <= 0 {
			continue
		}
		if !hasService(n.Services, req.Service) {
			continue
		}
		if n.ID != selfID && n.LastHeartbeat > 0 && nowUnix()-n.LastHeartbeat > r.cfg.OfflineAfterSec {
			continue
		}
		out = append(out, r.scoreNode(n, req, maxCap, routing))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no server available for %s", req.Service)
	}
	if req.PreferredNodeID != "" {
		for i := range out {
			if out[i].ServerID == req.PreferredNodeID {
				out[i].Score += 0.25
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].LatencyMS < out[j].LatencyMS
		}
		return out[i].Score > out[j].Score
	})
	if strategy == "round_robin" && len(out) > 1 {
		shift := int(r.rr.Add(1)) % len(out)
		out = append(out[shift:], out[:shift]...)
	}
	return out, nil
}

func (r *Router) scoreNode(n *ServerNode, req RouteRequest, maxCap int, routing RoutingConfig) Candidate {
	availability := 0.0
	switch n.Status {
	case "online":
		availability = 1
	case "unhealthy":
		availability = 0.35
	}
	loadScore := 1 - clamp(n.Load, 0, 1)
	capacityScore := math.Log1p(float64(n.Capacity)) / math.Log1p(float64(maxInt(1, maxCap)))
	latency := n.Metrics.LatencyMS
	if n.ID == r.store.SelfServerID() {
		latency = 0
	}
	latencyScore := 1 - clamp(latency, 0, 1000)/1000
	distanceKM := 0.0
	distanceScore := 0.5
	if req.HasLocation && validCoords(n.Latitude, n.Longitude) {
		distanceKM = haversine(req.Latitude, req.Longitude, n.Latitude, n.Longitude)
		distanceScore = 1 - clamp(distanceKM, 0, r.cfg.MaxDistanceKM)/r.cfg.MaxDistanceKM
	}
	quality := n.Metrics.ConnectionQuality
	if quality <= 0 {
		quality = 0.8
	}
	quality = clamp(quality, 0, 1)
	w := routing.Weights
	sum := w.Latency + w.Load + w.Distance + w.Capacity + w.Availability + w.Quality
	if sum <= 0 {
		w = RoutingWeights{Latency: .30, Load: .25, Distance: .15, Capacity: .10, Availability: .10, Quality: .10}
		sum = 1
	}
	score := (w.Availability*availability + w.Load*loadScore + w.Capacity*capacityScore +
		w.Latency*latencyScore + w.Distance*distanceScore + w.Quality*quality) / sum
	if n.ID == r.store.SelfServerID() {
		score += 0.01
	}
	return Candidate{
		ServerID: n.ID, Type: n.Type, Location: n.Location, Status: n.Status,
		Score: score, DistanceKM: distanceKM, LatencyMS: latency, Load: n.Load,
		Capacity: n.Capacity, Services: copyStrings(n.Services),
		Self: n.ID == r.store.SelfServerID(),
		Reasons: map[string]float64{
			"availability": availability,
			"load":         loadScore,
			"capacity":     capacityScore,
			"latency":      latencyScore,
			"distance":     distanceScore,
			"quality":      quality,
		},
	}
}

func (r *Router) routeAndExecute(ctx context.Context, req RouteRequest, payload any, userID, clientID string) (*RouteResult, error) {
	start := time.Now()
	candidates, err := r.Select(req)
	if err != nil {
		return nil, err
	}
	result := &RouteResult{Candidates: candidates}
	attempted := map[string]bool{}
	maxAttempts := r.cfg.ForwardRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	for _, c := range candidates {
		if len(result.Attempts) >= maxAttempts {
			break
		}
		attempted[c.ServerID] = true
		node := r.store.GetServer(c.ServerID)
		if node == nil {
			continue
		}
		attStart := time.Now()
		var value any
		var ferr error
		if c.Self || node.ID == r.store.SelfServerID() {
			value, ferr = r.localExecute(ctx, req.Service, payload)
		} else {
			value, ferr = r.forwardExecute(ctx, node, req.Service, payload, userID, clientID)
		}
		att := RouteAttempt{ServerID: c.ServerID, Type: c.Type, OK: ferr == nil, LatencyMS: msSince(attStart)}
		if ferr != nil {
			att.Error = cleanText(ferr.Error(), 200)
			result.Attempts = append(result.Attempts, att)
			r.log.Warn("route attempt failed", "server", c.ServerID, "service", req.Service, "err", att.Error)
			r.store.MarkNodeFailure(c.ServerID)
			continue
		}
		result.Attempts = append(result.Attempts, att)
		result.Result = value
		result.Selected = r.nodeView(node)
		result.Selected.Score = c.Score
		result.Failover = len(result.Attempts) > 1
		break
	}
	if result.Result == nil {
		selfID := r.store.SelfServerID()
		if !attempted[selfID] && (req.Exclude == nil || !req.Exclude[selfID]) {
			self := r.store.GetServer(selfID)
			if self != nil && hasService(self.Services, req.Service) {
				attStart := time.Now()
				value, ferr := r.localExecute(ctx, req.Service, payload)
				att := RouteAttempt{ServerID: self.ID, Type: "main", OK: ferr == nil, LatencyMS: msSince(attStart)}
				if ferr == nil {
					result.Attempts = append(result.Attempts, att)
					result.Result = value
					result.Selected = r.nodeView(self)
					result.Failover = len(result.Attempts) > 1
				} else {
					att.Error = cleanText(ferr.Error(), 200)
					result.Attempts = append(result.Attempts, att)
				}
			}
		}
	}
	if result.Result == nil {
		return result, fmt.Errorf("no server available for %s", req.Service)
	}
	result.LatencyMS = msSince(start)
	return result, nil
}

func (r *Router) localExecute(ctx context.Context, service string, payload any) (any, error) {
	switch service {
	case "search":
		sp, ok := payload.(SearchPayload)
		if !ok {
			return nil, errors.New("invalid search payload")
		}
		return r.localSearch(ctx, sp)
	case "calls", "call.create", "call.accept", "call.reject", "call.end", "call.signal",
		"connections", "connection.open", "connection.message", "connection.close":
		return map[string]any{"ack": true, "service": service, "node_id": r.store.SelfServerID()}, nil
	default:
		return nil, fmt.Errorf("unsupported service: %s", service)
	}
}

func (r *Router) forwardExecute(ctx context.Context, node *ServerNode, service string, payload any, userID, clientID string) (any, error) {
	secret := r.store.GetForwardSecret(node.ID)
	if secret == "" {
		return nil, errors.New("node has no forward secret")
	}
	requestID := newID("req_", 12)
	body := map[string]any{
		"service":    service,
		"request_id": requestID,
		"user_id":    userID,
		"client_id":  clientID,
		"payload":    payload,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(nowUnix(), 10)
	nonce := newID("", 12)
	sum := sha256.Sum256(raw)
	msg := strings.Join([]string{http.MethodPost, "/api/v1/node/execute", ts, nonce, hex.EncodeToString(sum[:])}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	sig := hex.EncodeToString(mac.Sum(nil))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.nodeURL(node)+"/api/v1/node/execute", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Main-Server-ID", r.store.SelfServerID())
	req.Header.Set("X-Main-Timestamp", ts)
	req.Header.Set("X-Main-Nonce", nonce)
	req.Header.Set("X-Main-Signature", sig)
	req.Header.Set("X-Request-ID", requestID)
	client := r.http
	limit := int64(2 << 20)
	switch service {
	case "control":
		client = r.control
		limit = 32 << 20
	case "chat":
		client = r.chat
		limit = 4 << 20
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("node %s status %d: %s", node.ID, resp.StatusCode, cleanText(string(respBody), 200))
	}
	var out struct {
		OK      bool            `json:"ok"`
		Service string          `json:"service"`
		NodeID  string          `json:"node_id"`
		Result  json.RawMessage `json:"result"`
		Error   string          `json:"error"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, err
	}
	if !out.OK {
		if out.Error == "" {
			out.Error = "node returned error"
		}
		return nil, errors.New(out.Error)
	}
	if service == "search" {
		var results []SearchResult
		if err := json.Unmarshal(out.Result, &results); err != nil {
			return nil, err
		}
		return results, nil
	}
	var value any
	if len(out.Result) > 0 {
		_ = json.Unmarshal(out.Result, &value)
	}
	return value, nil
}

func (r *Router) nodeURL(n *ServerNode) string {
	scheme := strings.ToLower(strings.TrimSpace(n.Scheme))
	if scheme != "https" {
		scheme = "http"
	}
	host := strings.TrimSpace(n.Address)
	if host == "" {
		host = strings.TrimSpace(n.Hostname)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(n.Port))
}

func hasService(services []string, want string) bool {
	for _, s := range services {
		if strings.EqualFold(strings.TrimSpace(s), want) || s == "*" {
			return true
		}
	}
	return false
}

func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const earth = 6371.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earth * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func (r *Router) localSearch(ctx context.Context, sp SearchPayload) ([]SearchResult, error) {
	query := strings.TrimSpace(sp.Query)
	if query == "" || len([]rune(query)) > 500 {
		return nil, errors.New("invalid query")
	}
	limit := sp.Limit
	if limit < 1 || limit > 20 {
		limit = 8
	}
	provider := strings.ToLower(strings.TrimSpace(r.cfg.SearchProvider))
	if provider == "auto" {
		if r.cfg.SearchAPIKey != "" {
			provider = "synapic"
		} else {
			provider = "duckduckgo"
		}
	}
	switch provider {
	case "mock":
		return mockSearch(query, limit), nil
	case "synapic":
		return r.synapicSearch(ctx, query, limit)
	case "duckduckgo":
		return r.duckDuckGoSearch(ctx, query, limit)
	case "none":
		return nil, errors.New("search provider not configured")
	default:
		return nil, fmt.Errorf("unknown search provider: %s", provider)
	}
}

func mockSearch(query string, limit int) []SearchResult {
	out := make([]SearchResult, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, SearchResult{
			Title:   fmt.Sprintf("%s result %d", query, i+1),
			URL:     fmt.Sprintf("https://example.invalid/search?q=%s&n=%d", url.QueryEscape(query), i+1),
			Snippet: "mock search result",
			Score:   float64(limit-i) / float64(limit),
			Source:  "mock",
		})
	}
	return out
}

func (r *Router) synapicSearch(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	if strings.TrimSpace(r.cfg.SearchAPIKey) == "" {
		return nil, errors.New("search api key not configured")
	}
	base := strings.TrimSpace(r.cfg.SearchBaseURL)
	if base == "" {
		base = "https://api.synapicsearch.com/api/search"
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("invalid search endpoint")
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("apikey", r.cfg.SearchAPIKey)
	u.RawQuery = q.Encode()
	reqCtx, cancel := context.WithTimeout(ctx, r.cfg.SearchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search status %d", resp.StatusCode)
	}
	var out struct {
		Results []struct {
			URL         string  `json:"url"`
			Title       string  `json:"title"`
			Description string  `json:"description"`
			Score       float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&out); err != nil {
		return nil, err
	}
	results := make([]SearchResult, 0, len(out.Results))
	for _, item := range out.Results {
		if len(results) >= limit {
			break
		}
		results = append(results, SearchResult{
			Title:   cleanText(item.Title, 200),
			URL:     cleanText(item.URL, 500),
			Snippet: cleanText(item.Description, 500),
			Score:   item.Score,
			Source:  "synapic",
		})
	}
	if len(results) == 0 {
		return nil, errors.New("search returned no results")
	}
	return results, nil
}

func (r *Router) duckDuckGoSearch(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	u := "https://api.duckduckgo.com/?format=json&no_html=1&skip_disambig=1&q=" + url.QueryEscape(query)
	reqCtx, cancel := context.WithTimeout(ctx, r.cfg.SearchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search status %d", resp.StatusCode)
	}
	var out struct {
		AbstractText  string `json:"AbstractText"`
		AbstractURL   string `json:"AbstractURL"`
		Heading       string `json:"Heading"`
		RelatedTopics []struct {
			Text     string `json:"Text"`
			FirstURL string `json:"FirstURL"`
		} `json:"RelatedTopics"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&out); err != nil {
		return nil, err
	}
	results := make([]SearchResult, 0, limit)
	if out.AbstractText != "" {
		title := out.Heading
		if title == "" {
			title = query
		}
		results = append(results, SearchResult{
			Title: cleanText(title, 200), URL: cleanText(out.AbstractURL, 500),
			Snippet: cleanText(out.AbstractText, 500), Score: 1, Source: "duckduckgo",
		})
	}
	for _, topic := range out.RelatedTopics {
		if len(results) >= limit {
			break
		}
		if topic.Text == "" || topic.FirstURL == "" {
			continue
		}
		results = append(results, SearchResult{
			Title: cleanText(topic.Text, 200), URL: cleanText(topic.FirstURL, 500),
			Snippet: cleanText(topic.Text, 500), Score: 0.5, Source: "duckduckgo",
		})
	}
	if len(results) == 0 {
		return nil, errors.New("search returned no results")
	}
	return results, nil
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "search")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("search|"+user.ID, 120); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "search rate limit exceeded")
		return
	}
	var req struct {
		Query     string  `json:"query"`
		Limit     int     `json:"limit"`
		Language  string  `json:"language"`
		Safe      bool    `json:"safe"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		NodeID    string  `json:"node_id"`
		Strategy  string  `json:"strategy"`
	}
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	query := cleanText(req.Query, 500)
	if query == "" {
		writeErr(w, http.StatusBadRequest, "query required")
		return
	}
	requestID := newID("req_", 12)
	payload := SearchPayload{
		Query: query, Limit: req.Limit, Language: cleanText(req.Language, 16),
		Safe: req.Safe, UserID: user.ID, ClientID: client.ID,
	}
	routeReq := RouteRequest{
		Service: "search", Latitude: req.Latitude, Longitude: req.Longitude,
		HasLocation: validCoords(req.Latitude, req.Longitude),
		ForceNodeID: strings.TrimSpace(req.NodeID), Strategy: req.Strategy,
	}
	result, err := a.router.routeAndExecute(r.Context(), routeReq, payload, user.ID, client.ID)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	results, _ := result.Result.([]SearchResult)
	a.router.recordDecision(RouteDecision{
		RequestID: requestID, Service: "search", SelectedServer: result.Selected.ID,
		SelectedType: result.Selected.Type, Routed: !result.Selected.Self,
		Failover: result.Failover, Attempts: len(result.Attempts),
		LatencyMS: result.LatencyMS, UserID: user.ID, ClientID: client.ID, At: nowUnix(),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"request_id":      requestID,
		"query":           query,
		"results":         results,
		"result_count":    len(results),
		"selected_server": result.Selected,
		"routed":          !result.Selected.Self,
		"failover":        result.Failover,
		"attempts":        result.Attempts,
		"candidates":      result.Candidates,
		"latency_ms":      result.LatencyMS,
		"expires_at":      nowUnix() + 300,
	})
}

func chatNeedsTools(message string) bool {
	text := normTaskText(message)
	tokens := []string{
		"hava", "yagmur", "kar yag", "sicaklik", "ruzgar",
		"hatirlat", "takvim", "alarm", "hatirla", "unutma", "gorev", "zamanla",
		"ara", "telefon", "gonder", "hesapla", "youtube", "spotify", "google",
		"github", "reddit", "dosya", "ekran", "ses", "kilitle", "calistir",
		"komut", "sistem", "pano", "bildirim", "mail", "e-posta", "oku",
	}
	for _, token := range tokens {
		if strings.Contains(text, token) {
			return true
		}
	}
	return false
}

type chatHistoryEntry struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

func (a *App) handleChat(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "chat", "search")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("chat|"+user.ID, 120); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "chat rate limit exceeded")
		return
	}
	var req struct {
		Message   string             `json:"message"`
		Session   string             `json:"session"`
		Model     string             `json:"model"`
		Latitude  float64            `json:"latitude"`
		Longitude float64            `json:"longitude"`
		History   []chatHistoryEntry `json:"history"`
	}
	if !decodeJSON(w, r, 8<<20, &req, true) {
		return
	}
	msg := cleanText(req.Message, 4000)
	if msg == "" {
		writeErr(w, http.StatusBadRequest, "message required")
		return
	}
	history := make([]chatHistoryEntry, 0, len(req.History))
	for _, item := range req.History {
		text := cleanText(item.Text, 20000)
		if text == "" {
			continue
		}
		history = append(history, chatHistoryEntry{Role: cleanText(item.Role, 24), Text: text})
	}
	if len(history) > 500 {
		history = history[len(history)-500:]
	}
	session := cleanText(req.Session, 96)
	if session == "" {
		session = "web"
	}
	hasLocation := validCoords(req.Latitude, req.Longitude)
	payload := map[string]any{
		"message":   msg,
		"session":   session,
		"model":     cleanText(req.Model, 120),
		"user_id":   user.ID,
		"client_id": client.ID,
	}
	if hasLocation {
		payload["latitude"] = req.Latitude
		payload["longitude"] = req.Longitude
	}
	if len(history) > 0 {
		payload["history"] = history
	}
	provider := a.chatProviderFor(user, req.Model)
	if provider != nil {
		payload["provider"] = a.chatProviderPayload(provider)
		payload["account_provider"] = provider.ID
	}
	var scheduled *Task
	var directErr error
	if taskRequestWanted(normTaskText(msg)) {
		if moment, ok := parseTaskMoment(msg, time.Now()); ok {
			task, err := a.buildTask(user, client.ID, msg, "", moment.Unix(), 0, "once", cleanText(req.Model, 120))
			if err == nil {
				scheduled = task
				payload["suppress_schedule"] = true
				a.log.Info("task scheduled from chat", "task_id", task.ID, "user", user.ID, "at", task.At)
			}
		}
	}
	requestID := newID("req_", 12)
	reply := ""
	engine := ""
	var result *RouteResult
	var err error
	ctx, cancel := context.WithTimeout(r.Context(), a.cfg.ChatTimeout)
	defer cancel()
	if provider != nil && !hasLocation && !chatNeedsTools(msg) {
		dctx, dcancel := context.WithTimeout(ctx, 30*time.Second)
		direct, derr := a.directChatWithHistory(dctx, provider, directChatSystem, msg, history)
		dcancel()
		if derr == nil && strings.TrimSpace(direct) != "" {
			reply = direct
			engine = provider.Label
		} else if derr != nil {
			directErr = derr
			a.log.Warn("direct chat failed", "provider", provider.Label, "err", derr)
		}
	}
	if strings.TrimSpace(reply) == "" {
		result, err = a.router.routeAndExecute(ctx, RouteRequest{Service: "chat"}, payload, user.ID, client.ID)
		if err == nil && result != nil {
			out, _ := result.Result.(map[string]any)
			if out != nil {
				if v, ok := out["reply"].(string); ok {
					reply = v
				}
				if v, ok := out["engine"].(string); ok {
					engine = v
				}
			}
		}
	}
	if err != nil {
		if scheduled != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"request_id": requestID,
				"reply":      taskConfirmationText(scheduled),
				"session":    session,
				"engine":     "scheduler",
				"task_id":    scheduled.ID,
			})
			return
		}
		if directErr != nil {
			writeErr(w, http.StatusBadGateway, directErr.Error())
			return
		}
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	if reply == "" {
		if scheduled != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"request_id": requestID,
				"reply":      taskConfirmationText(scheduled),
				"session":    session,
				"engine":     "scheduler",
				"task_id":    scheduled.ID,
			})
			return
		}
		if directErr != nil {
			writeErr(w, http.StatusBadGateway, directErr.Error())
			return
		}
		writeErr(w, http.StatusBadGateway, "assistant unavailable")
		return
	}
	if scheduled != nil {
		reply = strings.TrimSpace(reply + " " + taskConfirmationText(scheduled))
	}
	selected := any(nil)
	routed := false
	var latency float64
	if result != nil {
		selected = result.Selected
		routed = !result.Selected.Self
		latency = result.LatencyMS
	}
	response := map[string]any{
		"request_id":      requestID,
		"reply":           reply,
		"session":         session,
		"engine":          engine,
		"selected_server": selected,
		"routed":          routed,
		"latency_ms":      latency,
	}
	if scheduled != nil {
		response["task_id"] = scheduled.ID
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *App) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.auth.RequireClient(w, r, "servers", "search"); !ok {
		return
	}
	if _, _, ok := a.auth.RequireUser(w, r); !ok {
		return
	}
	service := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("service")))
	if service == "" {
		service = "search"
	}
	lat, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lat")), 64)
	lon, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lon")), 64)
	req := RouteRequest{
		Service: service, Latitude: lat, Longitude: lon,
		HasLocation: validCoords(lat, lon), Strategy: r.URL.Query().Get("strategy"),
	}
	candidates, err := a.router.Select(req)
	if err != nil {
		candidates = []Candidate{}
	}
	var selected any
	if len(candidates) > 0 {
		selected = candidates[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":        candidates,
		"selected":       selected,
		"strategy":       a.store.GetRouting().Strategy,
		"self_server_id": a.store.SelfServerID(),
		"generated_at":   nowUnix(),
	})
}

func (a *App) handlePreviewRoute(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.auth.RequireClient(w, r, "servers", "search", "calls", "connections"); !ok {
		return
	}
	if _, _, ok := a.auth.RequireUser(w, r); !ok {
		return
	}
	var req struct {
		Service   string  `json:"service"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Strategy  string  `json:"strategy"`
	}
	if !decodeJSON(w, r, 8<<10, &req, true) {
		return
	}
	service := strings.ToLower(strings.TrimSpace(req.Service))
	if service == "" {
		writeErr(w, http.StatusBadRequest, "service required")
		return
	}
	routeReq := RouteRequest{
		Service: service, Latitude: req.Latitude, Longitude: req.Longitude,
		HasLocation: validCoords(req.Latitude, req.Longitude), Strategy: req.Strategy,
	}
	candidates, err := a.router.Select(routeReq)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	var selected any
	if len(candidates) > 0 {
		selected = candidates[0]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": service, "candidates": candidates, "selected": selected,
		"self_server_id": a.store.SelfServerID(), "time": nowUnix(),
	})
}

func (a *App) handleGetRouting(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, a.store.GetRouting())
}

func (a *App) handleSetRouting(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	var cfg RoutingConfig
	if !decodeJSON(w, r, 16<<10, &cfg, true) {
		return
	}
	cfg.Strategy = strings.ToLower(strings.TrimSpace(cfg.Strategy))
	if cfg.Strategy == "" {
		cfg.Strategy = "score"
	}
	switch cfg.Strategy {
	case "score", "latency", "load", "distance", "round_robin":
	default:
		writeErr(w, http.StatusBadRequest, "invalid strategy")
		return
	}
	if cfg.MaxDistanceKM <= 0 {
		cfg.MaxDistanceKM = 5000
	}
	if cfg.UnhealthyLoad <= 0 || cfg.UnhealthyLoad > 1 {
		cfg.UnhealthyLoad = 0.9
	}
	weights := []float64{cfg.Weights.Latency, cfg.Weights.Load, cfg.Weights.Distance, cfg.Weights.Capacity, cfg.Weights.Availability, cfg.Weights.Quality}
	for _, weight := range weights {
		if weight < 0 || weight > 10 {
			writeErr(w, http.StatusBadRequest, "invalid weight")
			return
		}
	}
	a.store.SetRouting(cfg)
	a.log.Info("routing updated", "strategy", cfg.Strategy)
	writeJSON(w, http.StatusOK, a.store.GetRouting())
}

func (a *App) handleRecentRoutes(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	writeJSON(w, http.StatusOK, map[string]any{"routes": a.router.recentDecisions(limit)})
}

func validateServerInput(hostname, address, scheme string, port int, services []string, capacity int) error {
	address = strings.TrimSpace(address)
	if address == "" || len(address) > 253 || strings.ContainsAny(address, " /\\?#") {
		return errors.New("invalid address")
	}
	if net.ParseIP(address) == nil {
		if !strings.Contains(address, ".") && address != "localhost" {
			return errors.New("invalid address")
		}
		for _, c := range address {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
				return errors.New("invalid address")
			}
		}
	}
	if port < 1 || port > 65535 {
		return errors.New("invalid port")
	}
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	if scheme != "" && scheme != "http" && scheme != "https" {
		return errors.New("invalid scheme")
	}
	if len(services) == 0 {
		return errors.New("services required")
	}
	if capacity < 1 {
		return errors.New("invalid capacity")
	}
	return nil
}

func (a *App) handleProvisionServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	var req struct {
		Hostname  string   `json:"hostname"`
		Address   string   `json:"address"`
		Port      int      `json:"port"`
		Scheme    string   `json:"scheme"`
		Location  string   `json:"location"`
		Latitude  float64  `json:"latitude"`
		Longitude float64  `json:"longitude"`
		Capacity  int      `json:"capacity"`
		Services  []string `json:"services"`
	}
	if !decodeJSON(w, r, 16<<10, &req, true) {
		return
	}
	if err := validateServerInput(req.Hostname, req.Address, req.Scheme, req.Port, req.Services, req.Capacity); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	scheme := strings.ToLower(strings.TrimSpace(req.Scheme))
	if scheme == "" {
		scheme = "http"
	}
	id := newID("node_", 12)
	credential := newID("nod_", 32)
	n := &ServerNode{
		ID: id, Type: "node", Hostname: cleanText(req.Hostname, 200),
		Address: strings.TrimSpace(req.Address), Port: req.Port, Scheme: scheme,
		Location: cleanText(req.Location, 100), Latitude: req.Latitude, Longitude: req.Longitude,
		Status: "offline", Capacity: req.Capacity, Services: normalizeServiceList(req.Services),
		CredentialHash: hashToken(credential), CreatedAt: nowUnix(), UpdatedAt: nowUnix(),
		Metrics: NodeMetrics{ConnectionQuality: 0.8, Version: a.cfg.Version},
	}
	if err := a.store.CreateServer(n); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create server")
		return
	}
	a.log.Info("server provisioned", "server_id", id, "address", n.Address, "port", n.Port)
	writeJSON(w, http.StatusCreated, map[string]any{
		"server_id":                  id,
		"credential":                 credential,
		"server":                     a.router.nodeView(n),
		"heartbeat_interval_seconds": int(a.cfg.HeartbeatInterval.Seconds()),
	})
}

func normalizeServiceList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		for _, part := range strings.Split(raw, ",") {
			s := strings.ToLower(strings.TrimSpace(part))
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func (a *App) handleListServers(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	list := a.store.ListServers()
	out := make([]NodeView, 0, len(list))
	for _, n := range list {
		out = append(out, a.router.nodeView(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": out, "count": len(out), "self_server_id": a.store.SelfServerID()})
}

func (a *App) handleGetServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "server id required")
		return
	}
	n := a.store.GetServer(id)
	if n == nil {
		writeErr(w, http.StatusNotFound, "server not found")
		return
	}
	writeJSON(w, http.StatusOK, a.router.nodeView(n))
}

func (a *App) handleDeleteServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "server id required")
		return
	}
	if !a.store.DeleteServer(id) {
		writeErr(w, http.StatusNotFound, "server not found or protected")
		return
	}
	a.log.Info("server deleted", "server_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRevokeServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "server id required")
		return
	}
	if !a.store.RevokeServer(id) {
		writeErr(w, http.StatusNotFound, "server not found or protected")
		return
	}
	a.log.Info("server revoked", "server_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRotateServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "server id required")
		return
	}
	credential := newID("nod_", 32)
	if !a.store.RotateServerCredential(id, hashToken(credential)) {
		writeErr(w, http.StatusNotFound, "server not found")
		return
	}
	a.log.Info("server credential rotated", "server_id", id)
	writeJSON(w, http.StatusOK, map[string]any{"server_id": id, "credential": credential})
}

func (a *App) handleDrainServer(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "server id required")
		return
	}
	n := a.store.GetServer(id)
	if n == nil {
		writeErr(w, http.StatusNotFound, "server not found")
		return
	}
	a.store.SetServerHeartbeat(Heartbeat{
		ServerID: id, Status: "unhealthy", Load: 1, Capacity: n.Capacity,
		Services: n.Services, Metrics: n.Metrics,
	})
	a.log.Info("server drained", "server_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRegisterServer(w http.ResponseWriter, r *http.Request) {
	node, ok := a.auth.NodeFromRequest(r)
	enrollment := false
	accountEnrollment := false
	if !ok {
		if a.auth.IsEnrollment(r) {
			enrollment = true
		} else if _, valid := a.auth.UserFromToken(r.Header.Get("X-User-Token")); valid {
			enrollment = true
			accountEnrollment = true
		} else {
			writeErr(w, http.StatusUnauthorized, "node authentication required")
			return
		}
	}
	var req struct {
		Hostname  string      `json:"hostname"`
		Address   string      `json:"address"`
		Port      int         `json:"port"`
		Scheme    string      `json:"scheme"`
		Location  string      `json:"location"`
		Latitude  float64     `json:"latitude"`
		Longitude float64     `json:"longitude"`
		Capacity  int         `json:"capacity"`
		Services  []string    `json:"services"`
		Load      float64     `json:"load"`
		Status    string      `json:"status"`
		Metrics   NodeMetrics `json:"metrics"`
		SentAt    int64       `json:"sent_at"`
	}
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	if req.SentAt == 0 || absInt64(nowUnix()-req.SentAt) > 120 {
		writeErr(w, http.StatusBadRequest, "stale or invalid timestamp")
		return
	}
	if err := validateServerInput(req.Hostname, req.Address, req.Scheme, req.Port, req.Services, req.Capacity); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	scheme := strings.ToLower(strings.TrimSpace(req.Scheme))
	if scheme == "" {
		scheme = "http"
	}
	credential := ""
	if enrollment {
		id := newID("node_", 12)
		credential = newID("nod_", 32)
		node = &ServerNode{
			ID: id, Type: "node", Hostname: cleanText(req.Hostname, 200),
			Address: strings.TrimSpace(req.Address), Port: req.Port, Scheme: scheme,
			Location: cleanText(req.Location, 100), Latitude: req.Latitude, Longitude: req.Longitude,
			Status: "offline", Capacity: req.Capacity, Services: normalizeServiceList(req.Services),
			CredentialHash: hashToken(credential), CreatedAt: nowUnix(), UpdatedAt: nowUnix(),
			Metrics: NodeMetrics{ConnectionQuality: 0.8, Version: a.cfg.Version},
		}
		if err := a.store.CreateServer(node); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not enroll server")
			return
		}
		a.log.Info("server enrolled", "server_id", id, "address", node.Address, "port", node.Port, "account", accountEnrollment)
	}
	a.store.SetServerHeartbeat(Heartbeat{
		ServerID: node.ID, Hostname: cleanText(req.Hostname, 200), Address: strings.TrimSpace(req.Address),
		Port: req.Port, Scheme: scheme, Location: cleanText(req.Location, 100),
		Latitude: req.Latitude, Longitude: req.Longitude, Capacity: req.Capacity,
		Load: req.Load, Status: "online", Services: normalizeServiceList(req.Services), Metrics: req.Metrics,
	})
	a.attachNodeOwner(r, node.ID)
	forwardSecret := newID("fwd_", 32)
	a.store.SetForwardSecret(node.ID, forwardSecret)
	updated := a.store.GetServer(node.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"server_id":                  node.ID,
		"type":                       "node",
		"credential":                 credential,
		"forward_secret":             forwardSecret,
		"heartbeat_interval_seconds": int(a.cfg.HeartbeatInterval.Seconds()),
		"server":                     a.router.nodeView(updated),
		"main": map[string]any{
			"server_id": a.store.SelfServerID(),
			"address":   a.cfg.PublicAddress,
			"port":      atoiDefault(a.cfg.Port, 7090),
			"scheme":    mainScheme(a.cfg),
		},
	})
}

func (a *App) handleUnregisterServer(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		NodeID string `json:"node_id"`
	}
	if !decodeJSON(w, r, 4<<10, &req, true) {
		return
	}
	nodeID := strings.TrimSpace(req.NodeID)
	node := a.store.GetServer(nodeID)
	if node == nil || node.OwnerUserID != user.ID {
		writeErr(w, http.StatusNotFound, "node not found")
		return
	}
	if !a.store.DeleteServer(node.ID) {
		writeErr(w, http.StatusConflict, "node could not be removed")
		return
	}
	if user.ConnectedNode == node.ID {
		_ = a.store.SetUserPresence(user.ID, "")
	}
	a.log.Info("server unregistered by owner", "server_id", node.ID, "user_id", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node_id": node.ID})
}

func mainScheme(cfg *Config) string {
	if cfg.TLSCert != "" && cfg.TLSKey != "" {
		return "https"
	}
	return "http"
}

func (a *App) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	node, ok := a.auth.RequireNode(w, r)
	if !ok {
		return
	}
	a.attachNodeOwner(r, node.ID)
	var req struct {
		ServerID  string      `json:"server_id"`
		Hostname  string      `json:"hostname"`
		Address   string      `json:"address"`
		Port      int         `json:"port"`
		Scheme    string      `json:"scheme"`
		Location  string      `json:"location"`
		Latitude  float64     `json:"latitude"`
		Longitude float64     `json:"longitude"`
		Load      float64     `json:"load"`
		Capacity  int         `json:"capacity"`
		Status    string      `json:"status"`
		Services  []string    `json:"services"`
		Metrics   NodeMetrics `json:"metrics"`
		SentAt    int64       `json:"sent_at"`
	}
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	if req.ServerID != "" && req.ServerID != node.ID {
		writeErr(w, http.StatusForbidden, "server id mismatch")
		return
	}
	if req.SentAt == 0 || absInt64(nowUnix()-req.SentAt) > 120 {
		writeErr(w, http.StatusBadRequest, "stale or invalid timestamp")
		return
	}
	if req.Capacity < 0 {
		req.Capacity = node.Capacity
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = "online"
	}
	switch status {
	case "online", "unhealthy", "offline":
	default:
		writeErr(w, http.StatusBadRequest, "invalid status")
		return
	}
	a.store.SetServerHeartbeat(Heartbeat{
		ServerID: node.ID, Hostname: cleanText(req.Hostname, 200), Address: strings.TrimSpace(req.Address),
		Port: req.Port, Scheme: strings.ToLower(strings.TrimSpace(req.Scheme)),
		Location: cleanText(req.Location, 100), Latitude: req.Latitude, Longitude: req.Longitude,
		Load: req.Load, Capacity: req.Capacity, Status: status,
		Services: normalizeServiceList(req.Services), Metrics: req.Metrics,
	})
	updated := a.store.GetServer(node.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                         true,
		"server_id":                  node.ID,
		"status":                     updated.Status,
		"heartbeat_interval_seconds": int(a.cfg.HeartbeatInterval.Seconds()),
		"time":                       nowUnix(),
	})
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) handleUserConnection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "user id required")
		return
	}
	if !a.auth.IsMaster(r) {
		user, _, ok := a.auth.RequireUser(w, r)
		if !ok {
			return
		}
		if user.ID != id {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	user := a.store.GetUser(id)
	if user == nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	var node any
	if user.ConnectedNode != "" {
		node = a.router.nodeView(a.store.GetServer(user.ConnectedNode))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": id, "connected_node": user.ConnectedNode,
		"status": user.Status, "node": node, "time": nowUnix(),
	})
}

func (a *App) handlePresence(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "user id required")
		return
	}
	if !a.auth.IsMaster(r) {
		user, _, ok := a.auth.RequireUser(w, r)
		if !ok {
			return
		}
		if user.ID != id {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	var req struct {
		NodeID string `json:"node_id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, 4<<10, &req, true) {
		return
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID != "" {
		n := a.store.GetServer(nodeID)
		if n == nil || n.Status == "offline" || n.Revoked || !hasService(n.Services, "connections") {
			writeErr(w, http.StatusBadRequest, "node unavailable")
			return
		}
	}
	if err := a.store.SetUserPresence(id, nodeID); err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user_id": id, "connected_node": nodeID})
}

type callView struct {
	ID          string            `json:"call_id"`
	FromUserID  string            `json:"from_user_id"`
	ToUserID    string            `json:"to_user_id"`
	State       string            `json:"state"`
	NodeID      string            `json:"node_id"`
	Transport   string            `json:"transport"`
	Encryption  CallEncryption    `json:"encryption"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   int64             `json:"created_at"`
	UpdatedAt   int64             `json:"updated_at"`
	ExpiresAt   int64             `json:"expires_at"`
	AcceptedAt  int64             `json:"accepted_at,omitempty"`
	EndedAt     int64             `json:"ended_at,omitempty"`
	EndReason   string            `json:"end_reason,omitempty"`
	SignalCount int               `json:"signal_count"`
}

func toCallView(c *Call) callView {
	if c == nil {
		return callView{}
	}
	return callView{
		ID: c.ID, FromUserID: c.FromUserID, ToUserID: c.ToUserID, State: c.State,
		NodeID: c.NodeID, Transport: c.Transport, Encryption: c.Encryption, Metadata: c.Metadata,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, ExpiresAt: c.ExpiresAt,
		AcceptedAt: c.AcceptedAt, EndedAt: c.EndedAt, EndReason: c.EndReason,
		SignalCount: len(c.Signals),
	}
}

func isCallParticipant(c *Call, userID string) bool {
	return c != nil && (c.FromUserID == userID || c.ToUserID == userID)
}

func (r *Router) notifyCall(ctx context.Context, call *Call, service string, payload any, userID, clientID string) bool {
	candidates, err := r.Select(RouteRequest{Service: "calls", PreferredNodeID: call.NodeID})
	if err != nil {
		return false
	}
	ordered := make([]Candidate, 0, len(candidates))
	for _, c := range candidates {
		if c.ServerID == call.NodeID {
			ordered = append(ordered, c)
		}
	}
	for _, c := range candidates {
		if c.ServerID != call.NodeID {
			ordered = append(ordered, c)
		}
	}
	maxAttempts := r.cfg.ForwardRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	for i, c := range ordered {
		if i >= maxAttempts {
			break
		}
		node := r.store.GetServer(c.ServerID)
		if node == nil {
			continue
		}
		if c.Self || node.ID == r.store.SelfServerID() {
			if call.NodeID != c.ServerID {
				call.NodeID = c.ServerID
				call.UpdatedAt = nowUnix()
				r.store.UpdateCall(call)
			}
			return true
		}
		if _, ferr := r.forwardExecute(ctx, node, service, payload, userID, clientID); ferr == nil {
			if call.NodeID != c.ServerID {
				call.NodeID = c.ServerID
				call.UpdatedAt = nowUnix()
				r.store.UpdateCall(call)
			}
			return true
		}
		r.store.MarkNodeFailure(c.ServerID)
	}
	return false
}

func (a *App) handleCreateCall(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "calls")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("calls|"+user.ID, 60); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "call rate limit exceeded")
		return
	}
	var req struct {
		TargetUserID string            `json:"target_user_id"`
		Transport    string            `json:"transport"`
		Encryption   CallEncryption    `json:"encryption"`
		Metadata     map[string]string `json:"metadata"`
		Latitude     float64           `json:"latitude"`
		Longitude    float64           `json:"longitude"`
		NodeID       string            `json:"node_id"`
	}
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	target := a.store.GetUser(strings.TrimSpace(req.TargetUserID))
	if target == nil || target.Status != "active" {
		writeErr(w, http.StatusNotFound, "target user not found")
		return
	}
	if target.ID == user.ID {
		writeErr(w, http.StatusBadRequest, "cannot call yourself")
		return
	}
	enc := req.Encryption
	if enc.Mode == "" {
		enc.Mode = "webrtc-dtls-srtp"
	}
	switch strings.ToLower(enc.Mode) {
	case "e2e", "webrtc", "dtls-srtp", "webrtc-dtls-srtp":
	default:
		writeErr(w, http.StatusBadRequest, "invalid encryption mode")
		return
	}
	if enc.Algorithm == "" {
		enc.Algorithm = "DTLS-SRTP"
	}
	if len(enc.KeyFingerprint) > 128 || len(enc.KeyAgreement) > 64 {
		writeErr(w, http.StatusBadRequest, "invalid encryption metadata")
		return
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	if transport == "" {
		if a.cfg.WebRTCEnabled {
			transport = "webrtc"
		} else {
			transport = "relay"
		}
	}
	if transport != "webrtc" && transport != "relay" {
		writeErr(w, http.StatusBadRequest, "invalid transport")
		return
	}
	routeReq := RouteRequest{
		Service: "calls", PreferredNodeID: target.ConnectedNode,
		ForceNodeID: strings.TrimSpace(req.NodeID),
		Latitude:    req.Latitude, Longitude: req.Longitude,
		HasLocation: validCoords(req.Latitude, req.Longitude),
	}
	candidates, err := a.router.Select(routeReq)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	call := &Call{
		ID: newID("call_", 12), FromUserID: user.ID, ToUserID: target.ID,
		State: "ringing", NodeID: candidates[0].ServerID, Transport: transport,
		Encryption: enc, Metadata: req.Metadata, CreatedAt: nowUnix(),
		UpdatedAt: nowUnix(), ExpiresAt: nowUnix() + 120,
	}
	if err := a.store.CreateCall(call); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create call")
		return
	}
	payload := map[string]any{
		"call": toCallView(call), "from_user": toUserView(user), "to_user": toUserView(target),
	}
	if !a.router.notifyCall(r.Context(), call, "call.create", payload, user.ID, client.ID) {
		call.State = "ended"
		call.EndReason = "no_node"
		call.EndedAt = nowUnix()
		a.store.UpdateCall(call)
		writeErr(w, http.StatusServiceUnavailable, "no server available for call")
		return
	}
	call = a.store.GetCall(call.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"call":            toCallView(call),
		"selected_server": a.router.nodeView(a.store.GetServer(call.NodeID)),
		"signaling": map[string]any{
			"transport": transport, "e2e": true,
			"signal_url": "/api/v1/calls/" + call.ID + "/signal",
			"events_url": "/api/v1/calls/" + call.ID + "/signals",
		},
		"ice_servers": a.iceServers(user.ID),
		"webrtc":      a.cfg.WebRTCEnabled,
		"expires_at":  call.ExpiresAt,
	})
}

func (a *App) handleListCalls(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	list := a.store.ListCallsForUser(user.ID)
	out := make([]callView, 0, len(list))
	for _, c := range list {
		out = append(out, toCallView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": out, "count": len(out)})
}

func (a *App) handleCallEvents(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	if !query.Has("since") {
		_, next := a.store.CallsSince(user.ID, 1<<62)
		writeJSON(w, http.StatusOK, map[string]any{
			"calls": []callView{}, "count": 0, "next": next, "time": nowUnix(),
		})
		return
	}
	since, _ := strconv.ParseInt(strings.TrimSpace(query.Get("since")), 10, 64)
	wait, _ := strconv.Atoi(strings.TrimSpace(query.Get("wait")))
	if wait < 0 {
		wait = 0
	}
	if wait > 25 {
		wait = 25
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		calls, next := a.store.CallsSince(user.ID, since)
		if len(calls) > 0 || time.Now().After(deadline) {
			out := make([]callView, 0, len(calls))
			for _, c := range calls {
				out = append(out, toCallView(c))
			}
			if next < since {
				next = since
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"calls": out, "count": len(out), "next": next, "time": nowUnix(),
			})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (a *App) handleGetCall(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "call id required")
		return
	}
	call := a.store.GetCall(id)
	if call == nil {
		writeErr(w, http.StatusNotFound, "call not found")
		return
	}
	if !isCallParticipant(call, user.ID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"call":            toCallView(call),
		"selected_server": a.router.nodeView(a.store.GetServer(call.NodeID)),
	})
}

func (a *App) handleCallAccept(w http.ResponseWriter, r *http.Request) {
	a.callAction(w, r, "accept")
}

func (a *App) handleCallReject(w http.ResponseWriter, r *http.Request) {
	a.callAction(w, r, "reject")
}

func (a *App) handleCallEnd(w http.ResponseWriter, r *http.Request) {
	a.callAction(w, r, "end")
}

func (a *App) callAction(w http.ResponseWriter, r *http.Request, action string) {
	client, ok := a.auth.RequireClient(w, r, "calls")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "call id required")
		return
	}
	call := a.store.GetCall(id)
	if call == nil {
		writeErr(w, http.StatusNotFound, "call not found")
		return
	}
	if !isCallParticipant(call, user.ID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	if call.State == "ended" {
		writeErr(w, http.StatusConflict, "call already ended")
		return
	}
	switch action {
	case "accept":
		if call.ToUserID != user.ID {
			writeErr(w, http.StatusForbidden, "only target can accept")
			return
		}
		call.State = "accepted"
		call.AcceptedAt = nowUnix()
	case "reject":
		if call.ToUserID != user.ID {
			writeErr(w, http.StatusForbidden, "only target can reject")
			return
		}
		call.State = "rejected"
		call.EndedAt = nowUnix()
		call.EndReason = "rejected"
	case "end":
		call.State = "ended"
		call.EndedAt = nowUnix()
		call.EndReason = "ended"
	}
	call.UpdatedAt = nowUnix()
	a.store.UpdateCall(call)
	a.router.notifyCall(r.Context(), call, "call."+action, map[string]any{"call": toCallView(call), "actor": user.ID}, user.ID, client.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "call": toCallView(a.store.GetCall(call.ID))})
}

func (a *App) handleCallSignal(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "calls")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "call id required")
		return
	}
	call := a.store.GetCall(id)
	if call == nil {
		writeErr(w, http.StatusNotFound, "call not found")
		return
	}
	if !isCallParticipant(call, user.ID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	if call.State == "ended" || call.State == "rejected" {
		writeErr(w, http.StatusConflict, "call is not active")
		return
	}
	var req struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
		Seq     int64           `json:"seq"`
	}
	if !decodeJSON(w, r, 128<<10, &req, true) {
		return
	}
	typ := strings.ToLower(strings.TrimSpace(req.Type))
	switch typ {
	case "offer", "answer", "ice", "renegotiate", "bye":
	default:
		writeErr(w, http.StatusBadRequest, "invalid signal type")
		return
	}
	if len(req.Payload) == 0 || len(req.Payload) > 64<<10 || !json.Valid(req.Payload) {
		writeErr(w, http.StatusBadRequest, "invalid signal payload")
		return
	}
	sig := Signal{
		ID: newID("sig_", 12), FromUserID: user.ID,
		Type: typ, Payload: req.Payload, CreatedAt: nowUnix(),
	}
	sig, ok = a.store.AddSignal(call.ID, sig)
	if !ok {
		writeErr(w, http.StatusNotFound, "call not found")
		return
	}
	delivered := a.router.notifyCall(r.Context(), call, "call.signal", map[string]any{
		"call_id": call.ID, "from_user_id": user.ID, "to_user_id": call.ToUserID,
		"type": typ, "seq": sig.Seq, "payload": req.Payload,
	}, user.ID, client.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "call_id": call.ID, "signal_id": sig.ID, "seq": sig.Seq,
		"delivered": delivered, "state": call.State,
	})
}

func (a *App) handleCallSignals(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "call id required")
		return
	}
	call := a.store.GetCall(id)
	if call == nil {
		writeErr(w, http.StatusNotFound, "call not found")
		return
	}
	if !isCallParticipant(call, user.ID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
	wait, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("wait")))
	if wait < 0 {
		wait = 0
	}
	if wait > 25 {
		wait = 25
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		signals, state, last := a.store.SignalsSince(call.ID, since)
		if len(signals) > 0 || state == "ended" || state == "rejected" || time.Now().After(deadline) {
			writeJSON(w, http.StatusOK, map[string]any{
				"call_id": call.ID, "signals": signals, "next": last,
				"call_state": state, "time": nowUnix(),
			})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

type connectionView struct {
	ID             string            `json:"connection_id"`
	UserID         string            `json:"user_id"`
	NodeID         string            `json:"node_id"`
	ClientID       string            `json:"client_id"`
	Kind           string            `json:"kind"`
	Transport      string            `json:"transport"`
	Status         string            `json:"status"`
	Encrypted      bool              `json:"encrypted"`
	KeyFingerprint string            `json:"key_fingerprint,omitempty"`
	PeerUserID     string            `json:"peer_user_id,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	CreatedAt      int64             `json:"created_at"`
	UpdatedAt      int64             `json:"updated_at"`
	ExpiresAt      int64             `json:"expires_at"`
	MessageCount   int               `json:"message_count"`
}

func toConnectionView(c *Connection) connectionView {
	if c == nil {
		return connectionView{}
	}
	return connectionView{
		ID: c.ID, UserID: c.UserID, NodeID: c.NodeID, ClientID: c.ClientID,
		Kind: c.Kind, Transport: c.Transport, Status: c.Status, Encrypted: c.Encrypted,
		KeyFingerprint: c.KeyFingerprint, PeerUserID: c.PeerUserID, Metadata: c.Metadata,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, ExpiresAt: c.ExpiresAt,
		MessageCount: len(c.Messages),
	}
}

func (r *Router) notifyConnection(ctx context.Context, conn *Connection, service string, payload any, userID, clientID string) bool {
	candidates, err := r.Select(RouteRequest{Service: "connections", PreferredNodeID: conn.NodeID})
	if err != nil {
		return false
	}
	ordered := make([]Candidate, 0, len(candidates))
	for _, c := range candidates {
		if c.ServerID == conn.NodeID {
			ordered = append(ordered, c)
		}
	}
	for _, c := range candidates {
		if c.ServerID != conn.NodeID {
			ordered = append(ordered, c)
		}
	}
	maxAttempts := r.cfg.ForwardRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	for i, c := range ordered {
		if i >= maxAttempts {
			break
		}
		node := r.store.GetServer(c.ServerID)
		if node == nil {
			continue
		}
		if c.Self || node.ID == r.store.SelfServerID() {
			conn.NodeID = c.ServerID
			conn.UpdatedAt = nowUnix()
			r.store.UpdateConnection(conn)
			return true
		}
		if _, ferr := r.forwardExecute(ctx, node, service, payload, userID, clientID); ferr == nil {
			conn.NodeID = c.ServerID
			conn.UpdatedAt = nowUnix()
			r.store.UpdateConnection(conn)
			return true
		}
		r.store.MarkNodeFailure(c.ServerID)
	}
	return false
}

func (a *App) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "connections")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		NodeID           string            `json:"node_id"`
		Kind             string            `json:"kind"`
		Transport        string            `json:"transport"`
		Encrypted        *bool             `json:"encrypted"`
		KeyFingerprint   string            `json:"key_fingerprint"`
		PeerUserID       string            `json:"peer_user_id"`
		ExpiresInSeconds int64             `json:"expires_in_seconds"`
		Metadata         map[string]string `json:"metadata"`
		Latitude         float64           `json:"latitude"`
		Longitude        float64           `json:"longitude"`
	}
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "assistant"
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	if transport == "" {
		if a.cfg.WebRTCEnabled {
			transport = "webrtc"
		} else {
			transport = "relay"
		}
	}
	if transport != "webrtc" && transport != "relay" {
		writeErr(w, http.StatusBadRequest, "invalid transport")
		return
	}
	encrypted := true
	if req.Encrypted != nil {
		encrypted = *req.Encrypted
	}
	if len(req.KeyFingerprint) > 128 {
		writeErr(w, http.StatusBadRequest, "invalid key fingerprint")
		return
	}
	peer := strings.TrimSpace(req.PeerUserID)
	if peer != "" {
		p := a.store.GetUser(peer)
		if p == nil || p.Status != "active" {
			writeErr(w, http.StatusNotFound, "peer user not found")
			return
		}
	}
	routeReq := RouteRequest{
		Service: "connections", ForceNodeID: strings.TrimSpace(req.NodeID),
		Latitude: req.Latitude, Longitude: req.Longitude,
		HasLocation: validCoords(req.Latitude, req.Longitude),
	}
	candidates, err := a.router.Select(routeReq)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	expires := req.ExpiresInSeconds
	if expires < 60 {
		expires = 3600
	}
	if expires > 86400 {
		expires = 86400
	}
	conn := &Connection{
		ID: newID("con_", 12), UserID: user.ID, NodeID: candidates[0].ServerID,
		ClientID: client.ID, Kind: kind, Transport: transport, Status: "open",
		Encrypted: encrypted, KeyFingerprint: req.KeyFingerprint, PeerUserID: peer,
		Metadata: req.Metadata, CreatedAt: nowUnix(), UpdatedAt: nowUnix(),
		ExpiresAt: nowUnix() + expires,
	}
	if err := a.store.CreateConnection(conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create connection")
		return
	}
	a.store.SetUserPresence(user.ID, conn.NodeID)
	a.router.notifyConnection(r.Context(), conn, "connection.open", map[string]any{
		"connection": toConnectionView(conn), "user": toUserView(user),
	}, user.ID, client.ID)
	conn = a.store.GetConnection(conn.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"connection":      toConnectionView(conn),
		"selected_server": a.router.nodeView(a.store.GetServer(conn.NodeID)),
		"relay": map[string]any{
			"encrypted": encrypted, "transport": transport,
			"messages_url": "/api/v1/connections/" + conn.ID + "/messages",
		},
		"expires_at": conn.ExpiresAt,
	})
}

func (a *App) handleListConnections(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	list := a.store.ListConnectionsForUser(user.ID)
	out := make([]connectionView, 0, len(list))
	for _, c := range list {
		out = append(out, toConnectionView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": out, "count": len(out)})
}

func (a *App) handleGetConnection(w http.ResponseWriter, r *http.Request) {
	master := a.auth.IsMaster(r)
	userID := ""
	if !master {
		user, _, ok := a.auth.RequireUser(w, r)
		if !ok {
			return
		}
		userID = user.ID
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "connection id required")
		return
	}
	conn := a.store.GetConnection(id)
	if conn == nil {
		writeErr(w, http.StatusNotFound, "connection not found")
		return
	}
	if conn.UserID != userID && !master {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connection":      toConnectionView(conn),
		"selected_server": a.router.nodeView(a.store.GetServer(conn.NodeID)),
	})
}

func (a *App) handleCloseConnection(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "connections")
	if !ok {
		return
	}
	master := a.auth.IsMaster(r)
	userID := ""
	if !master {
		user, _, ok := a.auth.RequireUser(w, r)
		if !ok {
			return
		}
		userID = user.ID
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "connection id required")
		return
	}
	conn := a.store.GetConnection(id)
	if conn == nil {
		writeErr(w, http.StatusNotFound, "connection not found")
		return
	}
	if conn.UserID != userID && !master {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	conn.Status = "closed"
	conn.UpdatedAt = nowUnix()
	a.store.UpdateConnection(conn)
	a.store.SetUserPresence(conn.UserID, "")
	if userID == "" {
		userID = conn.UserID
	}
	a.router.notifyConnection(r.Context(), conn, "connection.close", map[string]any{"connection": toConnectionView(conn)}, userID, client.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "connection": toConnectionView(a.store.GetConnection(conn.ID))})
}

func (a *App) handleConnectionMessage(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "connections")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "connection id required")
		return
	}
	conn := a.store.GetConnection(id)
	if conn == nil {
		writeErr(w, http.StatusNotFound, "connection not found")
		return
	}
	if conn.UserID != user.ID {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	if conn.Status != "open" {
		writeErr(w, http.StatusConflict, "connection closed")
		return
	}
	var req struct {
		Payload json.RawMessage `json:"payload"`
		Seq     int64           `json:"seq"`
	}
	if !decodeJSON(w, r, 128<<10, &req, true) {
		return
	}
	if len(req.Payload) == 0 || len(req.Payload) > 64<<10 || !json.Valid(req.Payload) {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	seq := req.Seq
	if seq <= 0 {
		seq = time.Now().UnixNano()
	}
	msg := RelayMessage{
		ID: newID("msg_", 12), Seq: seq, FromUserID: user.ID,
		Payload: req.Payload, CreatedAt: nowUnix(),
	}
	if !a.store.AddRelayMessage(conn.ID, msg) {
		writeErr(w, http.StatusNotFound, "connection not found")
		return
	}
	delivered := a.router.notifyConnection(r.Context(), conn, "connection.message", map[string]any{
		"connection_id": conn.ID, "from_user_id": user.ID, "peer_user_id": conn.PeerUserID,
		"seq": seq, "payload": req.Payload,
	}, user.ID, client.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "connection_id": conn.ID, "message_id": msg.ID,
		"seq": seq, "delivered": delivered,
	})
}

func (a *App) handleConnectionMessages(w http.ResponseWriter, r *http.Request) {
	master := a.auth.IsMaster(r)
	userID := ""
	if !master {
		user, _, ok := a.auth.RequireUser(w, r)
		if !ok {
			return
		}
		userID = user.ID
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "connection id required")
		return
	}
	conn := a.store.GetConnection(id)
	if conn == nil {
		writeErr(w, http.StatusNotFound, "connection not found")
		return
	}
	if conn.UserID != userID && !master {
		writeErr(w, http.StatusForbidden, "forbidden")
		return
	}
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
	wait, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("wait")))
	if wait < 0 {
		wait = 0
	}
	if wait > 25 {
		wait = 25
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		messages, status, last := a.store.MessagesSince(conn.ID, since)
		if len(messages) > 0 || status == "closed" || time.Now().After(deadline) {
			writeJSON(w, http.StatusOK, map[string]any{
				"connection_id": conn.ID, "messages": messages, "next": last,
				"status": status, "time": nowUnix(),
			})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}
