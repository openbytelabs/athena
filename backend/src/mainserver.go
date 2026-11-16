package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type MainSearchResult struct {
	Title   string  `json:"title"`
	URL     string  `json:"url"`
	Snippet string  `json:"snippet,omitempty"`
	Score   float64 `json:"score,omitempty"`
	Source  string  `json:"source,omitempty"`
}

type mainStatusError struct {
	Code int
	Msg  string
}

func (e *mainStatusError) Error() string { return e.Msg }

func mainErrorStatus(err error) int {
	var se *mainStatusError
	if errors.As(err, &se) {
		return se.Code
	}
	return 0
}

type MainClient struct {
	cfg            *Config
	log            *slog.Logger
	base           string
	http           *http.Client
	mu             sync.Mutex
	userMu         sync.Mutex
	userToken      string
	userID         string
	serverID       string
	nodeID         string
	nodeCredential string
	forwardSecret  string
	mainServerID   string
	heartbeat      time.Duration
	lastOK         int64
	lastError      string
	lastHeartbeat  int64
	started        bool
	statePath      string
	nonces         map[string]int64
	control        func(context.Context, string, json.RawMessage) (any, error)
}

type mainNodeState struct {
	ServerID     string `json:"server_id"`
	Credential   string `json:"credential"`
	MainServerID string `json:"main_server_id,omitempty"`
	UserToken    string `json:"user_token,omitempty"`
	UserID       string `json:"user_id,omitempty"`
}

func NewMainClient(cfg *Config, log *slog.Logger) *MainClient {
	base := strings.TrimRight(strings.TrimSpace(cfg.MainURL), "/")
	if base == "" {
		return nil
	}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: cfg.MainInsecureTLS,
		},
	}
	statePath := ""
	if explicit := strings.TrimSpace(cfg.MainStatePath); explicit != "" {
		statePath = explicit
	} else if d := strings.TrimSpace(dataDir()); d != "" {
		statePath = filepath.Join(d, "main-node.json")
	}
	c := &MainClient{
		cfg:            cfg,
		log:            log,
		base:           base,
		http:           &http.Client{Timeout: 20 * time.Second, Transport: tr},
		userToken:      strings.TrimSpace(cfg.MainUserToken),
		nodeID:         strings.TrimSpace(cfg.MainNodeID),
		nodeCredential: strings.TrimSpace(cfg.MainNodeCredential),
		heartbeat:      15 * time.Second,
		statePath:      statePath,
		nonces:         map[string]int64{},
	}
	if cfg.MainNode || (c.nodeID != "" && c.nodeCredential != "") || c.userToken != "" {
		c.loadNodeState()
	}
	return c
}

func (c *MainClient) loadNodeState() {
	if c == nil || c.statePath == "" {
		return
	}
	b, err := os.ReadFile(c.statePath)
	if err != nil {
		return
	}
	var st mainNodeState
	if json.Unmarshal(b, &st) != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.nodeID == "" {
		c.nodeID = strings.TrimSpace(st.ServerID)
	}
	if c.nodeCredential == "" {
		c.nodeCredential = strings.TrimSpace(st.Credential)
	}
	if c.serverID == "" {
		c.serverID = strings.TrimSpace(st.ServerID)
	}
	if c.mainServerID == "" {
		c.mainServerID = strings.TrimSpace(st.MainServerID)
	}
	if c.userToken == "" {
		c.userToken = strings.TrimSpace(st.UserToken)
	}
	if c.userID == "" {
		c.userID = strings.TrimSpace(st.UserID)
	}
}

func (c *MainClient) saveNodeState(serverID, credential, mainServerID string) {
	if c == nil || c.statePath == "" || serverID == "" || credential == "" {
		return
	}
	c.mu.Lock()
	userToken := c.userToken
	userID := c.userID
	c.mu.Unlock()
	raw, err := json.Marshal(mainNodeState{
		ServerID: serverID, Credential: credential, MainServerID: mainServerID,
		UserToken: userToken, UserID: userID,
	})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.statePath), 0700)
	_ = os.WriteFile(c.statePath, append(raw, '\n'), 0600)
}

