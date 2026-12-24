package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type AIProvider struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	Label      string `json:"label"`
	Type       string `json:"type"`
	BaseURL    string `json:"base_url"`
	Model      string `json:"model"`
	KeyEnc     string `json:"key_enc,omitempty"`
	Status     string `json:"status"`
	LastTestAt int64  `json:"last_test_at,omitempty"`
	LastTestOK bool   `json:"last_test_ok,omitempty"`
	LastError  string `json:"last_error,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

type AIProviderView struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Type       string `json:"type"`
	BaseURL    string `json:"base_url"`
	Model      string `json:"model"`
	Status     string `json:"status"`
	HasKey     bool   `json:"has_key"`
	Selected   bool   `json:"selected"`
	LastTestAt int64  `json:"last_test_at,omitempty"`
	LastTestOK bool   `json:"last_test_ok"`
	LastError  string `json:"last_error,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

type aiCipher struct {
	aead cipher.AEAD
}

func loadAICipher(dir string, log *slog.Logger) *aiCipher {
	path := filepath.Join(dir, "ai.key")
	key, err := os.ReadFile(path)
	if err != nil || len(key) != 32 {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			log.Error("ai key generation failed", "err", err)
			return nil
		}
		if err := os.WriteFile(path, key, 0600); err != nil {
			log.Error("ai key write failed", "err", err)
			return nil
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		log.Error("ai cipher failed", "err", err)
		return nil
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		log.Error("ai gcm failed", "err", err)
		return nil
	}
	return &aiCipher{aead: aead}
}

func (c *aiCipher) seal(plain string) string {
	if c == nil || strings.TrimSpace(plain) == "" {
		return ""
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return ""
	}
	out := c.aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.RawURLEncoding.EncodeToString(out)
}

func (c *aiCipher) open(enc string) string {
	if c == nil || strings.TrimSpace(enc) == "" {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || len(raw) < c.aead.NonceSize() {
		return ""
	}
	nonce, body := raw[:c.aead.NonceSize()], raw[c.aead.NonceSize():]
	plain, err := c.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

func normalizeAIProviderType(t string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "openai", "openai-compatible", "compatible", "ollama", "llamacpp", "llama.cpp", "vllm", "custom", "groq":
		return "openai", true
	case "anthropic", "claude":
		return "anthropic", true
	}
	return "", false
}

func defaultAIBase(ptype string) string {
	if ptype == "anthropic" {
		return "https://api.anthropic.com"
	}
	return "https://api.openai.com/v1"
}

func normalizeAIBase(raw, ptype string) string {
	raw = strings.TrimSuffix(strings.TrimSpace(raw), "/")
	if raw == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if ptype == "anthropic" {
		switch {
		case strings.HasSuffix(u.Path, "/v1/messages"):
			u.Path = strings.TrimSuffix(u.Path, "/v1/messages")
		case strings.HasSuffix(u.Path, "/v1"):
			u.Path = strings.TrimSuffix(u.Path, "/v1")
		}
	} else {
		u.Path = strings.TrimSuffix(u.Path, "/chat/completions")
		host := strings.ToLower(u.Hostname())
		if (host == "api.deepseek.com" || host == "api.openai.com") && (u.Path == "" || u.Path == "/") {
			u.Path = "/v1"
		}
	}
	return strings.TrimSuffix(u.String(), "/")
}

func validAIBase(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.TrimSpace(u.Host) != ""
}

func (p *AIProvider) view(selected string) AIProviderView {
	if p == nil {
		return AIProviderView{}
	}
	return AIProviderView{
		ID:         p.ID,
		Label:      p.Label,
		Type:       p.Type,
		BaseURL:    p.BaseURL,
		Model:      p.Model,
		Status:     p.Status,
		HasKey:     strings.TrimSpace(p.KeyEnc) != "",
		Selected:   p.ID == selected,
		LastTestAt: p.LastTestAt,
		LastTestOK: p.LastTestOK,
		LastError:  p.LastError,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
}

func (s *Store) CreateAIProvider(p *AIProvider) error {
	if p == nil || strings.TrimSpace(p.UserID) == "" || strings.TrimSpace(p.Model) == "" {
		return errors.New("invalid provider")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.AIProviders == nil {
		s.state.AIProviders = map[string]*AIProvider{}
	}
	p.ID = newID("aip_", 18)
	p.Status = "active"
	p.CreatedAt = nowUnix()
	p.UpdatedAt = p.CreatedAt
	cp := *p
	s.state.AIProviders[p.ID] = &cp
	s.dirty = true
	return nil
}

func (s *Store) GetAIProvider(id string) *AIProvider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.state.AIProviders[id]
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

func (s *Store) ListAIProvidersForUser(userID string) []*AIProvider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*AIProvider, 0)
	for _, p := range s.state.AIProviders {
		if p.UserID == userID {
			cp := *p
			out = append(out, &cp)
		}
	}
	return out
}

func (s *Store) UpdateAIProvider(p *AIProvider) bool {
	if p == nil || strings.TrimSpace(p.ID) == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.state.AIProviders[p.ID]
	if old == nil {
		return false
	}
	p.UserID = old.UserID
	p.CreatedAt = old.CreatedAt
	p.UpdatedAt = nowUnix()
	cp := *p
	s.state.AIProviders[p.ID] = &cp
	s.dirty = true
	return true
}

func (s *Store) DeleteAIProvider(id, userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.state.AIProviders[id]
	if p == nil || p.UserID != userID {
		return false
	}
	delete(s.state.AIProviders, id)
	for _, u := range s.state.Users {
		if u.AIProviderID == id {
			u.AIProviderID = ""
			u.UpdatedAt = nowUnix()
		}
	}
	s.dirty = true
	return true
}

func (s *Store) SetActiveAIProvider(userID, providerID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.state.Users[userID]
	if u == nil {
		return false
	}
	if providerID != "" {
		p := s.state.AIProviders[providerID]
		if p == nil || p.UserID != userID || p.Status != "active" {
			return false
		}
	}
	u.AIProviderID = providerID
	u.UpdatedAt = nowUnix()
	s.dirty = true
	return true
}

func (s *Store) ActiveAIProviderForUser(userID string) *AIProvider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u := s.state.Users[userID]
	if u == nil || strings.TrimSpace(u.AIProviderID) == "" {
		return nil
	}
	p := s.state.AIProviders[u.AIProviderID]
	if p == nil || p.UserID != userID || p.Status != "active" {
		return nil
	}
	cp := *p
	return &cp
}

