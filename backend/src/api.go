package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Server struct {
	cfg           *Config
	agent         *Agent
	main          *MainClient
	mainMu        sync.RWMutex
	mainCancel    context.CancelFunc
	monitor       *Monitor
	sched         *Scheduler
	log           *slog.Logger
	up            websocket.Upgrader
	lim           *rateLimiter
	phone         phoneRuntime
	remote        *remoteRuntime
	routesHandler http.Handler
	accMu         sync.RWMutex
	accURLs       []string
}

func NewServer(cfg *Config, a *Agent, m *Monitor, s *Scheduler, log *slog.Logger) *Server {
	srv := &Server{
		cfg:     cfg,
		agent:   a,
		main:    a.main,
		monitor: m,
		sched:   s,
		log:     log,
		lim:     newRateLimiter(),
	}
	srv.up = websocket.Upgrader{
		HandshakeTimeout: 10 * time.Second,
		CheckOrigin:      srv.originAllowed,
	}
	return srv
}

func (s *Server) AddAccessURL(u string) {
	u = strings.TrimSpace(u)
	if u == "" {
		return
	}
	s.accMu.Lock()
	defer s.accMu.Unlock()
	for _, e := range s.accURLs {
		if e == u {
			return
		}
	}
	s.accURLs = append(s.accURLs, u)
}

func (s *Server) RemoveAccessURL(u string) {
	u = strings.TrimSpace(u)
	if u == "" {
		return
	}
	s.accMu.Lock()
	defer s.accMu.Unlock()
	kept := s.accURLs[:0]
	for _, e := range s.accURLs {
		if e != u {
			kept = append(kept, e)
		}
	}
	s.accURLs = kept
}

func (s *Server) AccessURLs() []string {
	s.accMu.RLock()
	defer s.accMu.RUnlock()
	out := make([]string, len(s.accURLs))
	copy(out, s.accURLs)
	return out
}

type rateLimiter struct {
	mu      sync.Mutex
	hits    map[string][]int64
	window  int64
	strict  int
	relaxed int
	fast    int
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		hits:    make(map[string][]int64),
		window:  60,
		strict:  60,
		relaxed: 300,
		fast:    1800,
	}
}

func (l *rateLimiter) allow(ip string, strict bool) (bool, int64) {
	if strict {
		return l.take(ip+"|strict", l.strict)
	}
	return l.take(ip+"|relaxed", l.relaxed)
}

func (l *rateLimiter) allowFast(ip string) (bool, int64) {
	return l.take(ip+"|fast", l.fast)
}

func (l *rateLimiter) take(ip string, limit int) (bool, int64) {
	now := time.Now().Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 2048 {
		for k := range l.hits {
			delete(l.hits, k)
			if len(l.hits) <= 1024 {
				break
			}
		}
	}
	raw := l.hits[ip]
	kept := raw[:0]
	for _, t := range raw {
		if now-t < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		l.hits[ip] = kept
		wait := l.window - (now - kept[0]) + 1
		if wait < 1 {
			wait = 1
		}
		return false, wait
	}
	l.hits[ip] = append(kept, now)
	return true, 0
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) originAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	for _, o := range s.cfg.AllowedOrigins {
		if subtle.ConstantTimeCompare([]byte(origin), []byte(o)) == 1 {
			return true
		}
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if u.Host == r.Host {
		return true
	}
	return localNetworkHost(u.Hostname())
}