func (c *MainClient) Start(ctx context.Context) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()
	if err := c.ensureUser(ctx); err != nil {
		c.noteError(err)
		c.log.Warn("main user bootstrap failed", "err", err)
	} else {
		c.noteOK()
		c.log.Info("main server connected", "url", c.base, "user_id", c.userIDValue())
		go c.keepSession(ctx)
	}
	if !c.nodeEnabled() {
		return
	}
	c.nodeLoop(ctx)
}

func (c *MainClient) keepSession(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Hour):
		}
		if c.userTokenValue() == "" {
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := c.refreshSession(rctx)
		cancel()
		if err != nil {
			c.noteError(err)
			c.log.Warn("main session refresh failed", "err", err)
			continue
		}
		c.noteOK()
	}
}

func (c *MainClient) nodeEnabled() bool {
	if c == nil {
		return false
	}
	if c.cfg.MainNode {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nodeID != "" && c.nodeCredential != ""
}

func (c *MainClient) nodeLoop(ctx context.Context) {
	backoff := 5 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		if c.forwardSecretValue() == "" {
			if err := c.registerNode(ctx); err != nil {
				c.noteError(err)
				status := mainErrorStatus(err)
				if status == http.StatusUnauthorized || status == http.StatusForbidden {
					if c.cfg.MainEnrollmentKey == "" {
						c.log.Warn("main node enrollment rejected, stopping node runtime", "status", status)
						return
					}
					c.clearNodeCredentials()
					c.log.Warn("main node enrollment rejected, retrying with enrollment key", "status", status)
					if !sleepCtx(ctx, backoff) {
						return
					}
					if backoff < 60*time.Second {
						backoff *= 2
					}
					continue
				}
				c.log.Warn("main node register failed", "err", err)
				if !sleepCtx(ctx, backoff) {
					return
				}
				if backoff < 60*time.Second {
					backoff *= 2
				}
				continue
			}
			backoff = 5 * time.Second
		}
		if err := c.sendHeartbeat(ctx); err != nil {
			c.noteError(err)
			status := mainErrorStatus(err)
			if status == http.StatusUnauthorized || status == http.StatusForbidden {
				if c.cfg.MainEnrollmentKey == "" {
					c.log.Warn("main node credential rejected, stopping node runtime", "status", status)
					return
				}
				c.clearNodeCredentials()
				c.log.Warn("main node credential rejected, re-enrolling", "status", status)
				if !sleepCtx(ctx, backoff) {
					return
				}
				continue
			}
			if status == http.StatusNotFound {
				if c.cfg.MainEnrollmentKey == "" {
					c.log.Warn("main node deleted, stopping node runtime")
					return
				}
				c.clearNodeCredentials()
				continue
			}
			c.log.Warn("main heartbeat failed", "err", err)
		} else {
			c.noteOK()
			c.noteHeartbeat()
		}
		if !sleepCtx(ctx, c.heartbeatInterval()) {
			return
		}
	}
}

