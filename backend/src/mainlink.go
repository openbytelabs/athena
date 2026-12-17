package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type mainLinkFile struct {
	URL          string `json:"url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	UserID       string `json:"user_id,omitempty"`
	LinkedAt     int64  `json:"linked_at"`
}

func mainLinkFilePath() string {
	return filepath.Join(dataDir(), "main-link.json")
}

func mainLinkNodeStatePath() string {
	return filepath.Join(dataDir(), "main-link-node.json")
}

func loadMainLinkFile() *mainLinkFile {
	raw, err := os.ReadFile(mainLinkFilePath())
	if err != nil {
		return nil
	}
	var f mainLinkFile
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	f.URL = strings.TrimRight(strings.TrimSpace(f.URL), "/")
	f.ClientID = strings.TrimSpace(f.ClientID)
	f.ClientSecret = strings.TrimSpace(f.ClientSecret)
	f.UserID = strings.TrimSpace(f.UserID)
	if f.URL == "" || f.ClientID == "" || f.ClientSecret == "" {
		return nil
	}
	return &f
}

func saveMainLinkFile(f *mainLinkFile) error {
	if f == nil {
		return nil
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	dir := filepath.Dir(mainLinkFilePath())
	_ = os.MkdirAll(dir, 0700)
	return os.WriteFile(mainLinkFilePath(), append(raw, '\n'), 0600)
}

func removeMainLinkFile() {
	_ = os.Remove(mainLinkFilePath())
	_ = os.Remove(mainLinkNodeStatePath())
}

func applyMainLink(cfg *Config) {
	if cfg == nil || strings.TrimSpace(cfg.MainURL) != "" {
		return
	}
	f := loadMainLinkFile()
	if f == nil {
		return
	}
	cfg.MainURL = f.URL
	cfg.MainClientID = f.ClientID
	cfg.MainClientSecret = f.ClientSecret
	cfg.MainNode = true
	cfg.MainStatePath = mainLinkNodeStatePath()
}

func (s *Server) mainClient() *MainClient {
	s.mainMu.RLock()
	defer s.mainMu.RUnlock()
	return s.main
}

func (s *Server) setMainClient(c *MainClient, cancel context.CancelFunc) {
	s.mainMu.Lock()
	s.main = c
	s.mainCancel = cancel
	s.mainMu.Unlock()
	if s.agent != nil {
		s.agent.main = c
	}
}

func (s *Server) stopMainClient() {
	s.mainMu.Lock()
	cancel := s.mainCancel
	s.mainCancel = nil
	s.main = nil
	s.mainMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if s.agent != nil {
		s.agent.main = nil
	}
}

func (s *Server) detachMainClient() {
	client := s.mainClient()
	if client == nil {
		s.stopMainClient()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	_ = client.ClearPresence(ctx)
	_ = client.UnregisterNode(ctx)
	cancel()
	s.stopMainClient()
}

func mainClientErrorStatus(err error) int {
	if status := mainErrorStatus(err); status != 0 {
		return status
	}
	return http.StatusBadGateway
}

func (s *Server) handleMainLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req struct {
		URL          string `json:"url"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		UserToken    string `json:"user_token"`
	}
	if !decodeJSON(w, r, 16<<10, &req) {
		return
	}
	base := strings.TrimRight(strings.TrimSpace(req.URL), "/")
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		writeErr(w, http.StatusBadRequest, "geçerli bir sunucu adresi gerekli")
		return
	}
	clientID := strings.TrimSpace(req.ClientID)
	clientSecret := strings.TrimSpace(req.ClientSecret)
	token := strings.TrimSpace(req.UserToken)
	if clientID == "" || clientSecret == "" {
		writeErr(w, http.StatusBadRequest, "istemci kimliği ve anahtarı gerekli")
		return
	}
	if token == "" {
		writeErr(w, http.StatusBadRequest, "hesap oturumu gerekli")
		return
	}
	s.detachMainClient()
	removeMainLinkFile()
	linkCfg := *s.cfg
	linkCfg.MainURL = base
	linkCfg.MainClientID = clientID
	linkCfg.MainClientSecret = clientSecret
	linkCfg.MainUserToken = token
	linkCfg.MainEmail = ""
	linkCfg.MainPassword = ""
	linkCfg.MainNode = true
	linkCfg.MainNodeID = ""
	linkCfg.MainNodeCredential = ""
	linkCfg.MainStatePath = mainLinkNodeStatePath()
	linkCfg.MainServices = []string{"search", "chat", "calls", "connections", "control"}
	if linkCfg.MainCapacity <= 0 {
		linkCfg.MainCapacity = 100
	}
	client := NewMainClient(&linkCfg, s.log)
	if client == nil {
		writeErr(w, http.StatusBadRequest, "sunucu istemcisi başlatılamadı")
		return
	}
	client.control = s.executeControlAction
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	userID, err := client.VerifyUser(ctx)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "hesap oturumu doğrulanamadı: "+err.Error())
		return
	}
	if err := client.registerNode(ctx); err != nil {
		writeErr(w, mainClientErrorStatus(err), "bilgisayar sunucuya bağlanamadı: "+err.Error())
		return
	}
	presenceErr := client.SetPresence(ctx)
	if err := saveMainLinkFile(&mainLinkFile{
		URL:          base,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		UserID:       userID,
		LinkedAt:     time.Now().Unix(),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "bağlantı kaydedilemedi")
		return
	}
	runCtx, runCancel := context.WithCancel(context.Background())
	s.setMainClient(client, runCancel)
	go client.Start(runCtx)
	out := client.Status()
	out["presence"] = presenceErr == nil
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleMainUnlink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.detachMainClient()
	removeMainLinkFile()
	writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
}