func localNetworkHost(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return true
		}
		v4 := ip.To4()
		return v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	return strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".ts.net")
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/chat", s.handleChat)
	mux.HandleFunc("/api/voice", s.handleVoice)
	mux.HandleFunc("/api/speech", s.handleSpeech)
	mux.HandleFunc("/api/web/open", s.handleWebOpen)
	mux.HandleFunc("/api/web/ping", s.handleWebPing)
	mux.HandleFunc("/api/system", s.handleSystem)
	mux.HandleFunc("/api/platform", s.handlePlatform)
	mux.HandleFunc("/api/scheduler", s.handleScheduler)
	mux.HandleFunc("/api/scheduler/", s.handleSchedulerItem)
	mux.HandleFunc("/api/test/telegram", s.handleTestTelegram)
	mux.HandleFunc("/api/test/slack", s.handleTestSlack)
	mux.HandleFunc("/api/test/discord", s.handleTestDiscord)
	mux.HandleFunc("/api/approvals", s.handleApprovals)
	mux.HandleFunc("/api/approvals/recent", s.handleApprovalsRecent)
	mux.HandleFunc("/api/config/keys", s.handleConfigKeys)
	mux.HandleFunc("/api/memory", s.handleMemory)
	mux.HandleFunc("/api/memory/", s.handleMemoryItem)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/sessions/", s.handleSessionItem)
	mux.HandleFunc("/api/folders", s.handleFolders)
	mux.HandleFunc("/api/folders/", s.handleFolderItem)
	mux.HandleFunc("/api/providers", s.handleProviders)
	mux.HandleFunc("/api/providers/", s.handleProviderItem)
	mux.HandleFunc("/api/providers/test/", s.handleProviderTest)
	mux.HandleFunc("/api/widgets", s.handleWidgets)
	mux.HandleFunc("/api/widgets/", s.handleWidgetItem)
	mux.HandleFunc("/api/weather", s.handleWeather)
	mux.HandleFunc("/api/dir", s.handleDir)
	mux.HandleFunc("/api/calendar", s.handleCalendar)
	mux.HandleFunc("/api/calendar/", s.handleCalendarItem)
	mux.HandleFunc("/api/games", s.handleGames)
	mux.HandleFunc("/api/games/status", s.handleGamesStatus)
	mux.HandleFunc("/api/games/launch", s.handleGamesLaunch)
	mux.HandleFunc("/api/control/status", s.handleControlStatus)
	mux.HandleFunc("/api/control/screen", s.handleControlScreen)
	mux.HandleFunc("/api/control/screenshot", s.handleControlScreenshot)
	mux.HandleFunc("/api/control/volume", s.handleControlVolume)
	mux.HandleFunc("/api/control/media", s.handleControlMedia)
	mux.HandleFunc("/api/control/power", s.handleControlPower)
	mux.HandleFunc("/api/control/apps", s.handleControlApps)
	mux.HandleFunc("/api/control/app", s.handleControlApp)
	mux.HandleFunc("/api/control/open", s.handleControlOpen)
	mux.HandleFunc("/api/control/reveal", s.handleControlReveal)
	mux.HandleFunc("/api/control/youtube", s.handleControlYouTube)
	mux.HandleFunc("/api/control/search", s.handleControlSearch)
	mux.HandleFunc("/api/control/settings", s.handleControlSettings)
	mux.HandleFunc("/api/control/clipboard", s.handleControlClipboard)
	mux.HandleFunc("/api/control/type", s.handleControlType)
	mux.HandleFunc("/api/control/key", s.handleControlKey)
	mux.HandleFunc("/api/control/mouse", s.handleControlMouse)
	mux.HandleFunc("/api/control/files", s.handleControlFiles)
	mux.HandleFunc("/api/control/files/upload", s.handleControlUpload)
	mux.HandleFunc("/api/control/files/download", s.handleControlDownload)
	mux.HandleFunc("/api/control/files/send", s.handleControlSend)
	mux.HandleFunc("/api/phone", s.handlePhone)
	mux.HandleFunc("/api/remote/status", s.remoteStatus)
	mux.HandleFunc("/api/remote/pair", s.remotePair)
	mux.HandleFunc("/api/remote/qr", s.remoteQR)
	mux.HandleFunc("/api/remote/audio/status", s.handleRemoteAudioStatus)
	mux.HandleFunc("/api/remote/audio/policy", s.handleRemoteAudioPolicy)
	mux.HandleFunc("/api/remote/audio/chunk", s.handleRemoteMicChunk)
	mux.HandleFunc("/api/remote/audio/phone", s.handleRemotePhoneAudio)
	mux.HandleFunc("/api/main", s.handleMainStatus)
	mux.HandleFunc("/api/main/link", s.handleMainLink)
	mux.HandleFunc("/api/main/unlink", s.handleMainUnlink)
	mux.HandleFunc("/api/main/search", s.handleMainSearch)
	mux.HandleFunc("/api/athena/call", s.handleAthenaCall)
	mux.HandleFunc("/api/v1/node/execute", s.handleNodeExecute)
	mux.HandleFunc("/ws/system", s.handleWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeErr(w, 405, "method not allowed")
			return
		}
		w.Write([]byte("ok"))
	})
	var h http.Handler = mux
	h = s.authMiddleware(h)
	h = s.corsMiddleware(h)
	h = logMiddleware(s.log, h)
	s.routesHandler = h
	return h
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		allowed := origin == "" || s.originAllowed(r)
		if origin != "" && allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Api-Key")
			w.Header().Set("Access-Control-Expose-Headers", "X-Transcript, X-Reply, X-Screen-Width, X-Screen-Height, X-Frame-Width, X-Frame-Height, X-Frame-At")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			if allowed {
				w.WriteHeader(http.StatusNoContent)
			} else {
				writeErr(w, 403, "forbidden")
			}
			return
		}
		if !allowed {
			writeErr(w, 403, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := s.cfg.APIToken
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/health" || r.URL.Path == "/api/v1/node/execute" || (!strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/ws/")) {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimSpace(r.Header.Get("X-Api-Key"))
		if got == "" {
			if ah := r.Header.Get("Authorization"); len(ah) > 7 && strings.EqualFold(ah[:7], "Bearer ") {
				got = strings.TrimSpace(ah[7:])
			}
		}
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeErr(w, 401, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) checkRate(w http.ResponseWriter, r *http.Request, strict bool) bool {
	ok, wait := s.lim.allow(clientIP(r), strict)
	if !ok {
		w.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
		writeErr(w, 429, fmt.Sprintf("rate limit exceeded, retry in %d seconds", wait))
		return false
	}
	return true
}

func (s *Server) checkRateFast(w http.ResponseWriter, r *http.Request) bool {
	ok, wait := s.lim.allowFast(clientIP(r))
	if !ok {
		w.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
		writeErr(w, 429, fmt.Sprintf("rate limit exceeded, retry in %d seconds", wait))
		return false
	}
	return true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, "invalid json")
		return false
	}
	return true
}