func (a *App) handleAIProviders(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		list := a.store.ListAIProvidersForUser(user.ID)
		out := make([]AIProviderView, 0, len(list))
		for _, p := range list {
			out = append(out, p.view(user.AIProviderID))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"providers": out, "count": len(out), "active_id": user.AIProviderID,
		})
	case http.MethodPost:
		var req struct {
			Label   string `json:"label"`
			Type    string `json:"type"`
			BaseURL string `json:"base_url"`
			Model   string `json:"model"`
			APIKey  string `json:"api_key"`
		}
		if !decodeJSON(w, r, 16<<10, &req, true) {
			return
		}
		ptype, valid := normalizeAIProviderType(req.Type)
		if !valid {
			writeErr(w, http.StatusBadRequest, "type must be openai or anthropic")
			return
		}
		model := cleanText(req.Model, 200)
		if model == "" {
			writeErr(w, http.StatusBadRequest, "model required")
			return
		}
		base := normalizeAIBase(cleanText(req.BaseURL, 300), ptype)
		if base == "" {
			base = defaultAIBase(ptype)
		}
		if !validAIBase(base) {
			writeErr(w, http.StatusBadRequest, "invalid base url")
			return
		}
		label := cleanText(req.Label, 100)
		if label == "" {
			label = model
		}
		p := &AIProvider{
			UserID:  user.ID,
			Label:   label,
			Type:    ptype,
			BaseURL: base,
			Model:   model,
			KeyEnc:  a.ai.seal(cleanText(req.APIKey, 500)),
		}
		if err := a.store.CreateAIProvider(p); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if user.AIProviderID == "" {
			a.store.SetActiveAIProvider(user.ID, p.ID)
		}
		fresh := a.store.GetUser(user.ID)
		selected := ""
		if fresh != nil {
			selected = fresh.AIProviderID
		}
		writeJSON(w, http.StatusCreated, map[string]any{"provider": p.view(selected)})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleAIProviderItem(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "provider id required")
		return
	}
	p := a.store.GetAIProvider(id)
	if p == nil || p.UserID != user.ID {
		writeErr(w, http.StatusNotFound, "provider not found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"provider": p.view(user.AIProviderID)})
	case http.MethodPatch:
		var req struct {
			Label   *string `json:"label"`
			BaseURL *string `json:"base_url"`
			Model   *string `json:"model"`
			APIKey  *string `json:"api_key"`
			Status  *string `json:"status"`
		}
		if !decodeJSON(w, r, 16<<10, &req, true) {
			return
		}
		if req.Label != nil {
			if v := cleanText(*req.Label, 100); v != "" {
				p.Label = v
			}
		}
		if req.Model != nil {
			if v := cleanText(*req.Model, 200); v != "" {
				p.Model = v
			}
		}
		if req.BaseURL != nil {
			v := normalizeAIBase(cleanText(*req.BaseURL, 300), p.Type)
			if v != "" && !validAIBase(v) {
				writeErr(w, http.StatusBadRequest, "invalid base url")
				return
			}
			if v != "" {
				p.BaseURL = v
			}
		}
		if req.APIKey != nil {
			p.KeyEnc = a.ai.seal(cleanText(*req.APIKey, 500))
		}
		if req.Status != nil {
			v := strings.ToLower(strings.TrimSpace(*req.Status))
			if v != "active" && v != "inactive" {
				writeErr(w, http.StatusBadRequest, "invalid status")
				return
			}
			p.Status = v
			if v == "inactive" {
				a.store.SetActiveAIProvider(user.ID, "")
			}
		}
		if !a.store.UpdateAIProvider(p) {
			writeErr(w, http.StatusNotFound, "provider not found")
			return
		}
		fresh := a.store.GetUser(user.ID)
		selected := ""
		if fresh != nil {
			selected = fresh.AIProviderID
		}
		writeJSON(w, http.StatusOK, map[string]any{"provider": p.view(selected)})
	case http.MethodDelete:
		if !a.store.DeleteAIProvider(id, user.ID) {
			writeErr(w, http.StatusNotFound, "provider not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleAIProviderTest(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "provider id required")
		return
	}
	p := a.store.GetAIProvider(id)
	if p == nil || p.UserID != user.ID {
		writeErr(w, http.StatusNotFound, "provider not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	err := testAIProvider(ctx, p.Type, p.BaseURL, a.ai.open(p.KeyEnc), p.Model)
	p.LastTestAt = nowUnix()
	p.LastTestOK = err == nil
	p.LastError = ""
	if err != nil {
		p.LastError = cleanText(err.Error(), 240)
	}
	a.store.UpdateAIProvider(p)
	out := map[string]any{"ok": err == nil, "provider": p.view(user.AIProviderID)}
	if err != nil {
		out["error"] = p.LastError
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) handleAIProviderActivate(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "provider id required")
		return
	}
	switch r.Method {
	case http.MethodPost:
		if !a.store.SetActiveAIProvider(user.ID, id) {
			writeErr(w, http.StatusBadRequest, "provider not available")
			return
		}
	case http.MethodDelete:
		if !a.store.SetActiveAIProvider(user.ID, "") {
			writeErr(w, http.StatusBadRequest, "could not clear provider")
			return
		}
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"active_id": a.store.GetUser(user.ID).AIProviderID})
}

func aiProviderBaseCandidates(ptype, base string) []string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultAIBase(ptype)
	}
	out := []string{base}
	if ptype != "anthropic" {
		rest := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
		if !strings.Contains(rest, "/") {
			out = append(out, base+"/v1")
		}
	}
	return out
}