func (c *MainClient) registerNode(ctx context.Context) error {
	if !c.nodeEnabled() {
		return errors.New("main node disabled")
	}
	hostname, address, port, scheme := c.nodeEndpoint()
	payload := map[string]any{
		"hostname":  hostname,
		"address":   address,
		"port":      port,
		"scheme":    scheme,
		"location":  "",
		"latitude":  0,
		"longitude": 0,
		"capacity":  c.capacity(),
		"services":  c.services(),
		"load":      0.1,
		"status":    "online",
		"metrics": map[string]any{
			"latency_ms":         0,
			"connection_quality": 1,
			"version":            "athena",
		},
		"sent_at": time.Now().Unix(),
	}
	c.mu.Lock()
	nodeID := c.nodeID
	nodeCredential := c.nodeCredential
	c.mu.Unlock()
	headers := map[string]string{}
	if nodeID != "" && nodeCredential != "" {
		headers["X-Server-ID"] = nodeID
		headers["Authorization"] = "Bearer " + nodeCredential
	} else if c.cfg.MainEnrollmentKey != "" {
		headers["X-Enrollment-Key"] = c.cfg.MainEnrollmentKey
	} else if c.userTokenValue() == "" {
		return errors.New("main node credentials not configured")
	}
	if c.cfg.MainEmail != "" && c.cfg.MainPassword != "" {
		_ = c.ensureUser(ctx)
	}
	if token := c.userTokenValue(); token != "" {
		headers["X-User-Token"] = token
	}
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/servers/register", payload, false, headers)
	if err != nil {
		return err
	}
	var out struct {
		ServerID                 string `json:"server_id"`
		Credential               string `json:"credential"`
		ForwardSecret            string `json:"forward_secret"`
		HeartbeatIntervalSeconds int    `json:"heartbeat_interval_seconds"`
		Main                     struct {
			ServerID string `json:"server_id"`
		} `json:"main"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if strings.TrimSpace(out.ServerID) == "" || strings.TrimSpace(out.ForwardSecret) == "" {
		return errors.New("main node registration incomplete")
	}
	c.mu.Lock()
	c.serverID = out.ServerID
	c.nodeID = out.ServerID
	c.forwardSecret = out.ForwardSecret
	c.mainServerID = strings.TrimSpace(out.Main.ServerID)
	if out.Credential != "" {
		c.nodeCredential = out.Credential
	}
	if out.HeartbeatIntervalSeconds >= 5 {
		c.heartbeat = time.Duration(out.HeartbeatIntervalSeconds) * time.Second
	}
	credential := c.nodeCredential
	mainServerID := c.mainServerID
	c.mu.Unlock()
	c.saveNodeState(out.ServerID, credential, mainServerID)
	c.log.Info("main node registered", "server_id", out.ServerID)
	return nil
}

func (c *MainClient) sendHeartbeat(ctx context.Context) error {
	c.mu.Lock()
	serverID := c.serverID
	credential := c.nodeCredential
	c.mu.Unlock()
	if serverID == "" || credential == "" {
		return errors.New("main node not registered")
	}
	hostname, address, port, scheme := c.nodeEndpoint()
	payload := map[string]any{
		"server_id": serverID,
		"hostname":  hostname,
		"address":   address,
		"port":      port,
		"scheme":    scheme,
		"location":  "",
		"latitude":  0,
		"longitude": 0,
		"load":      0.1,
		"capacity":  c.capacity(),
		"status":    "online",
		"services":  c.services(),
		"metrics": map[string]any{
			"latency_ms":         0,
			"connection_quality": 1,
			"version":            "athena",
		},
		"sent_at": time.Now().Unix(),
	}
	headers := map[string]string{
		"X-Server-ID":   serverID,
		"Authorization": "Bearer " + credential,
	}
	if c.cfg.MainEmail != "" && c.cfg.MainPassword != "" {
		if err := c.ensureUser(ctx); err == nil {
			if token := c.userTokenValue(); token != "" {
				headers["X-User-Token"] = token
			}
		}
	}
	if _, ok := headers["X-User-Token"]; !ok {
		if token := c.userTokenValue(); token != "" {
			headers["X-User-Token"] = token
		}
	}
	_, err := c.call(ctx, http.MethodPost, "/api/v1/servers/heartbeat", payload, false, headers)
	return err
}

func (c *MainClient) Search(ctx context.Context, query string) (string, error) {
	if c == nil {
		return "", errors.New("main server not configured")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errors.New("query required")
	}
	if err := c.ensureUser(ctx); err != nil {
		return "", err
	}
	body := map[string]any{"query": truncateRunes(query, 300), "limit": 8}
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/search", body, true, nil)
	if mainErrorStatus(err) == http.StatusUnauthorized {
		c.clearUserToken()
		if rerr := c.ensureUser(ctx); rerr == nil {
			raw, err = c.call(ctx, http.MethodPost, "/api/v1/search", body, true, nil)
		}
	}
	if err != nil {
		c.noteError(err)
		return "", err
	}
	var out struct {
		Results []MainSearchResult `json:"results"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		c.noteError(err)
		return "", err
	}
	c.noteOK()
	if len(out.Results) == 0 {
		return "no results", nil
	}
	var b strings.Builder
	for i, r := range out.Results {
		if i >= 8 {
			break
		}
		title := truncateRunes(strings.TrimSpace(r.Title), 120)
		desc := truncateRunes(strings.TrimSpace(r.Snippet), 300)
		link := truncateRunes(strings.TrimSpace(r.URL), 200)
		if title == "" {
			title = link
		}
		b.WriteString(fmt.Sprintf("%d. %s - %s (%s)\n", i+1, title, desc, link))
	}
	return strings.TrimSpace(b.String()), nil
}

