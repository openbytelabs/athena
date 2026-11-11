package main

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var allClientScopes = []string{"auth", "users", "search", "chat", "calls", "connections", "servers"}

type Auth struct {
	cfg         *Config
	store       *Store
	log         *slog.Logger
	limiter     *rateLimiter
	replay      *replayGuard
	masterPlain string
	masterHash  string
	masterFile  string
	dummyHash   string
	mu          sync.RWMutex
}

func NewAuth(cfg *Config, store *Store, masterPlain, masterHash, masterFile string, log *slog.Logger) *Auth {
	dummy, _ := hashPassword(newID("", 16))
	return &Auth{
		cfg:         cfg,
		store:       store,
		log:         log,
		limiter:     newRateLimiter(),
		replay:      newReplayGuard(),
		masterPlain: masterPlain,
		masterHash:  masterHash,
		masterFile:  masterFile,
		dummyHash:   dummy,
	}
}

func (a *Auth) IsMaster(r *http.Request) bool {
	token := strings.TrimSpace(r.Header.Get("X-Main-Master"))
	if token == "" {
		token = bearer(r)
	}
	if token == "" {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.masterPlain != "" {
		return subtle.ConstantTimeCompare([]byte(token), []byte(a.masterPlain)) == 1
	}
	if a.masterHash != "" {
		return subtle.ConstantTimeCompare([]byte(hashToken(token)), []byte(a.masterHash)) == 1
	}
	return false
}

func (a *Auth) RequireMaster(w http.ResponseWriter, r *http.Request) bool {
	if a.IsMaster(r) {
		return true
	}
	writeErr(w, http.StatusUnauthorized, "master authentication required")
	return false
}

func (a *Auth) ClientFromRequest(r *http.Request) (*Client, bool) {
	id := strings.TrimSpace(r.Header.Get("X-Client-ID"))
	secret := strings.TrimSpace(r.Header.Get("X-Client-Secret"))
	if id == "" || secret == "" {
		return nil, false
	}
	c := a.store.GetClient(id)
	if c == nil || c.Status != "active" {
		return nil, false
	}
	if c.ExpiresAt > 0 && c.ExpiresAt < nowUnix() {
		return nil, false
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(secret)), []byte(c.SecretHash)) != 1 {
		return nil, false
	}
	a.store.TouchClient(c.ID)
	return c, true
}

func (a *Auth) RequireClient(w http.ResponseWriter, r *http.Request, scopes ...string) (*Client, bool) {
	if a.IsMaster(r) {
		return &Client{ID: "master", Name: "master", Scopes: allClientScopes, Status: "active"}, true
	}
	c, ok := a.ClientFromRequest(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "client authentication required")
		return nil, false
	}
	if len(scopes) > 0 {
		allowed := false
		for _, s := range scopes {
			if hasScope(c.Scopes, s) {
				allowed = true
				break
			}
		}
		if !allowed {
			writeErr(w, http.StatusForbidden, "insufficient scope")
			return nil, false
		}
	}
	return c, true
}

func (a *Auth) RequireUser(w http.ResponseWriter, r *http.Request) (*User, *Session, bool) {
	token := bearer(r)
	if token == "" {
		writeErr(w, http.StatusUnauthorized, "user authentication required")
		return nil, nil, false
	}
	sess, user, err := a.store.GetSessionByToken(token)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid or expired token")
		return nil, nil, false
	}
	a.store.TouchUser(user.ID)
	return user, sess, true
}

func (a *Auth) NodeFromRequest(r *http.Request) (*ServerNode, bool) {
	id := strings.TrimSpace(r.Header.Get("X-Server-ID"))
	cred := bearer(r)
	if cred == "" {
		cred = strings.TrimSpace(r.Header.Get("X-Node-Credential"))
	}
	if id == "" || cred == "" {
		return nil, false
	}
	n := a.store.GetServer(id)
	if n == nil || n.Revoked || n.Type != "node" {
		return nil, false
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(cred)), []byte(n.CredentialHash)) != 1 {
		return nil, false
	}
	return n, true
}

func (a *Auth) RequireNode(w http.ResponseWriter, r *http.Request) (*ServerNode, bool) {
	n, ok := a.NodeFromRequest(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "node authentication required")
		return nil, false
	}
	return n, true
}