func aiProviderStatusError(label string, resp *http.Response, body []byte) error {
	text := strings.TrimSpace(string(body))
	if len(text) > 240 {
		text = text[:240]
	}
	if text == "" {
		return fmt.Errorf("%s: %d", label, resp.StatusCode)
	}
	return fmt.Errorf("%s: %d %s", label, resp.StatusCode, text)
}

func aiProviderAuthFailed(err error) bool {
	var authErr *aiProviderAuthError
	return errors.As(err, &authErr)
}

type aiProviderAuthError struct {
	msg string
}

func (e *aiProviderAuthError) Error() string {
	return e.msg
}

func aiProviderModelsURL(ptype, base string) string {
	if ptype == "anthropic" {
		return base + "/v1/models"
	}
	return base + "/models"
}

func probeAIProviderModels(ctx context.Context, client *http.Client, ptype, base, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, aiProviderModelsURL(ptype, base), nil)
	if err != nil {
		return err
	}
	if ptype == "anthropic" {
		if key != "" {
			req.Header.Set("x-api-key", key)
		}
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return &aiProviderAuthError{msg: "api anahtari gecersiz"}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return aiProviderStatusError("model listesi", resp, body)
	}
	var probe map[string]any
	if json.Unmarshal(body, &probe) == nil {
		if _, ok := probe["data"]; !ok {
			if _, ok := probe["models"]; !ok {
				if _, ok := probe["object"]; !ok {
					return aiProviderStatusError("model listesi", resp, body)
				}
			}
		}
	}
	return nil
}

