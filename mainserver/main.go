package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type Config struct {
	Addr               string
	Port               string
	DataDir            string
	PublicAddress      string
	ServerID           string
	Version            string
	MasterKey          string
	MasterKeyHash      string
	MasterKeyFile      string
	EnrollmentKey      string
	EnrollmentKeyFile  string
	AllowedOrigins     []string
	Location           string
	Latitude           float64
	Longitude          float64
	Capacity           int
	Services           []string
	SearchProvider     string
	SearchAPIKey       string
	SearchBaseURL      string
	SearchTimeout      time.Duration
	HeartbeatInterval  time.Duration
	HeartbeatTimeout   time.Duration
	UnhealthyAfter     time.Duration
	OfflineAfterSec    int64
	UnhealthyAfterSec  int64
	ForwardTimeout     time.Duration
	ForwardRetries     int
	NodeInsecureTLS    bool
	RoutingStrategy    string
	WeightLatency      float64
	WeightLoad         float64
	WeightDistance     float64
	WeightCapacity     float64
	WeightAvailability float64
	WeightQuality      float64
	MaxDistanceKM      float64
	UnhealthyLoad      float64
	SelfLoad           float64
	MaxBody            int64
	TLSCert            string
	TLSKey             string
	TrustProxy         bool
	UserTokenTTL       time.Duration
	RateLimit          int
	AuthRateLimit      int
	NodeRateLimit      int
	ICE                []ICEServer
	STUNURLs           []string
	TURNURLs           []string
	TURNSecret         string
	TURNTTL            time.Duration
	WebRTCEnabled      bool
	TTSEnabled         bool
	TTSVoice           string
	TTSPython          string
	TTSModel           string
}