func cleanSession(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 64 {
		return "default"
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return "default"
		}
	}
	return v
}

func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func logClean(s string) string {
	return strings.Map(func(c rune) rune {
		if c == '\n' || c == '\r' {
			return ' '
		}
		return c
	}, truncateRunes(s, 500))
}

func validID(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

var wakeWordRe = regexp.MustCompile(`(?i)^\s*(hey+|hei+|ey)[\s,.:!-]*(athena|atena|atina)[\s,.:!-]*`)

func stripWakeWord(s string) string {
	t := wakeWordRe.ReplaceAllString(s, "")
	if strings.TrimSpace(t) == "" {
		return s
	}
	return t
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		Message          string    `json:"message"`
		Session          string    `json:"session"`
		Model            string    `json:"model"`
		Provider         *Provider `json:"provider"`
		SuppressSchedule bool      `json:"suppress_schedule"`
		Latitude         float64   `json:"latitude"`
		Longitude        float64   `json:"longitude"`
	}
	if !decodeJSON(w, r, 32<<10, &req) {
		return
	}
	req.Message = strings.TrimSpace(truncateRunes(req.Message, 4000))
	if req.Message == "" {
		writeErr(w, 400, "message required")
		return
	}
	req.Session = cleanSession(req.Session)
	s.log.Info("chat", "session", req.Session, "message", logClean(req.Message))
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	hasLocation := req.Latitude >= -90 && req.Latitude <= 90 && req.Longitude >= -180 && req.Longitude <= 180 && (req.Latitude != 0 || req.Longitude != 0)
	opts := RunOptions{
		SuppressSchedule: req.SuppressSchedule,
		Latitude:         req.Latitude,
		Longitude:        req.Longitude,
		HasLocation:      hasLocation,
	}
	reply, err := s.agent.RunWithOptions(ctx, req.Session, req.Message, req.Model, normalizeRequestProvider(req.Provider), opts)
	if err != nil {
		s.log.Error("chat agent failed", "err", err)
		writeErr(w, 500, "assistant unavailable")
		return
	}
	reply = SanitizeForSpeech(reply)
	s.log.Info("chat reply", "session", req.Session, "reply", logClean(reply))
	writeJSON(w, 200, map[string]any{"reply": reply, "session": req.Session, "engine": s.agent.lastEngine()})
}