func (a *Auth) IsEnrollment(r *http.Request) bool {
	key := strings.TrimSpace(r.Header.Get("X-Enrollment-Key"))
	if key == "" {
		key = bearer(r)
	}
	if key == "" || a.cfg.EnrollmentKey == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(key), []byte(a.cfg.EnrollmentKey)) == 1
}

func (a *Auth) UserFromToken(raw string) (*User, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}
	_, user, err := a.store.GetSessionByToken(raw)
	if err != nil || user == nil {
		return nil, false
	}
	return user, true
}

type rateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]int64
	window int64
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]int64{}, window: 60}
}

func (l *rateLimiter) allow(key string, limit int) (bool, int) {
	if limit < 1 {
		limit = 1
	}
	now := time.Now().Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.hits) > 8192 {
		for k := range l.hits {
			delete(l.hits, k)
			if len(l.hits) <= 4096 {
				break
			}
		}
	}
	raw := l.hits[key]
	kept := raw[:0]
	for _, t := range raw {
		if now-t < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		l.hits[key] = kept
		wait := l.window - (now - kept[0]) + 1
		if wait < 1 {
			wait = 1
		}
		return false, int(wait)
	}
	l.hits[key] = append(kept, now)
	return true, 0
}

type replayGuard struct {
	mu   sync.Mutex
	seen map[string]int64
	ttl  int64
}

func newReplayGuard() *replayGuard {
	return &replayGuard{seen: map[string]int64{}, ttl: 300}
}

func (g *replayGuard) check(key string) bool {
	now := nowUnix()
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.seen) > 8192 {
		for k, exp := range g.seen {
			if exp <= now {
				delete(g.seen, k)
			}
			if len(g.seen) <= 4096 {
				break
			}
		}
	}
	if exp, ok := g.seen[key]; ok && exp > now {
		return false
	}
	g.seen[key] = now + g.ttl
	return true
}