func (c *MainClient) Status() map[string]any {
	if c == nil {
		return map[string]any{"enabled": false}
	}
	node := c.nodeEnabled()
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{
		"enabled":                    true,
		"url":                        c.base,
		"authenticated":              c.userToken != "",
		"user_id":                    c.userID,
		"node":                       node,
		"server_id":                  c.serverID,
		"main_server_id":             c.mainServerID,
		"last_ok":                    c.lastOK,
		"last_error":                 c.lastError,
		"last_heartbeat":             c.lastHeartbeat,
		"heartbeat_interval_seconds": int(c.heartbeat.Seconds()),
	}
}

func (c *MainClient) NodeID() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverID
}

func (c *MainClient) VerifyUser(ctx context.Context) (string, error) {
	if c == nil {
		return "", errors.New("main server not configured")
	}
	raw, err := c.call(ctx, http.MethodGet, "/api/v1/auth/me", nil, true, nil)
	if err != nil {
		return "", err
	}
	var out struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	id := strings.TrimSpace(out.User.ID)
	if id == "" {
		return "", errors.New("main server returned no user")
	}
	c.mu.Lock()
	c.userID = id
	c.mu.Unlock()
	return id, nil
}

func (c *MainClient) SetPresence(ctx context.Context) error {
	if c == nil {
		return errors.New("main server not configured")
	}
	c.mu.Lock()
	userID := c.userID
	serverID := c.serverID
	c.mu.Unlock()
	if userID == "" || serverID == "" {
		return errors.New("main node not registered")
	}
	_, err := c.call(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(userID)+"/presence", map[string]any{"node_id": serverID}, true, nil)
	return err
}

func (c *MainClient) ClearPresence(ctx context.Context) error {
	if c == nil {
		return errors.New("main server not configured")
	}
	c.mu.Lock()
	userID := c.userID
	c.mu.Unlock()
	if userID == "" {
		return nil
	}
	_, err := c.call(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(userID)+"/presence", map[string]any{"node_id": ""}, true, nil)
	return err
}

func (c *MainClient) UnregisterNode(ctx context.Context) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	serverID := c.serverID
	c.mu.Unlock()
	if serverID == "" {
		return nil
	}
	_, err := c.call(ctx, http.MethodPost, "/api/v1/servers/unregister", map[string]any{"node_id": serverID}, true, nil)
	return err
}

func (c *MainClient) VerifyNodeRequest(r *http.Request, body []byte) error {
	if c == nil {
		return errors.New("main server disabled")
	}
	c.mu.Lock()
	secret := c.forwardSecret
	expectedMain := c.mainServerID
	c.mu.Unlock()
	if secret == "" {
		return errors.New("node not registered")
	}
	mainID := strings.TrimSpace(r.Header.Get("X-Main-Server-ID"))
	if expectedMain != "" && mainID != expectedMain {
		return errors.New("main server mismatch")
	}
	ts := strings.TrimSpace(r.Header.Get("X-Main-Timestamp"))
	nonce := strings.TrimSpace(r.Header.Get("X-Main-Nonce"))
	sig := strings.TrimSpace(r.Header.Get("X-Main-Signature"))
	if ts == "" || nonce == "" || sig == "" || len(nonce) > 128 {
		return errors.New("missing signature")
	}
	seconds, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || absSeconds(time.Now().Unix()-seconds) > 120 {
		return errors.New("stale signature")
	}
	sum := sha256.Sum256(body)
	msg := strings.Join([]string{http.MethodPost, "/api/v1/node/execute", ts, nonce, hex.EncodeToString(sum[:])}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	want := hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(want), []byte(sig)) != 1 {
		return errors.New("bad signature")
	}
	if !c.acceptNonce(nonce) {
		return errors.New("replayed request")
	}
	return nil
}