func loadConfig() *Config {
	cfg := &Config{
		Addr:               env("MAIN_ADDR", "0.0.0.0"),
		Port:               env("MAIN_PORT", "7090"),
		DataDir:            env("MAIN_DATA_DIR", "data"),
		PublicAddress:      strings.TrimSpace(os.Getenv("MAIN_PUBLIC_ADDRESS")),
		ServerID:           strings.TrimSpace(os.Getenv("MAIN_SERVER_ID")),
		Version:            env("MAIN_VERSION", "1.0.0"),
		MasterKey:          strings.TrimSpace(os.Getenv("MAIN_MASTER_KEY")),
		MasterKeyHash:      strings.TrimSpace(os.Getenv("MAIN_MASTER_KEY_SHA256")),
		MasterKeyFile:      strings.TrimSpace(os.Getenv("MAIN_MASTER_KEY_FILE")),
		EnrollmentKey:      strings.TrimSpace(os.Getenv("MAIN_ENROLLMENT_KEY")),
		EnrollmentKeyFile:  strings.TrimSpace(os.Getenv("MAIN_ENROLLMENT_KEY_FILE")),
		AllowedOrigins:     envList("MAIN_ALLOWED_ORIGINS", ""),
		Location:           env("MAIN_LOCATION", "main"),
		Latitude:           envFloat("MAIN_LAT", 0),
		Longitude:          envFloat("MAIN_LON", 0),
		Capacity:           envInt("MAIN_CAPACITY", 500),
		Services:           envList("MAIN_SERVICES", "search,calls,connections,auth,api"),
		SearchProvider:     strings.ToLower(env("MAIN_SEARCH_PROVIDER", "auto")),
		SearchAPIKey:       strings.TrimSpace(os.Getenv("MAIN_SEARCH_API_KEY")),
		SearchBaseURL:      env("MAIN_SEARCH_BASE_URL", "https://api.synapicsearch.com/api/search"),
		SearchTimeout:      envDuration("MAIN_SEARCH_TIMEOUT", 8*time.Second),
		HeartbeatInterval:  envDuration("MAIN_HEARTBEAT_INTERVAL", 15*time.Second),
		HeartbeatTimeout:   envDuration("MAIN_HEARTBEAT_TIMEOUT", 45*time.Second),
		UnhealthyAfter:     envDuration("MAIN_UNHEALTHY_AFTER", 30*time.Second),
		ForwardTimeout:     envDuration("MAIN_FORWARD_TIMEOUT", 5*time.Second),
		ForwardRetries:     envInt("MAIN_FORWARD_RETRIES", 2),
		NodeInsecureTLS:    envBool("MAIN_NODE_INSECURE_TLS", false),
		RoutingStrategy:    strings.ToLower(env("MAIN_ROUTING_STRATEGY", "score")),
		WeightLatency:      envFloat("MAIN_WEIGHT_LATENCY", 0.30),
		WeightLoad:         envFloat("MAIN_WEIGHT_LOAD", 0.25),
		WeightDistance:     envFloat("MAIN_WEIGHT_DISTANCE", 0.15),
		WeightCapacity:     envFloat("MAIN_WEIGHT_CAPACITY", 0.10),
		WeightAvailability: envFloat("MAIN_WEIGHT_AVAILABILITY", 0.10),
		WeightQuality:      envFloat("MAIN_WEIGHT_QUALITY", 0.10),
		MaxDistanceKM:      envFloat("MAIN_MAX_DISTANCE_KM", 5000),
		UnhealthyLoad:      envFloat("MAIN_UNHEALTHY_LOAD", 0.90),
		SelfLoad:           envFloat("MAIN_SELF_LOAD", 0),
		MaxBody:            int64(envInt("MAIN_MAX_BODY_BYTES", 1<<20)),
		TLSCert:            strings.TrimSpace(os.Getenv("MAIN_TLS_CERT")),
		TLSKey:             strings.TrimSpace(os.Getenv("MAIN_TLS_KEY")),
		TrustProxy:         envBool("MAIN_TRUST_PROXY", false),
		UserTokenTTL:       envDuration("MAIN_USER_TOKEN_TTL", 24*time.Hour),
		RateLimit:          envInt("MAIN_RATE_LIMIT", 600),
		AuthRateLimit:      envInt("MAIN_AUTH_RATE_LIMIT", 20),
		NodeRateLimit:      envInt("MAIN_NODE_RATE_LIMIT", 240),
		STUNURLs:           envCSV("MAIN_STUN_URLS"),
		TURNURLs:           envCSV("MAIN_TURN_URLS"),
		TURNSecret:         strings.TrimSpace(os.Getenv("MAIN_TURN_SECRET")),
		TURNTTL:            envDuration("MAIN_TURN_TTL", time.Hour),
		WebRTCEnabled:      envBool("MAIN_WEBRTC_ENABLED", true),
		TTSEnabled:         envBool("MAIN_TTS_ENABLED", true),
		TTSVoice:           env("MAIN_TTS_VOICE", "male_2"),
		TTSPython:          env("MAIN_TTS_PYTHON", "python3"),
		TTSModel:           env("MAIN_TTS_MODEL", "pocket-tts-turkish"),
	}
	cfg.OfflineAfterSec = int64(cfg.HeartbeatTimeout.Seconds())
	cfg.UnhealthyAfterSec = int64(cfg.UnhealthyAfter.Seconds())
	if cfg.PublicAddress == "" {
		if cfg.Addr == "0.0.0.0" || cfg.Addr == "::" || cfg.Addr == "" {
			cfg.PublicAddress = "127.0.0.1"
		} else {
			cfg.PublicAddress = cfg.Addr
		}
	}
	if cfg.EnrollmentKey == "" && cfg.EnrollmentKeyFile != "" {
		if b, err := os.ReadFile(cfg.EnrollmentKeyFile); err == nil {
			cfg.EnrollmentKey = strings.TrimSpace(string(b))
		}
	}
	if raw := strings.TrimSpace(os.Getenv("MAIN_ICE_SERVERS")); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg.ICE)
	}
	if len(cfg.STUNURLs) == 0 {
		for _, u := range cfg.TURNURLs {
			if host := turnHost(u); host != "" {
				cfg.STUNURLs = []string{"stun:" + host}
				break
			}
		}
	}
	if cfg.TURNTTL <= 0 {
		cfg.TURNTTL = time.Hour
	}
	if cfg.ForwardRetries < 0 {
		cfg.ForwardRetries = 0
	}
	if cfg.Capacity < 1 {
		cfg.Capacity = 1
	}
	if cfg.SearchTimeout < time.Second {
		cfg.SearchTimeout = time.Second
	}
	return cfg
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envFloat(k string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return n
}