type userView struct {
	ID            string            `json:"id"`
	Email         string            `json:"email"`
	Name          string            `json:"name,omitempty"`
	Status        string            `json:"status"`
	ConnectedNode string            `json:"connected_node,omitempty"`
	ConnectedAt   int64             `json:"connected_at,omitempty"`
	AIProviderID  string            `json:"ai_provider_id,omitempty"`
	CreatedAt     int64             `json:"created_at"`
	UpdatedAt     int64             `json:"updated_at"`
	LastSeen      int64             `json:"last_seen"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type clientView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	Status    string   `json:"status"`
	CreatedAt int64    `json:"created_at"`
	ExpiresAt int64    `json:"expires_at,omitempty"`
	LastUsed  int64    `json:"last_used,omitempty"`
}

func toUserView(u *User) userView {
	if u == nil {
		return userView{}
	}
	return userView{
		ID: u.ID, Email: u.Email, Name: u.Name, Status: u.Status,
		ConnectedNode: u.ConnectedNode, ConnectedAt: u.ConnectedAt,
		AIProviderID: u.AIProviderID,
		CreatedAt:    u.CreatedAt, UpdatedAt: u.UpdatedAt, LastSeen: u.LastSeen,
		Metadata: u.Metadata,
	}
}

func toClientView(c *Client) clientView {
	if c == nil {
		return clientView{}
	}
	return clientView{
		ID: c.ID, Name: c.Name, Scopes: copyStrings(c.Scopes), Status: c.Status,
		CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt, LastUsed: c.LastUsed,
	}
}

func pathID(r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 96 {
		return "", false
	}
	return id, true
}

func (a *App) authLimit(w http.ResponseWriter, r *http.Request, key string, limit int) bool {
	ok, wait := a.auth.limiter.allow(key+"|"+clientIP(r, a.cfg.TrustProxy), limit)
	if !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "rate limit exceeded")
		return false
	}
	return true
}

func intString(n int) string {
	if n <= 0 {
		return "1"
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (a *App) handleRegister(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "auth", "users")
	if !ok {
		return
	}
	if !a.authLimit(w, r, "register", a.cfg.AuthRateLimit) {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if !decodeJSON(w, r, 16<<10, &req, true) {
		return
	}
	email := cleanEmail(req.Email)
	if !validEmail(email) {
		writeErr(w, http.StatusBadRequest, "valid email required")
		return
	}
	if !validPassword(req.Password) {
		writeErr(w, http.StatusBadRequest, "password must be at least 10 characters")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not secure password")
		return
	}
	user, err := a.store.CreateUser(email, hash, cleanText(req.Name, 80))
	if err != nil {
		if errors.Is(err, ErrExists) {
			writeErr(w, http.StatusConflict, "email already registered")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not create user")
		return
	}
	token, sess, err := a.store.CreateSession(user.ID, client.ID, a.cfg.UserTokenTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create session")
		return
	}
	a.log.Info("user registered", "user_id", user.ID, "client_id", client.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":         toUserView(user),
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   sess.ExpiresAt,
	})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "auth", "users")
	if !ok {
		return
	}
	if !a.authLimit(w, r, "login", a.cfg.AuthRateLimit) {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, 16<<10, &req, true) {
		return
	}
	email := cleanEmail(req.Email)
	user := a.store.GetUserByEmail(email)
	if user == nil {
		verifyPassword(req.Password, a.auth.dummyHash)
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !verifyPassword(req.Password, user.PasswordHash) {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if user.Status != "active" {
		writeErr(w, http.StatusForbidden, "user disabled")
		return
	}
	token, sess, err := a.store.CreateSession(user.ID, client.ID, a.cfg.UserTokenTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create session")
		return
	}
	a.store.TouchUser(user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":         toUserView(user),
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   sess.ExpiresAt,
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	_, sess, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	a.store.RevokeSessionByHash(sess.TokenHash)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleClientInfo(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"client": toClientView(client)})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	var node any
	if user.ConnectedNode != "" {
		node = a.router.nodeView(a.store.GetServer(user.ConnectedNode))
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(user), "node": node})
}

func (a *App) handleRefresh(w http.ResponseWriter, r *http.Request) {
	user, sess, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	a.store.RevokeSessionByHash(sess.TokenHash)
	token, next, err := a.store.CreateSession(user.ID, sess.ClientID, a.cfg.UserTokenTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not refresh session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   next.ExpiresAt,
	})
}

func (a *App) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	var req struct {
		Name             string   `json:"name"`
		Scopes           []string `json:"scopes"`
		ExpiresInSeconds int64    `json:"expires_in_seconds"`
	}
	if !decodeJSON(w, r, 8<<10, &req, true) {
		return
	}
	scopes, err := normalizeScopes(req.Scopes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(scopes) == 0 {
		scopes = copyStrings(allClientScopes)
	}
	expiresAt := int64(0)
	if req.ExpiresInSeconds > 0 {
		if req.ExpiresInSeconds > 31536000 {
			req.ExpiresInSeconds = 31536000
		}
		expiresAt = time.Now().Add(time.Duration(req.ExpiresInSeconds) * time.Second).Unix()
	}
	id := newID("cli_", 12)
	secret := newID("csk_", 32)
	c := &Client{
		ID: id, Name: cleanText(req.Name, 80), SecretHash: hashToken(secret),
		Scopes: scopes, Status: "active", CreatedAt: nowUnix(), ExpiresAt: expiresAt,
	}
	if err := a.store.CreateClient(c); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create client")
		return
	}
	a.log.Info("client created", "client_id", id, "scopes", strings.Join(scopes, ","))
	writeJSON(w, http.StatusCreated, map[string]any{
		"client":        toClientView(c),
		"client_secret": secret,
	})
}

func (a *App) handleListClients(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	list := a.store.ListClients()
	out := make([]clientView, 0, len(list))
	for _, c := range list {
		out = append(out, toClientView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": out, "count": len(out)})
}

func (a *App) handleRevokeClient(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "client id required")
		return
	}
	if !a.store.RevokeClient(id) {
		writeErr(w, http.StatusNotFound, "client not found")
		return
	}
	a.log.Info("client revoked", "client_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRotateClient(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "client id required")
		return
	}
	secret := newID("csk_", 32)
	if !a.store.RotateClientSecret(id, hashToken(secret)) {
		writeErr(w, http.StatusNotFound, "client not found")
		return
	}
	a.log.Info("client rotated", "client_id", id)
	writeJSON(w, http.StatusOK, map[string]any{"client_id": id, "client_secret": secret})
}

func (a *App) handleRotateMaster(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	a.auth.mu.Lock()
	file := a.auth.masterFile
	a.auth.mu.Unlock()
	if file == "" {
		writeErr(w, http.StatusConflict, "master key is managed by environment")
		return
	}
	key := newID("mst_", 32)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not write master key")
		return
	}
	if err := os.WriteFile(file, []byte(key+"\n"), 0600); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not write master key")
		return
	}
	a.auth.mu.Lock()
	a.auth.masterPlain = key
	a.auth.masterHash = ""
	a.auth.mu.Unlock()
	a.log.Info("master key rotated", "path", file)
	writeJSON(w, http.StatusOK, map[string]any{"master_key": key, "path": file})
}

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	list := a.store.ListUsers()
	out := make([]userView, 0, len(list))
	for _, u := range list {
		out = append(out, toUserView(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out, "count": len(out)})
}

func (a *App) handleIssueUserToken(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	user := a.store.GetUser(r.PathValue("id"))
	if user == nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	var req struct {
		ClientID string `json:"client_id"`
		TTLHours int    `json:"ttl_hours"`
	}
	if !decodeJSON(w, r, 8<<10, &req, true) {
		return
	}
	clientID := cleanText(req.ClientID, 64)
	if clientID == "" {
		for _, c := range a.store.ListClients() {
			if c.Status == "active" {
				clientID = c.ID
				break
			}
		}
	}
	if clientID == "" {
		writeErr(w, http.StatusBadRequest, "no active client")
		return
	}
	ttl := a.cfg.UserTokenTTL
	if req.TTLHours > 0 && req.TTLHours <= 24*365 {
		ttl = time.Duration(req.TTLHours) * time.Hour
	}
	token, sess, err := a.store.CreateSession(user.ID, clientID, ttl)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create session")
		return
	}
	a.log.Info("user token issued", "user_id", user.ID, "client_id", clientID)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   sess.ExpiresAt,
		"client_id":    clientID,
		"user_id":      user.ID,
	})
}

func (a *App) handleLookupUser(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("lookup|"+user.ID, 60); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "lookup rate limit exceeded")
		return
	}
	email := cleanEmail(r.URL.Query().Get("email"))
	if !validEmail(email) {
		writeErr(w, http.StatusBadRequest, "valid email required")
		return
	}
	target := a.store.GetUserByEmail(email)
	if target == nil || target.Status != "active" {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":    target.ID,
			"name":  target.Name,
			"email": target.Email,
		},
	})
}

func (a *App) handleGetUser(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(user), "node": node})
}

func (a *App) handlePatchUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "user id required")
		return
	}
	master := a.auth.IsMaster(r)
	if !master {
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
		Name     string            `json:"name"`
		Status   string            `json:"status"`
		Metadata map[string]string `json:"metadata"`
	}
	if !decodeJSON(w, r, 8<<10, &req, true) {
		return
	}
	if req.Status != "" && !master {
		writeErr(w, http.StatusForbidden, "status requires master")
		return
	}
	if req.Status != "" && req.Status != "active" && req.Status != "disabled" {
		writeErr(w, http.StatusBadRequest, "invalid status")
		return
	}
	user, err := a.store.PatchUser(id, cleanText(req.Name, 80), req.Status, req.Metadata)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if req.Status == "disabled" {
		a.store.RevokeUserSessions(id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserView(user)})
}

func (a *App) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "user id required")
		return
	}
	if !a.store.DeleteUser(id) {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	a.log.Info("user deleted", "user_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleRevokeUser(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "user id required")
		return
	}
	if !a.store.RevokeUser(id) {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	a.log.Info("user revoked", "user_id", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if !a.auth.RequireMaster(w, r) {
		return
	}
	users := a.store.ListUsers()
	clients := a.store.ListClients()
	servers := a.store.ListServers()
	online := 0
	for _, n := range servers {
		if n.Status == "online" {
			online++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"server_id":  a.store.SelfServerID(),
		"version":    a.cfg.Version,
		"users":      len(users),
		"clients":    len(clients),
		"servers":    len(servers),
		"servers_on": online,
		"routing":    a.store.GetRouting(),
		"self":       a.router.nodeView(a.store.GetServer(a.store.SelfServerID())),
		"recent":     a.router.recentDecisions(50),
		"time":       nowUnix(),
	})
}