func (c *MainClient) ExecuteNodeService(ctx context.Context, body []byte) (string, any, error) {
	var req struct {
		Service   string          `json:"service"`
		RequestID string          `json:"request_id"`
		UserID    string          `json:"user_id"`
		ClientID  string          `json:"client_id"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return "", nil, errors.New("invalid request")
	}
	service := strings.ToLower(strings.TrimSpace(req.Service))
	switch service {
	case "control":
		if c.control == nil {
			return service, nil, errors.New("control unavailable")
		}
		var cp struct {
			Action string `json:"action"`
		}
		if len(req.Payload) > 0 {
			if err := json.Unmarshal(req.Payload, &cp); err != nil {
				return service, nil, errors.New("invalid control payload")
			}
		}
		result, err := c.control(ctx, cp.Action, req.Payload)
		return service, result, err
	case "search":
		var sp struct {
			Query    string `json:"query"`
			Limit    int    `json:"limit"`
			Language string `json:"language"`
			Safe     bool   `json:"safe"`
		}
		if len(req.Payload) > 0 {
			if err := json.Unmarshal(req.Payload, &sp); err != nil {
				return service, nil, errors.New("invalid search payload")
			}
		}
		results, err := localSearchResults(ctx, c.cfg.SynapicAPIKey, sp.Query, sp.Limit)
		return service, results, err
	case "calls", "call.create", "call.accept", "call.reject", "call.end", "call.signal",
		"connections", "connection.open", "connection.message", "connection.close":
		c.mu.Lock()
		nodeID := c.serverID
		c.mu.Unlock()
		return service, map[string]any{"ack": true, "service": service, "node_id": nodeID}, nil
	default:
		return service, nil, fmt.Errorf("unsupported service: %s", service)
	}
}

func (c *MainClient) ensureUser(ctx context.Context) error {
	if c == nil {
		return errors.New("main server not configured")
	}
	c.userMu.Lock()
	defer c.userMu.Unlock()
	c.mu.Lock()
	token := c.userToken
	c.mu.Unlock()
	if token != "" {
		return nil
	}
	if c.cfg.MainEmail == "" || c.cfg.MainPassword == "" {
		return errors.New("main user credentials not configured")
	}
	if c.cfg.MainClientID == "" || c.cfg.MainClientSecret == "" {
		return errors.New("main client credentials not configured")
	}
	err := c.login(ctx)
	if err == nil {
		return nil
	}
	if mainErrorStatus(err) != http.StatusUnauthorized && mainErrorStatus(err) != http.StatusNotFound {
		return err
	}
	if rerr := c.registerUser(ctx); rerr != nil {
		if mainErrorStatus(rerr) == http.StatusConflict {
			return c.login(ctx)
		}
		return rerr
	}
	return nil
}

func (c *MainClient) login(ctx context.Context) error {
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": c.cfg.MainEmail, "password": c.cfg.MainPassword,
	}, false, nil)
	if err != nil {
		return err
	}
	return c.storeSession(raw)
}

func (c *MainClient) registerUser(ctx context.Context) error {
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email": c.cfg.MainEmail, "password": c.cfg.MainPassword, "name": "Athena",
	}, false, nil)
	if err != nil {
		return err
	}
	return c.storeSession(raw)
}

func (c *MainClient) storeSession(raw json.RawMessage) error {
	var out struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return errors.New("main server returned empty session")
	}
	c.mu.Lock()
	c.userToken = out.AccessToken
	c.userID = out.User.ID
	c.mu.Unlock()
	c.persistSession()
	return nil
}

func (c *MainClient) persistSession() {
	if c == nil || c.statePath == "" {
		return
	}
	c.mu.Lock()
	st := mainNodeState{
		ServerID:     c.serverID,
		Credential:   c.nodeCredential,
		MainServerID: c.mainServerID,
		UserToken:    c.userToken,
		UserID:       c.userID,
	}
	if st.ServerID == "" {
		st.ServerID = c.nodeID
	}
	c.mu.Unlock()
	if st.UserToken == "" {
		return
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.statePath), 0700)
	_ = os.WriteFile(c.statePath, append(raw, '\n'), 0600)
}

func (c *MainClient) refreshSession(ctx context.Context) error {
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/auth/refresh", nil, true, nil)
	if err != nil {
		return err
	}
	return c.storeSession(raw)
}

func (c *MainClient) call(ctx context.Context, method, path string, body any, withUser bool, headers map[string]string) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Athena/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.MainClientID != "" {
		req.Header.Set("X-Client-ID", c.cfg.MainClientID)
		req.Header.Set("X-Client-Secret", c.cfg.MainClientSecret)
	}
	if withUser {
		c.mu.Lock()
		token := c.userToken
		c.mu.Unlock()
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && strings.TrimSpace(e.Error) != "" {
			msg = strings.TrimSpace(e.Error)
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, &mainStatusError{Code: resp.StatusCode, Msg: truncateRunes(msg, 200)}
	}
	return json.RawMessage(data), nil
}

func (c *MainClient) nodeEndpoint() (string, string, int, string) {
	if raw := strings.TrimSpace(c.cfg.MainPublicURL); raw != "" {
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			scheme := strings.ToLower(u.Scheme)
			if scheme != "https" {
				scheme = "http"
			}
			port, _ := strconv.Atoi(u.Port())
			if port < 1 || port > 65535 {
				if scheme == "https" {
					port = 443
				} else {
					port = 80
				}
			}
			host := u.Hostname()
			return host, host, port, scheme
		}
	}
	address := strings.TrimSpace(c.cfg.Bind)
	if address == "" || address == "0.0.0.0" || address == "::" || address == "tailscale" {
		address = "127.0.0.1"
	}
	if ip := net.ParseIP(address); ip != nil && ip.IsUnspecified() {
		address = "127.0.0.1"
	}
	port, _ := strconv.Atoi(strings.TrimSpace(c.cfg.Port))
	if port < 1 || port > 65535 {
		port = 7777
	}
	return address, address, port, "http"
}

func (c *MainClient) capacity() int {
	if c.cfg.MainCapacity > 0 {
		return c.cfg.MainCapacity
	}
	return 100
}

func (c *MainClient) services() []string {
	if len(c.cfg.MainServices) > 0 {
		return c.cfg.MainServices
	}
	return []string{"search", "chat", "calls", "connections", "control"}
}

func (c *MainClient) heartbeatInterval() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.heartbeat < 5*time.Second {
		return 15 * time.Second
	}
	return c.heartbeat
}

func (c *MainClient) forwardSecretValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.forwardSecret
}

func (c *MainClient) userIDValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.userID
}

func (c *MainClient) userTokenValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.userToken
}

func (c *MainClient) clearUserToken() {
	c.mu.Lock()
	c.userToken = ""
	c.mu.Unlock()
}

func (c *MainClient) clearNodeCredentials() {
	c.mu.Lock()
	c.forwardSecret = ""
	c.serverID = ""
	c.nodeID = ""
	c.nodeCredential = ""
	c.mainServerID = ""
	path := c.statePath
	c.mu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

func (c *MainClient) noteOK() {
	c.mu.Lock()
	c.lastOK = time.Now().Unix()
	c.lastError = ""
	c.mu.Unlock()
}

func (c *MainClient) noteError(err error) {
	if err == nil {
		return
	}
	c.mu.Lock()
	c.lastError = truncateRunes(err.Error(), 200)
	c.mu.Unlock()
}

func (c *MainClient) noteHeartbeat() {
	c.mu.Lock()
	c.lastHeartbeat = time.Now().Unix()
	c.mu.Unlock()
}

func (c *MainClient) acceptNonce(nonce string) bool {
	now := time.Now().Unix()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.nonces == nil {
		c.nonces = map[string]int64{}
	}
	for k, t := range c.nonces {
		if now-t > 300 {
			delete(c.nonces, k)
		}
	}
	if _, ok := c.nonces[nonce]; ok {
		return false
	}
	if len(c.nonces) > 4096 {
		for k := range c.nonces {
			delete(c.nonces, k)
			if len(c.nonces) <= 2048 {
				break
			}
		}
	}
	c.nonces[nonce] = now
	return true
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func absSeconds(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func localSearchResults(ctx context.Context, apiKey, query string, limit int) ([]MainSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" || len([]rune(query)) > 500 {
		return nil, errors.New("invalid query")
	}
	if limit < 1 || limit > 20 {
		limit = 8
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("web search not configured")
	}
	u := "https://api.synapicsearch.com/api/search?q=" + url.QueryEscape(query) + "&apikey=" + url.QueryEscape(apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Athena/1.0")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("search api key rejected")
	}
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
	results := make([]MainSearchResult, 0, limit)
	for _, item := range out.Results {
		if len(results) >= limit {
			break
		}
		results = append(results, MainSearchResult{
			Title:   truncateRunes(strings.TrimSpace(item.Title), 200),
			URL:     truncateRunes(strings.TrimSpace(item.URL), 500),
			Snippet: truncateRunes(strings.TrimSpace(item.Description), 500),
			Score:   item.Score,
			Source:  "synapic",
		})
	}
	if len(results) == 0 {
		return nil, errors.New("search returned no results")
	}
	return results, nil
}

func (s *Server) handleMainStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if client := s.mainClient(); client != nil {
		writeJSON(w, http.StatusOK, client.Status())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
}

func (s *Server) handleMainSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	if !decodeJSON(w, r, 32<<10, &req) {
		return
	}
	query := strings.TrimSpace(truncateRunes(req.Query, 300))
	if query == "" {
		writeErr(w, http.StatusBadRequest, "query required")
		return
	}
	source := "local"
	reply := ""
	var err error
	if client := s.mainClient(); client != nil {
		reply, err = client.Search(r.Context(), query)
		if err == nil {
			source = "main"
		}
	}
	if source != "main" {
		reply, err = WebSearch(r.Context(), s.cfg.SynapicAPIKey, query)
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, truncateRunes(err.Error(), 200))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reply": reply, "source": source})
}

func (s *Server) handleNodeExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	client := s.mainClient()
	if client == nil {
		writeErr(w, http.StatusNotFound, "main server disabled")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := client.VerifyNodeRequest(r, body); err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var envelope struct {
		Service string          `json:"service"`
		Payload json.RawMessage `json:"payload"`
	}
	_ = json.Unmarshal(body, &envelope)
	if strings.EqualFold(strings.TrimSpace(envelope.Service), "chat") {
		var cp struct {
			Message          string    `json:"message"`
			Session          string    `json:"session"`
			Model            string    `json:"model"`
			Provider         *Provider `json:"provider"`
			SuppressSchedule bool      `json:"suppress_schedule"`
		}
		if len(envelope.Payload) > 0 {
			_ = json.Unmarshal(envelope.Payload, &cp)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
		defer cancel()
		reply, err := s.agent.RunWithOptions(ctx, cleanSession(cp.Session), cp.Message, cp.Model, normalizeRequestProvider(cp.Provider), RunOptions{SuppressSchedule: cp.SuppressSchedule})
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": false, "service": "chat", "node_id": client.NodeID(),
				"error": truncateRunes(err.Error(), 200),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "service": "chat", "node_id": client.NodeID(),
			"result": map[string]any{
				"reply":   SanitizeForSpeech(reply),
				"session": cleanSession(cp.Session),
				"engine":  s.agent.lastEngine(),
			},
		})
		return
	}
	service, result, err := client.ExecuteNodeService(r.Context(), body)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "service": service, "node_id": client.NodeID(),
			"error": truncateRunes(err.Error(), 200),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": service, "node_id": client.NodeID(), "result": result,
	})
}
