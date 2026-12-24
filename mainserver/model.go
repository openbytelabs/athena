package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrExists   = errors.New("already exists")
	ErrNotFound = errors.New("not found")
)

type User struct {
	ID            string            `json:"id"`
	Email         string            `json:"email"`
	PasswordHash  string            `json:"password_hash"`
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

type Client struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	SecretHash string   `json:"secret_hash"`
	Scopes     []string `json:"scopes"`
	Status     string   `json:"status"`
	CreatedAt  int64    `json:"created_at"`
	ExpiresAt  int64    `json:"expires_at,omitempty"`
	LastUsed   int64    `json:"last_used,omitempty"`
}

type NodeMetrics struct {
	LatencyMS         float64 `json:"latency_ms"`
	ConnectionQuality float64 `json:"connection_quality"`
	ActiveConnections int     `json:"active_connections"`
	UptimeSeconds     int64   `json:"uptime_seconds"`
	CPU               float64 `json:"cpu,omitempty"`
	Memory            float64 `json:"memory,omitempty"`
	Version           string  `json:"version,omitempty"`
}

type ServerNode struct {
	ID             string      `json:"id"`
	Type           string      `json:"type"`
	Hostname       string      `json:"hostname"`
	Address        string      `json:"address"`
	Port           int         `json:"port"`
	Scheme         string      `json:"scheme"`
	Location       string      `json:"location"`
	Latitude       float64     `json:"latitude"`
	Longitude      float64     `json:"longitude"`
	Status         string      `json:"status"`
	Load           float64     `json:"load"`
	Capacity       int         `json:"capacity"`
	Services       []string    `json:"services"`
	LastHeartbeat  int64       `json:"last_heartbeat"`
	CreatedAt      int64       `json:"created_at"`
	UpdatedAt      int64       `json:"updated_at"`
	CredentialHash string      `json:"credential_hash,omitempty"`
	Revoked        bool        `json:"revoked"`
	OwnerUserID    string      `json:"owner_user_id,omitempty"`
	Metrics        NodeMetrics `json:"metrics"`
	ForwardSecret  string      `json:"forward_secret,omitempty"`
}