func envBool(k string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func envDuration(k string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return def
}

func envList(k, def string) []string {
	raw := env(k, def)
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, p := range strings.Split(raw, ",") {
		s := strings.ToLower(strings.TrimSpace(p))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func envCSV(k string) []string {
	raw := strings.TrimSpace(os.Getenv(k))
	out := make([]string, 0)
	for _, p := range strings.Split(raw, ",") {
		s := strings.TrimSpace(p)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func turnHost(raw string) string {
	v := strings.TrimSpace(raw)
	lower := strings.ToLower(v)
	switch {
	case strings.HasPrefix(lower, "turns:"):
		v = v[len("turns:"):]
	case strings.HasPrefix(lower, "turn:"):
		v = v[len("turn:"):]
	default:
		return ""
	}
	if i := strings.IndexAny(v, "?"); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '/'); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

type App struct {
	cfg    *Config
	store  *Store
	auth   *Auth
	router *Router
	log    *slog.Logger
	ai     *aiCipher
	tts    *ttsService
}

func NewApp(cfg *Config, store *Store, auth *Auth, router *Router, log *slog.Logger) *App {
	app := &App{cfg: cfg, store: store, auth: auth, router: router, log: log, ai: loadAICipher(cfg.DataDir, log)}
	app.tts = newTTSService(cfg, log)
	app.tts.warm()
	return app
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.handleHealth)
	mux.HandleFunc("GET /api/v1/health", a.handleHealth)
	mux.HandleFunc("GET /api/v1/meta", a.handleMeta)

	mux.HandleFunc("POST /api/v1/auth/register", a.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", a.handleLogout)
	mux.HandleFunc("POST /api/v1/auth/refresh", a.handleRefresh)
	mux.HandleFunc("GET /api/v1/auth/me", a.handleMe)
	mux.HandleFunc("GET /api/v1/auth/client", a.handleClientInfo)
	mux.HandleFunc("POST /api/v1/auth/clients", a.handleCreateClient)
	mux.HandleFunc("GET /api/v1/auth/clients", a.handleListClients)
	mux.HandleFunc("DELETE /api/v1/auth/clients/{id}", a.handleRevokeClient)
	mux.HandleFunc("POST /api/v1/auth/clients/{id}/rotate", a.handleRotateClient)
	mux.HandleFunc("POST /api/v1/auth/master/rotate", a.handleRotateMaster)

	mux.HandleFunc("GET /api/v1/users", a.handleListUsers)
	mux.HandleFunc("GET /api/v1/users/lookup", a.handleLookupUser)
	mux.HandleFunc("GET /api/v1/users/{id}", a.handleGetUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}", a.handlePatchUser)
	mux.HandleFunc("DELETE /api/v1/users/{id}", a.handleDeleteUser)
	mux.HandleFunc("POST /api/v1/users/{id}/revoke", a.handleRevokeUser)
	mux.HandleFunc("POST /api/v1/users/{id}/token", a.handleIssueUserToken)
	mux.HandleFunc("GET /api/v1/users/{id}/connection", a.handleUserConnection)
	mux.HandleFunc("POST /api/v1/users/{id}/presence", a.handlePresence)

	mux.HandleFunc("GET /api/v1/servers", a.handleListServers)
	mux.HandleFunc("POST /api/v1/servers", a.handleProvisionServer)
	mux.HandleFunc("GET /api/v1/servers/discovery", a.handleDiscovery)
	mux.HandleFunc("POST /api/v1/servers/register", a.handleRegisterServer)
	mux.HandleFunc("POST /api/v1/servers/unregister", a.handleUnregisterServer)
	mux.HandleFunc("POST /api/v1/servers/heartbeat", a.handleHeartbeat)
	mux.HandleFunc("GET /api/v1/servers/{id}", a.handleGetServer)
	mux.HandleFunc("DELETE /api/v1/servers/{id}", a.handleDeleteServer)
	mux.HandleFunc("POST /api/v1/servers/{id}/revoke", a.handleRevokeServer)
	mux.HandleFunc("POST /api/v1/servers/{id}/rotate", a.handleRotateServer)
	mux.HandleFunc("POST /api/v1/servers/{id}/drain", a.handleDrainServer)

	mux.HandleFunc("GET /api/v1/routing/config", a.handleGetRouting)
	mux.HandleFunc("PUT /api/v1/routing/config", a.handleSetRouting)
	mux.HandleFunc("POST /api/v1/routing/preview", a.handlePreviewRoute)
	mux.HandleFunc("GET /api/v1/routing/recent", a.handleRecentRoutes)

	mux.HandleFunc("POST /api/v1/search", a.handleSearch)
	mux.HandleFunc("POST /api/v1/chat", a.handleChat)

	mux.HandleFunc("GET /api/v1/ai/providers", a.handleAIProviders)
	mux.HandleFunc("POST /api/v1/ai/providers", a.handleAIProviders)
	mux.HandleFunc("GET /api/v1/ai/providers/{id}", a.handleAIProviderItem)
	mux.HandleFunc("PATCH /api/v1/ai/providers/{id}", a.handleAIProviderItem)
	mux.HandleFunc("DELETE /api/v1/ai/providers/{id}", a.handleAIProviderItem)
	mux.HandleFunc("POST /api/v1/ai/providers/{id}/test", a.handleAIProviderTest)
	mux.HandleFunc("POST /api/v1/ai/providers/{id}/activate", a.handleAIProviderActivate)
	mux.HandleFunc("DELETE /api/v1/ai/providers/{id}/activate", a.handleAIProviderActivate)
	mux.HandleFunc("GET /api/v1/ai/providers/{id}/models", a.handleAIProviderModels)

	mux.HandleFunc("GET /api/v1/tasks", a.handleTasks)
	mux.HandleFunc("POST /api/v1/tasks", a.handleTasks)
	mux.HandleFunc("GET /api/v1/tasks/{id}", a.handleTaskItem)
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", a.handleTaskItem)

	mux.HandleFunc("GET /api/v1/ice", a.handleICE)

	mux.HandleFunc("POST /api/v1/athena/call", a.handleAthenaCall)
	mux.HandleFunc("POST /api/v1/tts", a.handleTTS)
	mux.HandleFunc("/api/v1/control/", a.handleControl)

	mux.HandleFunc("POST /api/v1/calls", a.handleCreateCall)
	mux.HandleFunc("GET /api/v1/calls", a.handleListCalls)
	mux.HandleFunc("GET /api/v1/calls/events", a.handleCallEvents)
	mux.HandleFunc("GET /api/v1/calls/{id}", a.handleGetCall)
	mux.HandleFunc("POST /api/v1/calls/{id}/accept", a.handleCallAccept)
	mux.HandleFunc("POST /api/v1/calls/{id}/reject", a.handleCallReject)
	mux.HandleFunc("POST /api/v1/calls/{id}/end", a.handleCallEnd)
	mux.HandleFunc("POST /api/v1/calls/{id}/signal", a.handleCallSignal)
	mux.HandleFunc("GET /api/v1/calls/{id}/signals", a.handleCallSignals)

	mux.HandleFunc("POST /api/v1/connections", a.handleCreateConnection)
	mux.HandleFunc("GET /api/v1/connections", a.handleListConnections)
	mux.HandleFunc("GET /api/v1/connections/{id}", a.handleGetConnection)
	mux.HandleFunc("DELETE /api/v1/connections/{id}", a.handleCloseConnection)
	mux.HandleFunc("POST /api/v1/connections/{id}/messages", a.handleConnectionMessage)
	mux.HandleFunc("GET /api/v1/connections/{id}/messages", a.handleConnectionMessages)

	mux.HandleFunc("GET /api/v1/admin/overview", a.handleOverview)

	var h http.Handler = mux
	h = a.inFlight(h)
	h = a.replay(h)
	h = a.rateLimit(h)
	h = a.cors(h)
	h = a.security(h)
	h = a.logging(h)
	h = a.recoverer(h)
	return h
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"server_id": a.store.SelfServerID(),
		"type":      "main",
		"version":   a.cfg.Version,
		"time":      nowUnix(),
	})
}

func (a *App) handleMeta(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r)
	if !ok {
		return
	}
	self := a.store.GetServer(a.store.SelfServerID())
	writeJSON(w, http.StatusOK, map[string]any{
		"server_id": a.store.SelfServerID(),
		"type":      "main",
		"version":   a.cfg.Version,
		"services":  a.cfg.Services,
		"self":      a.router.nodeView(self),
		"capabilities": map[string]any{
			"search":      true,
			"chat":        true,
			"calls":       true,
			"connections": true,
			"webrtc":      a.cfg.WebRTCEnabled,
			"tts":         a.tts.enabled(),
			"control":     true,
			"e2e":         true,
			"signaling":   "long-poll",
			"ice":         true,
		},
		"endpoints": map[string]string{
			"auth":        "/api/v1/auth",
			"users":       "/api/v1/users",
			"servers":     "/api/v1/servers",
			"discovery":   "/api/v1/servers/discovery",
			"routing":     "/api/v1/routing",
			"search":      "/api/v1/search",
			"chat":        "/api/v1/chat",
			"ice":         "/api/v1/ice",
			"calls":       "/api/v1/calls",
			"events":      "/api/v1/calls/events",
			"connections": "/api/v1/connections",
		},
		"client_id": client.ID,
		"time":      nowUnix(),
	})
}

func (a *App) iceServers(userID string) []ICEServer {
	out := make([]ICEServer, 0, len(a.cfg.ICE)+2)
	for _, s := range a.cfg.ICE {
		out = append(out, s)
	}
	if len(a.cfg.TURNURLs) > 0 && a.cfg.TURNSecret != "" {
		ttl := int64(a.cfg.TURNTTL.Seconds())
		if ttl <= 0 {
			ttl = 3600
		}
		expires := nowUnix() + ttl
		username := strconv.FormatInt(expires, 10) + ":" + userID
		mac := hmac.New(sha1.New, []byte(a.cfg.TURNSecret))
		mac.Write([]byte(username))
		credential := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		out = append(out, ICEServer{URLs: a.cfg.TURNURLs, Username: username, Credential: credential})
	}
	if len(a.cfg.STUNURLs) > 0 {
		out = append(out, ICEServer{URLs: a.cfg.STUNURLs})
	}
	return out
}

func (a *App) handleICE(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	ttl := int64(a.cfg.TURNTTL.Seconds())
	if ttl <= 0 {
		ttl = 3600
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ice_servers": a.iceServers(user.ID),
		"webrtc":      a.cfg.WebRTCEnabled,
		"e2e":         true,
		"ttl":         ttl,
		"expires_at":  nowUnix() + ttl,
		"time":        nowUnix(),
	})
}

func (a *App) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if a.cfg.TLSCert != "" && a.cfg.TLSKey != "" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		allowed := a.corsOriginAllowed(r, origin)
		if origin != "" && allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Client-ID, X-Client-Secret, X-Main-Master, X-Server-ID, X-Node-Credential, X-Enrollment-Key, X-Request-ID, X-Requested-With")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
			w.Header().Set("Access-Control-Max-Age", "600")
			if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
			}
		}
		if r.Method == http.MethodOptions {
			if allowed {
				w.WriteHeader(http.StatusNoContent)
			} else {
				writeErr(w, http.StatusForbidden, "forbidden")
			}
			return
		}
		if !allowed {
			writeErr(w, http.StatusForbidden, "origin not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) corsOriginAllowed(r *http.Request, origin string) bool {
	if origin == "" {
		return true
	}
	normalized := strings.ToLower(strings.TrimRight(origin, "/"))
	for _, o := range a.cfg.AllowedOrigins {
		o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))
		if o == "*" || o == normalized {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	if host == requestHostname(r) {
		return true
	}
	if publicAddressHost(a.cfg.PublicAddress) == host {
		return true
	}
	return localNetworkHost(host)
}

func requestHostname(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

func publicAddressHost(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	if !strings.Contains(address, "://") {
		address = "//" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func localNetworkHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return true
		}
		v4 := ip.To4()
		return v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	return strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".ts.net")
}

func (a *App) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		group := rateGroup(r.URL.Path)
		limit := a.cfg.RateLimit
		switch group {
		case "auth", "admin":
			limit = a.cfg.AuthRateLimit
		case "node":
			limit = a.cfg.NodeRateLimit
		}
		ok, wait := a.auth.limiter.allow(clientIP(r, a.cfg.TrustProxy)+"|"+group, limit)
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			writeErr(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) replay(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if id := strings.TrimSpace(r.Header.Get("X-Request-ID")); id != "" {
				if !a.auth.replay.check(r.Method + "|" + r.URL.Path + "|" + id) {
					writeErr(w, http.StatusConflict, "duplicate request")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) inFlight(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.router.IncInFlight()
		defer a.router.DecInFlight()
		next.ServeHTTP(w, r)
	})
}

func (a *App) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		a.log.Info("http",
			"method", r.Method,
			"path", cleanText(r.URL.Path, 200),
			"status", sw.code,
			"dur_ms", time.Since(start).Milliseconds(),
			"request_id", cleanText(r.Header.Get("X-Request-ID"), 80),
		)
	})
}