func probeAIProviderChat(ctx context.Context, client *http.Client, ptype, base, key, model string) error {
	if strings.TrimSpace(model) == "" {
		return fmt.Errorf("model tanimi yok")
	}
	endpoint := base + "/chat/completions"
	payload := map[string]any{
		"model":    model,
		"messages": []map[string]string{{"role": "user", "content": "ping"}},
	}
	if ptype == "anthropic" {
		endpoint = base + "/v1/messages"
		payload = map[string]any{
			"model":      model,
			"max_tokens": 16,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		}
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if ptype == "anthropic" {
		if key != "" {
			req.Header.Set("x-api-key", key)
		}
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return &aiProviderAuthError{msg: "api anahtari gecersiz"}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return aiProviderStatusError("chat denemesi", resp, body)
	}
	return nil
}

func testAIProvider(ctx context.Context, ptype, base, key, model string) error {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultAIBase(ptype)
	}
	key = strings.TrimSpace(key)
	client := &http.Client{Timeout: 25 * time.Second}
	candidates := aiProviderBaseCandidates(ptype, base)
	var lastErr error
	for _, candidate := range candidates {
		err := probeAIProviderModels(ctx, client, ptype, candidate, key)
		if err == nil {
			return nil
		}
		if aiProviderAuthFailed(err) {
			return err
		}
		lastErr = err
	}
	for _, candidate := range candidates {
		err := probeAIProviderChat(ctx, client, ptype, candidate, key, model)
		if err == nil {
			return nil
		}
		if aiProviderAuthFailed(err) {
			return err
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("saglayici erisilemedi")
	}
	return lastErr
}

func (a *App) chatProviderFor(user *User, model string) *AIProvider {
	if user == nil {
		return nil
	}
	model = strings.TrimSpace(model)
	if strings.HasPrefix(model, "aip_") {
		p := a.store.GetAIProvider(model)
		if p != nil && p.UserID == user.ID && p.Status == "active" {
			return p
		}
		return nil
	}
	if model == "" || model == "auto" || model == "account" {
		return a.store.ActiveAIProviderForUser(user.ID)
	}
	return nil
}

const directChatSystem = "Sen Athena'sin. Kullaniciyla Turkce, kisa ve dogal konus. Telefon gorusmesi icin cevaplarin bir ile uc cumle arasinda olsun. Markdown, liste veya kod blogu kullanma."

func (a *App) directChat(ctx context.Context, p *AIProvider, message string) (string, error) {
	return a.directChatWith(ctx, p, directChatSystem, message)
}

func (a *App) directChatWith(ctx context.Context, p *AIProvider, system, message string) (string, error) {
	return a.directChatWithHistory(ctx, p, system, message, nil)
}

func chatRoleForProvider(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "athena", "assistant":
		return "assistant"
	default:
		return "user"
	}
}

func buildProviderMessages(history []chatHistoryEntry, message string, anthropic bool) []map[string]string {
	entries := make([]map[string]string, 0, len(history)+1)
	for _, item := range history {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		role := chatRoleForProvider(item.Role)
		if anthropic && len(entries) > 0 && entries[len(entries)-1]["role"] == role {
			entries[len(entries)-1]["content"] += "\n" + text
			continue
		}
		entries = append(entries, map[string]string{"role": role, "content": text})
	}
	if anthropic && len(entries) > 0 && entries[len(entries)-1]["role"] == "user" {
		entries[len(entries)-1]["content"] += "\n" + message
	} else {
		entries = append(entries, map[string]string{"role": "user", "content": message})
	}
	return entries
}