func (s *Server) handleVoice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeErr(w, 400, "invalid form")
		return
	}
	fh, header, err := r.FormFile("audio")
	if err != nil {
		writeErr(w, 400, "audio file required (form field 'audio')")
		return
	}
	defer fh.Close()
	audio, err := io.ReadAll(io.LimitReader(fh, (10<<20)+1))
	if err != nil {
		s.log.Error("voice read failed", "err", err)
		writeErr(w, 500, "failed to read audio")
		return
	}
	if len(audio) > 10<<20 {
		writeErr(w, 413, "audio too large")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".webm", ".wav", ".mp3", ".m4a", ".mp4", ".mpeg", ".mpga", ".ogg", ".flac":
	default:
		ext = ".webm"
	}
	s.log.Info("voice request", "audio_bytes", len(audio), "format", ext)
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	text, err := TranscribeAudio(ctx, s.cfg.GroqAPIKey, s.cfg.WhisperModel, s.cfg.STTLanguage, audio, "voice"+ext)
	if err != nil {
		s.log.Error("voice stt failed", "err", err)
		writeErr(w, 500, "stt failed")
		return
	}
	text = stripWakeWord(strings.TrimSpace(truncateRunes(text, 4000)))
	session := cleanSession(r.FormValue("session"))
	s.log.Info("voice heard", "session", session, "text", logClean(text))
	var reply string
	if text == "" {
		reply = "Seni duyamadım, tekrar söyleyebilir misin?"
	} else {
		reply, err = s.agent.Run(ctx, session, text, "", nil)
		if err != nil {
			s.log.Error("voice agent failed", "err", err)
			writeErr(w, 500, "assistant unavailable")
			return
		}
	}
	reply = SanitizeForSpeech(reply)
	s.log.Info("voice reply", "session", session, "reply", logClean(reply))
	audioOut, audioFormat, ttsErr := SynthesizeSpeech(ctx, s.log, s.cfg.TTSVoice, reply)
	w.Header().Set("X-Transcript", url.PathEscape(truncateRunes(text, 2000)))
	w.Header().Set("X-Reply", url.PathEscape(truncateRunes(reply, 2000)))
	if ttsErr != nil {
		s.log.Error("voice tts failed", "err", ttsErr)
		writeJSON(w, 200, map[string]any{
			"transcript": text,
			"reply":      reply,
			"tts_error":  "tts failed",
		})
		return
	}
	s.log.Info("voice tts ok", "audio_bytes", len(audioOut))
	w.Header().Set("Content-Type", audioFormat)
	_, _ = w.Write(audioOut)
}