func (a *App) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				a.log.Error("panic", "path", cleanText(r.URL.Path, 200))
				writeErr(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func rateGroup(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/auth"):
		return "auth"
	case strings.HasPrefix(path, "/api/v1/servers/heartbeat"), strings.HasPrefix(path, "/api/v1/servers/register"):
		return "node"
	case strings.HasPrefix(path, "/api/v1/admin"), strings.HasPrefix(path, "/api/v1/servers"), strings.HasPrefix(path, "/api/v1/routing"):
		return "admin"
	case strings.HasPrefix(path, "/api/v1/search"):
		return "search"
	case strings.HasPrefix(path, "/api/v1/calls"), strings.HasPrefix(path, "/api/v1/ice"):
		return "calls"
	case strings.HasPrefix(path, "/api/v1/connections"):
		return "connections"
	case strings.HasPrefix(path, "/api/v1/ai"):
		return "chat"
	default:
		return "general"
	}
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if i := strings.IndexByte(xff, ','); i >= 0 {
				xff = xff[:i]
			}
			if ip := net.ParseIP(strings.TrimSpace(xff)); ip != nil {
				return ip.String()
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

type statusWriter struct {
	http.ResponseWriter
	code int
	mu   sync.Mutex
}

func (s *statusWriter) WriteHeader(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ResponseWriter.Write(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, v any, strict bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func cleanText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) > max {
		r = r[:max]
	}
	return strings.Map(func(c rune) rune {
		if c == '\n' || c == '\r' || c == '\t' {
			return ' '
		}
		return c
	}, string(r))
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000.0
}

func validCoords(lat, lon float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180 && !(lat == 0 && lon == 0)
}

func resolveMaster(cfg *Config) (string, string, string) {
	if cfg.MasterKey != "" {
		return cfg.MasterKey, "", ""
	}
	if cfg.MasterKeyHash != "" {
		return "", strings.ToLower(strings.TrimSpace(cfg.MasterKeyHash)), ""
	}
	path := cfg.MasterKeyFile
	if path == "" {
		path = filepath.Join(cfg.DataDir, "master.key")
	}
	if b, err := os.ReadFile(path); err == nil {
		if v := strings.TrimSpace(string(b)); v != "" {
			return v, "", path
		}
	}
	key := newID("mst_", 32)
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	_ = os.WriteFile(path, []byte(key+"\n"), 0600)
	return key, "", path
}

func main() {
	addrFlag := flag.String("addr", "", "")
	portFlag := flag.String("port", "", "")
	dataFlag := flag.String("data", "", "")
	certFlag := flag.String("tls-cert", "", "")
	keyFlag := flag.String("tls-key", "", "")
	versionFlag := flag.Bool("version", false, "")
	flag.Parse()
	cfg := loadConfig()
	if *addrFlag != "" {
		cfg.Addr = strings.TrimSpace(*addrFlag)
	}
	if *portFlag != "" {
		cfg.Port = strings.TrimSpace(*portFlag)
	}
	if *dataFlag != "" {
		cfg.DataDir = strings.TrimSpace(*dataFlag)
	}
	if *certFlag != "" {
		cfg.TLSCert = strings.TrimSpace(*certFlag)
	}
	if *keyFlag != "" {
		cfg.TLSKey = strings.TrimSpace(*keyFlag)
	}
	if *versionFlag {
		fmt.Println(cfg.Version)
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	masterPlain, masterHash, masterFile := resolveMaster(cfg)
	store, err := NewStore(cfg)
	if err != nil {
		log.Error("state open failed", "err", err)
		os.Exit(1)
	}
	auth := NewAuth(cfg, store, masterPlain, masterHash, masterFile, log)
	router := NewRouter(cfg, store, auth, log)
	app := NewApp(cfg, store, auth, router, log)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go router.Run(ctx)
	go store.FlushLoop(ctx.Done())
	app.startTaskScheduler()
	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Addr, cfg.Port),
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	if cfg.TLSCert != "" && cfg.TLSKey != "" {
		go func() {
			errCh <- srv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		}()
	} else {
		go func() {
			errCh <- srv.ListenAndServe()
		}()
	}
	log.Info("mainserver listening",
		"addr", srv.Addr,
		"server_id", store.SelfServerID(),
		"type", "main",
		"services", strings.Join(cfg.Services, ","),
		"tls", cfg.TLSCert != "" && cfg.TLSKey != "",
		"data_dir", cfg.DataDir,
	)
	if masterFile != "" {
		log.Info("master key file", "path", masterFile)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-stop:
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
		}
	}
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	_ = store.Flush()
	log.Info("mainserver stopped")
}