type Heartbeat struct {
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

type Session struct {
	TokenHash        string `json:"token_hash"`
	UserID           string `json:"user_id"`
	ClientID         string `json:"client_id"`
	CreatedAt        int64  `json:"created_at"`
	ExpiresAt        int64  `json:"expires_at"`
	Revoked          bool   `json:"revoked"`
	RefreshHash      string `json:"refresh_hash,omitempty"`
	RefreshExpiresAt int64  `json:"refresh_expires_at,omitempty"`
	RefreshToken     string `json:"-"`
}

type Signal struct {
	ID         string          `json:"id"`
	Seq        int64           `json:"seq"`
	FromUserID string          `json:"from_user_id"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  int64           `json:"created_at"`
}

type CallEncryption struct {
	Mode           string `json:"mode"`
	Algorithm      string `json:"algorithm"`
	KeyFingerprint string `json:"key_fingerprint"`
	KeyAgreement   string `json:"key_agreement,omitempty"`
}

type Call struct {
	ID         string            `json:"id"`
	FromUserID string            `json:"from_user_id"`
	ToUserID   string            `json:"to_user_id"`
	State      string            `json:"state"`
	NodeID     string            `json:"node_id"`
	Transport  string            `json:"transport"`
	Encryption CallEncryption    `json:"encryption"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	CreatedAt  int64             `json:"created_at"`
	UpdatedAt  int64             `json:"updated_at"`
	ExpiresAt  int64             `json:"expires_at"`
	Rev        int64             `json:"rev"`
	AcceptedAt int64             `json:"accepted_at,omitempty"`
	EndedAt    int64             `json:"ended_at,omitempty"`
	EndReason  string            `json:"end_reason,omitempty"`
	Signals    []Signal          `json:"-"`
}

type RelayMessage struct {
	ID         string          `json:"id"`
	Seq        int64           `json:"seq"`
	FromUserID string          `json:"from_user_id"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  int64           `json:"created_at"`
}

type Connection struct {
	ID             string            `json:"id"`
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
	Messages       []RelayMessage    `json:"-"`
}

type RoutingWeights struct {
	Latency      float64 `json:"latency"`
	Load         float64 `json:"load"`
	Distance     float64 `json:"distance"`
	Capacity     float64 `json:"capacity"`
	Availability float64 `json:"availability"`
	Quality      float64 `json:"quality"`
}

type RoutingConfig struct {
	Strategy      string         `json:"strategy"`
	Weights       RoutingWeights `json:"weights"`
	MaxDistanceKM float64        `json:"max_distance_km"`
	UnhealthyLoad float64        `json:"unhealthy_load"`
	UpdatedAt     int64          `json:"updated_at"`
}

type StateMeta struct {
	SelfServerID string `json:"self_server_id"`
	CreatedAt    int64  `json:"created_at"`
}

type State struct {
	Users       map[string]*User       `json:"users"`
	Clients     map[string]*Client     `json:"clients"`
	Servers     map[string]*ServerNode `json:"servers"`
	Sessions    map[string]*Session    `json:"sessions"`
	Calls       map[string]*Call       `json:"calls"`
	Connections map[string]*Connection `json:"connections"`
	AIProviders map[string]*AIProvider `json:"ai_providers,omitempty"`
	Tasks       map[string]*Task       `json:"tasks,omitempty"`
	Routing     RoutingConfig          `json:"routing"`
	Meta        StateMeta              `json:"meta"`
}

type Store struct {
	mu      sync.RWMutex
	cfg     *Config
	path    string
	state   *State
	dirty   bool
	callSeq int64
}

func NewStore(cfg *Config) (*Store, error) {
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return nil, err
	}
	s := &Store{cfg: cfg, path: filepath.Join(cfg.DataDir, "state.json")}
	s.state = &State{
		Users:       map[string]*User{},
		Clients:     map[string]*Client{},
		Servers:     map[string]*ServerNode{},
		Sessions:    map[string]*Session{},
		Calls:       map[string]*Call{},
		Connections: map[string]*Connection{},
		AIProviders: map[string]*AIProvider{},
		Tasks:       map[string]*Task{},
	}
	if b, err := os.ReadFile(s.path); err == nil && len(b) > 0 {
		if err := json.Unmarshal(b, s.state); err != nil {
			return nil, err
		}
	}
	s.ensureMaps()
	for _, c := range s.state.Calls {
		if c.Rev > s.callSeq {
			s.callSeq = c.Rev
		}
	}
	if s.state.Meta.SelfServerID == "" {
		s.state.Meta.SelfServerID = newID("main_", 12)
		s.state.Meta.CreatedAt = nowUnix()
		s.dirty = true
	}
	if s.state.Routing.Strategy == "" {
		s.state.Routing = defaultRouting(cfg)
	}
	s.EnsureSelf()
	return s, nil
}

func (s *Store) ensureMaps() {
	if s.state.Users == nil {
		s.state.Users = map[string]*User{}
	}
	if s.state.Clients == nil {
		s.state.Clients = map[string]*Client{}
	}
	if s.state.Servers == nil {
		s.state.Servers = map[string]*ServerNode{}
	}
	if s.state.Sessions == nil {
		s.state.Sessions = map[string]*Session{}
	}
	if s.state.Calls == nil {
		s.state.Calls = map[string]*Call{}
	}
	if s.state.Connections == nil {
		s.state.Connections = map[string]*Connection{}
	}
	if s.state.AIProviders == nil {
		s.state.AIProviders = map[string]*AIProvider{}
	}
	if s.state.Tasks == nil {
		s.state.Tasks = map[string]*Task{}
	}
}

func defaultRouting(cfg *Config) RoutingConfig {
	return RoutingConfig{
		Strategy: "score",
		Weights: RoutingWeights{
			Latency:      cfg.WeightLatency,
			Load:         cfg.WeightLoad,
			Distance:     cfg.WeightDistance,
			Capacity:     cfg.WeightCapacity,
			Availability: cfg.WeightAvailability,
			Quality:      cfg.WeightQuality,
		},
		MaxDistanceKM: cfg.MaxDistanceKM,
		UnhealthyLoad: cfg.UnhealthyLoad,
		UpdatedAt:     nowUnix(),
	}
}

func (s *Store) SelfServerID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Meta.SelfServerID
}

func (s *Store) EnsureSelf() {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := strings.TrimSpace(s.cfg.ServerID)
	if id == "" {
		id = s.state.Meta.SelfServerID
	}
	if id == "" {
		id = newID("main_", 12)
		s.state.Meta.SelfServerID = id
	}
	n := s.state.Servers[id]
	if n == nil {
		n = &ServerNode{ID: id, Type: "main", CreatedAt: nowUnix()}
	}
	n.Type = "main"
	n.Status = "online"
	n.Hostname = hostnameOr(s.cfg.PublicAddress)
	n.Address = s.cfg.PublicAddress
	n.Port = atoiDefault(s.cfg.Port, 7090)
	n.Scheme = "http"
	if s.cfg.TLSCert != "" && s.cfg.TLSKey != "" {
		n.Scheme = "https"
	}
	n.Location = s.cfg.Location
	n.Latitude = s.cfg.Latitude
	n.Longitude = s.cfg.Longitude
	n.Capacity = s.cfg.Capacity
	n.Services = copyStrings(s.cfg.Services)
	n.Revoked = false
	n.LastHeartbeat = nowUnix()
	n.UpdatedAt = nowUnix()
	n.Load = clamp(n.Load, 0, 1)
	n.Metrics.ConnectionQuality = 1
	n.Metrics.Version = s.cfg.Version
	s.state.Servers[id] = n
	s.dirty = true
}

func (s *Store) UpdateSelf(load float64, active int, uptime int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state.Servers[s.state.Meta.SelfServerID]
	if n == nil {
		return
	}
	n.Status = "online"
	n.Load = clamp(load, 0, 1)
	n.LastHeartbeat = nowUnix()
	n.UpdatedAt = nowUnix()
	n.Metrics.ActiveConnections = active
	n.Metrics.UptimeSeconds = uptime
	n.Metrics.ConnectionQuality = 1
	n.Metrics.LatencyMS = 0
}

func (s *Store) FlushLoop(ctxDone <-chan struct{}) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctxDone:
			_ = s.Flush()
			return
		case <-t.C:
			_ = s.Flush()
		}
	}
}

func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil
	}
	b, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.dirty = false
	return nil
}

func (s *Store) CreateUser(email, passwordHash, name string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.state.Users {
		if strings.EqualFold(u.Email, email) {
			return nil, ErrExists
		}
	}
	u := &User{
		ID:           newID("usr_", 24),
		Email:        email,
		PasswordHash: passwordHash,
		Name:         name,
		Status:       "active",
		CreatedAt:    nowUnix(),
		UpdatedAt:    nowUnix(),
		LastSeen:     nowUnix(),
		Metadata:     map[string]string{},
	}
	s.state.Users[u.ID] = u
	s.dirty = true
	return cloneUser(u), nil
}

func (s *Store) GetUser(id string) *User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneUser(s.state.Users[id])
}

func (s *Store) GetUserByEmail(email string) *User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.state.Users {
		if strings.EqualFold(u.Email, email) {
			return cloneUser(u)
		}
	}
	return nil
}

func (s *Store) ListUsers() []*User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*User, 0, len(s.state.Users))
	for _, u := range s.state.Users {
		out = append(out, cloneUser(u))
	}
	return out
}

func (s *Store) PatchUser(id, name, status string, metadata map[string]string) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.state.Users[id]
	if u == nil {
		return nil, ErrNotFound
	}
	if name != "" {
		u.Name = name
	}
	if status != "" {
		u.Status = status
	}
	if metadata != nil {
		u.Metadata = metadata
	}
	u.UpdatedAt = nowUnix()
	s.dirty = true
	return cloneUser(u), nil
}

func (s *Store) SetUserPresence(id, nodeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.state.Users[id]
	if u == nil {
		return ErrNotFound
	}
	u.ConnectedNode = nodeID
	u.ConnectedAt = nowUnix()
	u.LastSeen = nowUnix()
	u.UpdatedAt = nowUnix()
	s.dirty = true
	return nil
}

func (s *Store) TouchUser(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.state.Users[id]; u != nil {
		u.LastSeen = nowUnix()
	}
}

func (s *Store) DeleteUser(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Users[id]; !ok {
		return false
	}
	delete(s.state.Users, id)
	for h, sess := range s.state.Sessions {
		if sess.UserID == id {
			delete(s.state.Sessions, h)
		}
	}
	for cid, c := range s.state.Connections {
		if c.UserID == id {
			delete(s.state.Connections, cid)
		}
	}
	s.dirty = true
	return true
}

func (s *Store) RevokeUser(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.state.Users[id]
	if u == nil {
		return false
	}
	u.Status = "disabled"
	u.UpdatedAt = nowUnix()
	for h, sess := range s.state.Sessions {
		if sess.UserID == id {
			sess.Revoked = true
			delete(s.state.Sessions, h)
		}
	}
	s.dirty = true
	return true
}

func (s *Store) CreateClient(c *Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Clients[c.ID]; ok {
		return ErrExists
	}
	s.state.Clients[c.ID] = c
	s.dirty = true
	return nil
}

func (s *Store) GetClient(id string) *Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneClient(s.state.Clients[id])
}

func (s *Store) ListClients() []*Client {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Client, 0, len(s.state.Clients))
	for _, c := range s.state.Clients {
		out = append(out, cloneClient(c))
	}
	return out
}

func (s *Store) TouchClient(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.state.Clients[id]; c != nil {
		c.LastUsed = nowUnix()
	}
}

func (s *Store) RevokeClient(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.state.Clients[id]
	if c == nil {
		return false
	}
	c.Status = "revoked"
	s.dirty = true
	return true
}

func (s *Store) RotateClientSecret(id, secretHash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.state.Clients[id]
	if c == nil {
		return false
	}
	c.SecretHash = secretHash
	c.Status = "active"
	s.dirty = true
	return true
}

func (s *Store) CreateSession(userID, clientID string, ttl, refreshTTL time.Duration) (string, *Session, error) {
	token := newID("uat_", 32)
	refresh := newID("urt_", 32)
	sess := &Session{
		TokenHash: hashToken(token),
		UserID:    userID,
		ClientID:  clientID,
		CreatedAt: nowUnix(),
		ExpiresAt: time.Now().Add(ttl).Unix(),
	}
	if refreshTTL > 0 {
		sess.RefreshHash = hashToken(refresh)
		sess.RefreshExpiresAt = time.Now().Add(refreshTTL).Unix()
	}
	s.mu.Lock()
	s.state.Sessions[sess.TokenHash] = sess
	s.dirty = true
	s.mu.Unlock()
	cp := *sess
	cp.RefreshToken = refresh
	return token, &cp, nil
}

func (s *Store) GetSessionByRefreshToken(token string) (*Session, *User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil, ErrNotFound
	}
	h := hashToken(token)
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := nowUnix()
	for _, sess := range s.state.Sessions {
		if sess.RefreshHash == "" || sess.RefreshHash != h || sess.Revoked {
			continue
		}
		if sess.RefreshExpiresAt == 0 || sess.RefreshExpiresAt < now {
			continue
		}
		u := s.state.Users[sess.UserID]
		if u == nil || u.Status != "active" {
			return nil, nil, ErrNotFound
		}
		sc := *sess
		return &sc, cloneUser(u), nil
	}
	return nil, nil, ErrNotFound
}

func (s *Store) GetSessionByToken(token string) (*Session, *User, error) {
	h := hashToken(token)
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess := s.state.Sessions[h]
	if sess == nil || sess.Revoked || sess.ExpiresAt < nowUnix() {
		return nil, nil, ErrNotFound
	}
	u := s.state.Users[sess.UserID]
	if u == nil || u.Status != "active" {
		return nil, nil, ErrNotFound
	}
	sc := *sess
	return &sc, cloneUser(u), nil
}

func (s *Store) RevokeSessionByHash(hash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Sessions[hash]; !ok {
		return false
	}
	delete(s.state.Sessions, hash)
	s.dirty = true
	return true
}

func (s *Store) RevokeUserSessions(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, sess := range s.state.Sessions {
		if sess.UserID == userID {
			delete(s.state.Sessions, h)
		}
	}
	s.dirty = true
}

func (s *Store) CreateServer(n *ServerNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Servers[n.ID]; ok {
		return ErrExists
	}
	s.state.Servers[n.ID] = n
	s.dirty = true
	return nil
}

func (s *Store) GetServer(id string) *ServerNode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneServer(s.state.Servers[id])
}

func (s *Store) ListServers() []*ServerNode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*ServerNode, 0, len(s.state.Servers))
	for _, n := range s.state.Servers {
		out = append(out, cloneServer(n))
	}
	return out
}

func (s *Store) DeleteServer(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.state.Meta.SelfServerID {
		return false
	}
	if _, ok := s.state.Servers[id]; !ok {
		return false
	}
	delete(s.state.Servers, id)
	s.dirty = true
	return true
}

func (s *Store) RevokeServer(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.state.Meta.SelfServerID {
		return false
	}
	n := s.state.Servers[id]
	if n == nil {
		return false
	}
	n.Revoked = true
	n.Status = "offline"
	n.ForwardSecret = ""
	n.UpdatedAt = nowUnix()
	s.dirty = true
	return true
}

func (s *Store) RotateServerCredential(id, credentialHash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state.Servers[id]
	if n == nil {
		return false
	}
	n.CredentialHash = credentialHash
	n.Revoked = false
	n.Status = "offline"
	n.UpdatedAt = nowUnix()
	s.dirty = true
	return true
}

func (s *Store) SetForwardSecret(id, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := s.state.Servers[id]; n != nil {
		n.ForwardSecret = secret
		s.dirty = true
	}
}

func (s *Store) SetServerOwner(id, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state.Servers[id]
	if n == nil || userID == "" || n.OwnerUserID == userID {
		return
	}
	n.OwnerUserID = userID
	n.UpdatedAt = nowUnix()
	s.dirty = true
}

func (s *Store) ServerOwner(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n := s.state.Servers[id]; n != nil {
		return n.OwnerUserID
	}
	return ""
}

func (s *Store) GetForwardSecret(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n := s.state.Servers[id]; n != nil {
		return n.ForwardSecret
	}
	return ""
}

func (s *Store) SetServerHeartbeat(hb Heartbeat) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state.Servers[hb.ServerID]
	if n == nil {
		return
	}
	if hb.Hostname != "" {
		n.Hostname = hb.Hostname
	}
	if hb.Address != "" {
		n.Address = hb.Address
	}
	if hb.Port > 0 {
		n.Port = hb.Port
	}
	if hb.Scheme != "" {
		n.Scheme = hb.Scheme
	}
	if hb.Location != "" {
		n.Location = hb.Location
	}
	if hb.Latitude != 0 || hb.Longitude != 0 {
		n.Latitude = hb.Latitude
		n.Longitude = hb.Longitude
	}
	if hb.Capacity > 0 {
		n.Capacity = hb.Capacity
	}
	if hb.Status != "" {
		n.Status = hb.Status
	}
	if len(hb.Services) > 0 {
		n.Services = normalizeServiceList(hb.Services)
	}
	n.Load = clamp(hb.Load, 0, 1)
	n.Metrics = hb.Metrics
	n.LastHeartbeat = nowUnix()
	n.UpdatedAt = nowUnix()
	s.dirty = true
}

func (s *Store) MarkNodeFailure(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state.Servers[id]
	if n == nil || n.Type == "main" {
		return
	}
	n.Status = "unhealthy"
	if n.Load < 0.9 {
		n.Load = 0.9
	}
	n.UpdatedAt = nowUnix()
	s.dirty = true
}

func (s *Store) MarkStale(now, unhealthyAfter, offlineAfter int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, n := range s.state.Servers {
		if n.Type == "main" {
			continue
		}
		if n.Revoked {
			if n.Status != "offline" {
				n.Status = "offline"
				changed = true
			}
			continue
		}
		age := now - n.LastHeartbeat
		if age > offlineAfter {
			if n.Status != "offline" {
				n.Status = "offline"
				changed = true
			}
			continue
		}
		if age > unhealthyAfter && n.Status == "online" {
			n.Status = "unhealthy"
			changed = true
		}
	}
	if changed {
		s.dirty = true
	}
}

func (s *Store) CreateCall(c *Call) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Calls[c.ID]; ok {
		return ErrExists
	}
	s.callSeq++
	c.Rev = s.callSeq
	s.state.Calls[c.ID] = c
	s.dirty = true
	return nil
}

func (s *Store) GetCall(id string) *Call {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneCall(s.state.Calls[id])
}

func (s *Store) ListCallsForUser(userID string) []*Call {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Call, 0)
	for _, c := range s.state.Calls {
		if c.FromUserID == userID || c.ToUserID == userID {
			out = append(out, cloneCall(c))
		}
	}
	return out
}

func (s *Store) UpdateCall(c *Call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.state.Calls[c.ID]; old != nil {
		c.Signals = old.Signals
		c.UpdatedAt = nowUnix()
		s.callSeq++
		c.Rev = s.callSeq
		s.state.Calls[c.ID] = c
		s.dirty = true
	}
}

func (s *Store) AddSignal(callID string, sig Signal) (Signal, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.state.Calls[callID]
	if c == nil {
		return sig, false
	}
	var last int64
	if n := len(c.Signals); n > 0 {
		last = c.Signals[n-1].Seq
	}
	sig.Seq = last + 1
	c.Signals = append(c.Signals, sig)
	if len(c.Signals) > 512 {
		c.Signals = c.Signals[len(c.Signals)-512:]
	}
	c.UpdatedAt = nowUnix()
	return sig, true
}

func (s *Store) SignalsSince(callID string, since int64) ([]Signal, string, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.state.Calls[callID]
	if c == nil {
		return nil, "", 0
	}
	out := make([]Signal, 0)
	var last int64
	for _, sig := range c.Signals {
		if sig.Seq > since {
			out = append(out, sig)
			if sig.Seq > last {
				last = sig.Seq
			}
		}
	}
	return out, c.State, last
}

func (s *Store) CallsSince(userID string, rev int64) ([]*Call, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Call, 0)
	for _, c := range s.state.Calls {
		if c.FromUserID != userID && c.ToUserID != userID {
			continue
		}
		if c.Rev > rev {
			out = append(out, cloneCall(c))
		}
	}
	return out, s.callSeq
}

func (s *Store) CreateConnection(c *Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Connections[c.ID]; ok {
		return ErrExists
	}
	s.state.Connections[c.ID] = c
	s.dirty = true
	return nil
}

func (s *Store) GetConnection(id string) *Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConnection(s.state.Connections[id])
}

func (s *Store) ListConnectionsForUser(userID string) []*Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Connection, 0)
	for _, c := range s.state.Connections {
		if c.UserID == userID {
			out = append(out, cloneConnection(c))
		}
	}
	return out
}

func (s *Store) UpdateConnection(c *Connection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.state.Connections[c.ID]; old != nil {
		c.Messages = old.Messages
		c.UpdatedAt = nowUnix()
		s.state.Connections[c.ID] = c
		s.dirty = true
	}
}

func (s *Store) AddRelayMessage(connID string, msg RelayMessage) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.state.Connections[connID]
	if c == nil {
		return false
	}
	c.Messages = append(c.Messages, msg)
	if len(c.Messages) > 512 {
		c.Messages = c.Messages[len(c.Messages)-512:]
	}
	c.UpdatedAt = nowUnix()
	return true
}

func (s *Store) MessagesSince(connID string, since int64) ([]RelayMessage, string, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.state.Connections[connID]
	if c == nil {
		return nil, "", 0
	}
	out := make([]RelayMessage, 0)
	var last int64
	for _, msg := range c.Messages {
		if msg.Seq > since {
			out = append(out, msg)
			if msg.Seq > last {
				last = msg.Seq
			}
		}
	}
	return out, c.Status, last
}

func (s *Store) Prune(now int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for h, sess := range s.state.Sessions {
		accessDone := sess.ExpiresAt < now
		refreshDone := sess.RefreshExpiresAt == 0 || sess.RefreshExpiresAt < now
		if sess.Revoked || (accessDone && refreshDone) {
			delete(s.state.Sessions, h)
			changed = true
		}
	}
	for id, c := range s.state.Calls {
		if c.State == "ringing" && now-c.CreatedAt > 60 {
			c.State = "ended"
			c.EndReason = "timeout"
			c.EndedAt = now
			c.UpdatedAt = now
			s.callSeq++
			c.Rev = s.callSeq
			changed = true
		}
		if c.State == "ended" && c.EndedAt > 0 && now-c.EndedAt > 3600 {
			delete(s.state.Calls, id)
			changed = true
		}
	}
	for id, c := range s.state.Connections {
		if c.ExpiresAt > 0 && c.ExpiresAt < now && c.Status != "closed" {
			c.Status = "closed"
			c.UpdatedAt = now
			changed = true
		}
		if c.Status == "closed" && now-c.UpdatedAt > 3600 {
			delete(s.state.Connections, id)
			changed = true
		}
	}
	for _, u := range s.state.Users {
		if u.ConnectedNode == "" {
			continue
		}
		n := s.state.Servers[u.ConnectedNode]
		if n != nil && !n.Revoked && n.Status != "offline" {
			continue
		}
		u.ConnectedNode = ""
		u.ConnectedAt = 0
		changed = true
	}
	if changed {
		s.dirty = true
	}
}

func (s *Store) GetRouting() RoutingConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Routing
}

func (s *Store) SetRouting(c RoutingConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.UpdatedAt = nowUnix()
	s.state.Routing = c
	s.dirty = true
}

func cloneUser(u *User) *User {
	if u == nil {
		return nil
	}
	cp := *u
	if u.Metadata != nil {
		cp.Metadata = map[string]string{}
		for k, v := range u.Metadata {
			cp.Metadata[k] = v
		}
	}
	return &cp
}

func cloneClient(c *Client) *Client {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Scopes = copyStrings(c.Scopes)
	return &cp
}

func cloneServer(n *ServerNode) *ServerNode {
	if n == nil {
		return nil
	}
	cp := *n
	cp.Services = copyStrings(n.Services)
	return &cp
}

func cloneCall(c *Call) *Call {
	if c == nil {
		return nil
	}
	cp := *c
	if c.Metadata != nil {
		cp.Metadata = map[string]string{}
		for k, v := range c.Metadata {
			cp.Metadata[k] = v
		}
	}
	cp.Signals = append([]Signal{}, c.Signals...)
	return &cp
}

func cloneConnection(c *Connection) *Connection {
	if c == nil {
		return nil
	}
	cp := *c
	if c.Metadata != nil {
		cp.Metadata = map[string]string{}
		for k, v := range c.Metadata {
			cp.Metadata[k] = v
		}
	}
	cp.Messages = append([]RelayMessage{}, c.Messages...)
	return &cp
}

func newID(prefix string, size int) string {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		panic("secure random unavailable")
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

const passwordIterations = 120000

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := pbkdf2([]byte(password), salt, passwordIterations, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", passwordIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iter := 0
	if _, err := fmt.Sscanf(parts[1], "%d", &iter); err != nil || iter < 1 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2([]byte(password), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func pbkdf2(password, salt []byte, iter, keyLen int) []byte {
	hLen := sha256.Size
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	var buf [4]byte
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		mac.Write(buf[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func validEmail(v string) bool {
	if len(v) < 5 || len(v) > 254 || strings.ContainsAny(v, " \t\r\n") {
		return false
	}
	if strings.Count(v, "@") != 1 {
		return false
	}
	at := strings.LastIndexByte(v, '@')
	local, domain := v[:at], v[at+1:]
	if local == "" || len(local) > 64 || domain == "" || len(domain) > 253 {
		return false
	}
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return false
	}
	if !strings.Contains(domain, ".") {
		return false
	}
	for _, r := range v {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}

func validPassword(v string) bool {
	if len(v) < 10 || len(v) > 200 {
		return false
	}
	for _, r := range v {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}

func cleanEmail(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

func hasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want || s == "*" {
			return true
		}
	}
	return false
}

func normalizeScopes(in []string) ([]string, error) {
	allowed := map[string]bool{
		"auth": true, "users": true, "search": true, "chat": true,
		"calls": true, "connections": true, "servers": true,
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		for _, part := range strings.Split(raw, ",") {
			s := strings.ToLower(strings.TrimSpace(part))
			if s == "" {
				continue
			}
			if !allowed[s] {
				return nil, fmt.Errorf("invalid scope: %s", s)
			}
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func copyStrings(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func atoiDefault(v string, def int) int {
	n := 0
	if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err != nil || n < 1 || n > 65535 {
		return def
	}
	return n
}

func hostnameOr(addr string) string {
	h, _ := os.Hostname()
	addr = strings.TrimSpace(addr)
	if addr != "" && addr != "0.0.0.0" && addr != "::" {
		return addr
	}
	if h != "" {
		return h
	}
	return "main"
}

func nowUnix() int64 {
	return time.Now().Unix()
}