func (s *Server) handleSpeech(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	text := strings.TrimSpace(truncateRunes(req.Text, 1000))
	if text == "" {
		writeErr(w, 400, "text required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	audio, format, err := SynthesizeSpeech(ctx, s.log, s.cfg.TTSVoice, text)
	if err != nil {
		s.log.Error("speech failed", "err", err)
		writeErr(w, 500, "tts failed")
		return
	}
	w.Header().Set("Content-Type", format)
	_, _ = w.Write(audio)
}

func (s *Server) handleTestTelegram(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	if s.cfg.TelegramBotToken == "" || s.cfg.TelegramChatID == "" {
		writeErr(w, 400, "TELEGRAM_BOT_TOKEN ve TELEGRAM_CHAT_ID .env dosyasinda tanimli degil")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := SendTelegramMessage(ctx, s.cfg.TelegramBotToken, s.cfg.TelegramChatID, "Athena test mesaji: baglanti basarili."); err != nil {
		s.log.Error("telegram test failed", "err", err)
		writeErr(w, 500, "telegram send failed")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleTestSlack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	if s.cfg.SlackBotToken == "" || s.cfg.SlackChannelID == "" {
		writeErr(w, 400, "SLACK_BOT_TOKEN ve SLACK_CHANNEL_ID .env dosyasinda tanimli degil")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := SendSlackMessage(ctx, s.cfg.SlackBotToken, s.cfg.SlackChannelID, "Athena test mesaji: baglanti basarili."); err != nil {
		s.log.Error("slack test failed", "err", err)
		writeErr(w, 500, "slack send failed")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleTestDiscord(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	if s.cfg.DiscordWebhook == "" {
		writeErr(w, 400, "DISCORD_WEBHOOK_URL .env dosyasinda tanimli degil")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := SendDiscordMessage(ctx, s.cfg.DiscordWebhook, "Athena test mesaji: baglanti basarili."); err != nil {
		s.log.Error("discord test failed", "err", err)
		writeErr(w, 500, "discord send failed")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.agent.approvals.List())
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			ID       string `json:"id"`
			Decision string `json:"decision"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		req.ID = strings.TrimSpace(req.ID)
		if !validID(req.ID) {
			writeErr(w, 400, "id required")
			return
		}
		switch strings.ToLower(strings.TrimSpace(req.Decision)) {
		case "deny", "reject":
			ap, ok := s.agent.approvals.Take(req.ID)
			if !ok {
				writeErr(w, 404, "not found")
				return
			}
			s.agent.approvals.Complete(ap, "", true)
			writeJSON(w, 200, map[string]any{"ok": true, "denied": true})
			return
		case "approve", "accept":
		default:
			writeErr(w, 400, "decision must be approve or deny")
			return
		}
		ap, ok := s.agent.approvals.Take(req.ID)
		if !ok {
			writeErr(w, 404, "not found")
			return
		}
		s.log.Info("approval granted", "id", ap.ID, "tool", ap.Tool, "session", ap.Session)
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		result, err := s.agent.ExecuteApproval(ctx, ap)
		if err != nil {
			s.log.Error("approval exec failed", "id", ap.ID, "err", err)
			msg := truncateRunes(logClean(err.Error()), 500)
			if msg == "" {
				msg = "execution failed"
			}
			s.agent.approvals.Complete(ap, "hata: "+msg, false)
			writeErr(w, 500, msg)
			return
		}
		aMsg := truncateRunes(strings.TrimSpace(result), 4000)
		if aMsg == "" {
			aMsg = "ok"
		}
		s.agent.approvals.Complete(ap, aMsg, false)
		s.agent.mu.Lock()
		s.agent.sessions[ap.Session] = append(s.agent.sessions[ap.Session], ChatMessage{Role: "assistant", Content: "Onaylanan islem tamamlandi (" + ap.Tool + "): " + aMsg})
		if len(s.agent.sessions[ap.Session]) > 24 {
			s.agent.sessions[ap.Session] = s.agent.sessions[ap.Session][len(s.agent.sessions[ap.Session])-24:]
		}
		s.agent.sess.Save(ap.Session, s.agent.sessions[ap.Session])
		s.agent.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true, "result": result})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleApprovalsRecent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	var since int64
	if q := strings.TrimSpace(r.URL.Query().Get("since")); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			since = int64(n)
		}
	}
	writeJSON(w, 200, s.agent.approvals.Recent(since))
}

func (s *Server) handleWebOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		URL     string `json:"url"`
		WaitFor string `json:"wait_for"`
	}
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	target, ok := validateURL(canonicalURL(req.URL))
	if !ok {
		writeErr(w, 400, "invalid url")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	opened, err := s.agent.browser.OpenURL(ctx, target, "")
	if err != nil {
		s.log.Error("web open failed", "err", err)
		writeErr(w, 500, "open failed")
		return
	}
	writeJSON(w, 200, map[string]string{"url": opened})
}

func (s *Server) handleWebPing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		Host string `json:"host"`
	}
	if !decodeJSON(w, r, 4<<10, &req) {
		return
	}
	host, ok := cleanHost(req.Host)
	if !ok {
		writeErr(w, 400, "invalid host")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	ms, err := PingHost(ctx, host)
	if err != nil {
		s.log.Error("web ping failed", "host", host, "err", err)
		writeErr(w, 500, "ping failed")
		return
	}
	writeJSON(w, 200, map[string]any{"host": host, "ms": ms})
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	report := accessReport{
		Bind:      s.cfg.Bind,
		Port:      s.cfg.Port,
		Tailscale: inCGNAT(net.ParseIP(s.cfg.Bind)),
		URLs:      s.AccessURLs(),
	}
	if len(report.URLs) == 0 {
		report.URLs = announceURLs(s.cfg.Bind, s.cfg.Port)
	}
	resp := struct {
		SystemSnapshot
		Access accessReport `json:"access"`
	}{s.monitor.Latest(), report}
	writeJSON(w, 200, resp)
}

func (s *Server) handlePlatform(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	writeJSON(w, 200, PlatformInfo())
}

func (s *Server) handleScheduler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.sched.List())
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var t ScheduledTask
		if !decodeJSON(w, r, 16<<10, &t) {
			return
		}
		t.Cron = strings.TrimSpace(truncateRunes(t.Cron, 64))
		t.Prompt = strings.TrimSpace(truncateRunes(t.Prompt, 2000))
		t.Name = truncateRunes(strings.TrimSpace(t.Name), 100)
		if t.Cron == "" || t.Prompt == "" {
			writeErr(w, 400, "cron and prompt required")
			return
		}
		id, err := s.sched.Add(t)
		if err != nil {
			s.log.Error("scheduler add failed", "err", err)
			writeErr(w, 400, "invalid schedule")
			return
		}
		writeJSON(w, 200, map[string]string{"id": id})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleSchedulerItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/scheduler/")
	id = strings.TrimSuffix(id, "/")
	if !validID(id) {
		writeErr(w, 400, "id required")
		return
	}
	if s.sched.Cancel(id) {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeErr(w, 404, "not found")
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, false) {
		return
	}
	if !s.originAllowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	conn, err := s.up.Upgrade(w, r, nil)
	if err != nil {
		s.log.Error("ws upgrade", "err", err)
		return
	}
	defer conn.Close()
	ch := s.monitor.Subscribe()
	defer s.monitor.Unsubscribe(ch)
	conn.SetReadLimit(512)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	pingTick := time.NewTicker(20 * time.Second)
	defer pingTick.Stop()
	go func() {
		for range pingTick.C {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}()
	for snap := range ch {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(snap); err != nil {
			break
		}
	}
}

func logMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		log.Info("http",
			"method", r.Method,
			"path", logClean(r.URL.Path),
			"status", sw.code,
			"dur", time.Since(start).String(),
		)
	})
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

func (s *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := s.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}