func (a *App) directChatWithHistory(ctx context.Context, p *AIProvider, system, message string, history []chatHistoryEntry) (string, error) {
	if p == nil {
		return "", errors.New("provider required")
	}
	model := strings.TrimSpace(p.Model)
	if model == "" {
		return "", errors.New("provider model required")
	}
	key := ""
	if a.ai != nil {
		key = strings.TrimSpace(a.ai.open(p.KeyEnc))
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return "", errors.New("message required")
	}
	if strings.TrimSpace(system) == "" {
		system = directChatSystem
	}
	client := &http.Client{Timeout: 90 * time.Second}
	var lastErr error
	anthropic := p.Type == "anthropic"
	providerMessages := buildProviderMessages(history, message, anthropic)
	for _, base := range aiProviderBaseCandidates(p.Type, strings.TrimSpace(p.BaseURL)) {
		endpoint := base + "/chat/completions"
		openAIMessages := append([]map[string]string{{"role": "system", "content": system}}, providerMessages...)
		body := map[string]any{
			"model":       model,
			"temperature": 0.4,
			"messages":    openAIMessages,
		}
		if anthropic {
			endpoint = base + "/v1/messages"
			body = map[string]any{
				"model":      model,
				"max_tokens": 1024,
				"system":     system,
				"messages":   providerMessages,
			}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(raw)))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if p.Type == "anthropic" {
			req.Header.Set("x-api-key", key)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		payload, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusNotFound && len(aiProviderBaseCandidates(p.Type, base)) > 1 {
			lastErr = fmt.Errorf("provider %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			var e struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(payload, &e) == nil && e.Error.Message != "" {
				return "", fmt.Errorf("provider %d: %s", resp.StatusCode, cleanText(e.Error.Message, 200))
			}
			return "", fmt.Errorf("provider %d", resp.StatusCode)
		}
		if p.Type == "anthropic" {
			var out struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			}
			if err := json.Unmarshal(payload, &out); err != nil {
				return "", err
			}
			var parts []string
			for _, item := range out.Content {
				if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
					parts = append(parts, strings.TrimSpace(item.Text))
				}
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), nil
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(payload, &out); err != nil {
			return "", err
		}
		if len(out.Choices) == 0 {
			return "", errors.New("empty provider response")
		}
		return strings.TrimSpace(out.Choices[0].Message.Content), nil
	}
	if lastErr == nil {
		lastErr = errors.New("provider unavailable")
	}
	return "", lastErr
}

func (a *App) chatProviderPayload(p *AIProvider) map[string]any {
	if p == nil {
		return nil
	}
	return map[string]any{
		"id":       p.ID,
		"label":    p.Label,
		"type":     p.Type,
		"base_url": p.BaseURL,
		"model":    p.Model,
		"api_key":  a.ai.open(p.KeyEnc),
	}
}

func (a *App) handleAIProviderModels(w http.ResponseWriter, r *http.Request) {
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "provider id required")
		return
	}
	provider := a.store.GetAIProvider(id)
	if provider == nil || provider.UserID != user.ID {
		writeErr(w, http.StatusNotFound, "provider not found")
		return
	}
	models, err := a.fetchAIProviderModels(r.Context(), provider)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"models":  models,
		"current": provider.Model,
	})
}

func (a *App) fetchAIProviderModels(ctx context.Context, p *AIProvider) ([]string, error) {
	key := ""
	if a.ai != nil {
		key = strings.TrimSpace(a.ai.open(p.KeyEnc))
	}
	client := &http.Client{Timeout: 20 * time.Second}
	var lastErr error
	for _, base := range aiProviderBaseCandidates(p.Type, strings.TrimSpace(p.BaseURL)) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, aiProviderModelsURL(p.Type, base), nil)
		if err != nil {
			return nil, err
		}
		if p.Type == "anthropic" {
			req.Header.Set("x-api-key", key)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusNotFound && len(aiProviderBaseCandidates(p.Type, base)) > 1 {
			lastErr = fmt.Errorf("saglayici %d dondurdu", resp.StatusCode)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("saglayici %d dondurdu", resp.StatusCode)
		}
		var out struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct {
				ID string `json:"id"`
			} `json:"models"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, fmt.Errorf("beklenmeyen yanit")
		}
		seen := map[string]bool{}
		models := make([]string, 0, len(out.Data)+len(out.Models))
		for _, item := range append(out.Data, out.Models...) {
			name := strings.TrimSpace(item.ID)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			models = append(models, name)
		}
		if len(models) == 0 {
			return nil, fmt.Errorf("model listesi bos")
		}
		sort.Strings(models)
		return models, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("saglayici erisilemedi")
	}
	return nil, lastErr
}
