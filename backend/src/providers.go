package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Provider struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	APIKey    string `json:"api_key,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

type ProviderView struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasKey    bool   `json:"has_key"`
	CreatedAt int64  `json:"created_at"`
}

func (p *Provider) view() ProviderView {
	return ProviderView{
		ID:        p.ID,
		Label:     p.Label,
		Type:      p.Type,
		BaseURL:   p.BaseURL,
		Model:     p.Model,
		HasKey:    strings.TrimSpace(p.APIKey) != "",
		CreatedAt: p.CreatedAt,
	}
}

type ProviderStore struct {
	mu   sync.Mutex
	db   *sql.DB
	dir  string
	recs map[string]*Provider
}

func NewProviderStore(db *sql.DB, dir string) *ProviderStore {
	s := &ProviderStore{db: db, dir: dir, recs: make(map[string]*Provider)}
	s.load()
	return s
}

func (s *ProviderStore) load() {
	rows, err := s.db.Query(`SELECT id, label, type, base_url, model, api_key, created_at FROM providers`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p.ID, &p.Label, &p.Type, &p.BaseURL, &p.Model, &p.APIKey, &p.CreatedAt); err != nil || p.ID == "" {
			continue
		}
		cp := p
		s.recs[p.ID] = &cp
	}
	if len(s.recs) == 0 {
		s.importLegacy()
	}
}

func (s *ProviderStore) importLegacy() {
	p := legacyPath(s.dir, "providers.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var recs map[string]*Provider
	if err := json.Unmarshal(b, &recs); err != nil {
		return
	}
	for id, pr := range recs {
		if pr != nil && pr.ID != "" {
			s.recs[id] = pr
		}
	}
	s.persistLocked()
}

func (s *ProviderStore) persistLocked() {
	if _, err := s.db.Exec(`DELETE FROM providers`); err != nil {
		return
	}
	for id, p := range s.recs {
		_, _ = s.db.Exec(`INSERT INTO providers (id, label, type, base_url, model, api_key, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, p.Label, p.Type, p.BaseURL, p.Model, p.APIKey, p.CreatedAt)
	}
}

func normalizeRequestProvider(p *Provider) *Provider {
	if p == nil {
		return nil
	}
	model := strings.TrimSpace(truncateRunes(p.Model, 200))
	if model == "" {
		return nil
	}
	pt, ok := normalizeProviderType(p.Type)
	if !ok {
		return nil
	}
	base := strings.TrimSuffix(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = defaultBaseFor(pt)
	}
	label := strings.TrimSpace(truncateRunes(p.Label, 100))
	if label == "" {
		label = model
	}
	return &Provider{
		ID:        strings.TrimSpace(truncateRunes(p.ID, 80)),
		Label:     label,
		Type:      pt,
		BaseURL:   truncateRunes(base, 300),
		Model:     model,
		APIKey:    strings.TrimSpace(truncateRunes(p.APIKey, 500)),
		CreatedAt: p.CreatedAt,
	}
}

func normalizeProviderType(t string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "openai", "ollama", "llamacpp", "llama.cpp", "vllm", "custom":
		return "openai", true
	case "anthropic", "claude":
		return "anthropic", true
	}
	return "", false
}

func defaultBaseFor(ptype string) string {
	if ptype == "anthropic" {
		return "https://api.anthropic.com"
	}
	return "https://api.openai.com/v1"
}

func (s *ProviderStore) Add(label, ptype, base, key, model string) (*Provider, error) {
	pt, ok := normalizeProviderType(ptype)
	if !ok {
		return nil, fmt.Errorf("type must be openai or anthropic")
	}
	model = strings.TrimSpace(truncateRunes(model, 200))
	if model == "" {
		return nil, fmt.Errorf("model required")
	}
	label = strings.TrimSpace(truncateRunes(label, 100))
	if label == "" {
		label = model
	}
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultBaseFor(pt)
	}
	p := &Provider{
		ID:        fmt.Sprintf("pv_%d", time.Now().UnixNano()),
		Label:     label,
		Type:      pt,
		BaseURL:   truncateRunes(base, 300),
		Model:     model,
		APIKey:    strings.TrimSpace(truncateRunes(key, 500)),
		CreatedAt: now(),
	}
	s.mu.Lock()
	s.recs[p.ID] = p
	s.persistLocked()
	s.mu.Unlock()
	return p, nil
}

func (s *ProviderStore) Update(id string, label, base, key, model *string, keepKey bool) (*Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.recs[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	if label != nil {
		v := strings.TrimSpace(truncateRunes(*label, 100))
		if v != "" {
			p.Label = v
		}
	}
	if base != nil {
		v := strings.TrimSuffix(strings.TrimSpace(*base), "/")
		if v != "" {
			p.BaseURL = truncateRunes(v, 300)
		}
	}
	if key != nil {
		if strings.TrimSpace(*key) == "" && !keepKey {
			p.APIKey = ""
		} else if strings.TrimSpace(*key) != "" {
			p.APIKey = strings.TrimSpace(truncateRunes(*key, 500))
		}
	}
	if model != nil {
		v := strings.TrimSpace(truncateRunes(*model, 200))
		if v != "" {
			p.Model = v
		}
	}
	s.persistLocked()
	return p, nil
}

func (s *ProviderStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recs[id]; !ok {
		return false
	}
	delete(s.recs, id)
	s.persistLocked()
	return true
}

func (s *ProviderStore) Get(id string) *Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.recs[id]
	if !ok {
		return nil
	}
	cp := *p
	return &cp
}

func (s *ProviderStore) List() []ProviderView {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ProviderView, 0, len(s.recs))
	for _, p := range s.recs {
		out = append(out, p.view())
	}
	return out
}

func (s *ProviderStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recs)
}

func (s *ProviderStore) All() []*Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Provider, 0, len(s.recs))
	for _, p := range s.recs {
		cp := *p
		out = append(out, &cp)
	}
	return out
}

type providerAuthError struct {
	msg string
}

func (e *providerAuthError) Error() string {
	return e.msg
}

func providerBaseCandidates(base string) []string {
	out := []string{}
	trimmed := strings.TrimSuffix(strings.TrimSpace(base), "/")
	if trimmed == "" {
		trimmed = "https://api.openai.com/v1"
	}
	out = append(out, trimmed)
	rest := strings.TrimPrefix(strings.TrimPrefix(trimmed, "https://"), "http://")
	if !strings.Contains(rest, "/") {
		out = append(out, trimmed+"/v1")
	}
	return out
}

func providerStatusError(label string, resp *http.Response, body []byte) error {
	text := strings.TrimSpace(string(body))
	if len(text) > 240 {
		text = text[:240]
	}
	if text == "" {
		return fmt.Errorf("%s: %d", label, resp.StatusCode)
	}
	return fmt.Errorf("%s: %d %s", label, resp.StatusCode, text)
}

func providerAuthFailed(err error) bool {
	var authErr *providerAuthError
	return errors.As(err, &authErr)
}

func probeOpenAIModels(ctx context.Context, client *http.Client, base, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(key) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return &providerAuthError{msg: "api anahtari gecersiz veya yetkisiz"}
	}
	return providerStatusError("model listesi", resp, body)
}

func probeOpenAIChat(ctx context.Context, client *http.Client, base, key, model string, withLimit bool) error {
	if strings.TrimSpace(model) == "" {
		model = "gpt-4o-mini"
	}
	payload := map[string]any{
		"model":    model,
		"messages": []map[string]string{{"role": "user", "content": "ping"}},
	}
	if withLimit {
		payload["max_tokens"] = 1
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(key) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return &providerAuthError{msg: "api anahtari gecersiz veya yetkisiz"}
	}
	return providerStatusError("chat denemesi", resp, body)
}

func testOpenAIProvider(ctx context.Context, base, key, model string) error {
	client := &http.Client{Timeout: 25 * time.Second}
	candidates := providerBaseCandidates(base)
	var lastErr error
	for _, candidate := range candidates {
		err := probeOpenAIModels(ctx, client, candidate, key)
		if err == nil {
			return nil
		}
		if providerAuthFailed(err) {
			return err
		}
		lastErr = err
	}
	for _, candidate := range candidates {
		err := probeOpenAIChat(ctx, client, candidate, key, model, true)
		if err == nil {
			return nil
		}
		if providerAuthFailed(err) {
			return err
		}
		lastErr = err
		if strings.Contains(err.Error(), "400") {
			err = probeOpenAIChat(ctx, client, candidate, key, model, false)
			if err == nil {
				return nil
			}
			if providerAuthFailed(err) {
				return err
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("provider erisilemedi")
	}
	return lastErr
}

type anthChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

func anthropicTools(tools []Tool) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		schema := map[string]any{"type": "object"}
		if t.Function.Parameters != nil {
			schema = t.Function.Parameters
		}
		out = append(out, map[string]any{
			"name":         t.Function.Name,
			"description":  t.Function.Description,
			"input_schema": schema,
		})
	}
	return out
}

func toAnthropicMessages(msgs []ChatMessage) (string, []anthChatMessage) {
	var system []string
	var out []anthChatMessage
	setBlocks := func(role string, b []any) {
		if n := len(out); n > 0 && out[n-1].Role == role {
			if prev, ok := out[n-1].Content.([]any); ok {
				out[n-1].Content = append(prev, b...)
				return
			}
			out[n-1].Content = append([]any{out[n-1].Content}, b...)
			return
		}
		out = append(out, anthChatMessage{Role: role, Content: b})
	}
	for _, m := range msgs {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				system = append(system, m.Content)
			}
		case "assistant":
			var b []any
			if strings.TrimSpace(m.Content) != "" {
				b = append(b, map[string]any{"type": "text", "text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				var input any = map[string]any{}
				if len(tc.Function.Arguments) > 0 {
					_ = json.Unmarshal(tc.Function.Arguments, &input)
					if input == nil {
						input = map[string]any{}
					}
				}
				b = append(b, map[string]any{"type": "tool_use", "id": tc.ID, "name": tc.Function.Name, "input": input})
			}
			if len(b) == 0 {
				b = append(b, map[string]any{"type": "text", "text": "..."})
			}
			setBlocks("assistant", b)
		case "tool":
			id := strings.TrimSpace(m.ToolCallID)
			if id == "" {
				id = "x"
			}
			text := m.Content
			if strings.TrimSpace(text) == "" {
				text = "ok"
			}
			setBlocks("user", []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": text}})
		default:
			text := m.Content
			if strings.TrimSpace(text) == "" {
				text = "..."
			}
			setBlocks("user", []any{map[string]any{"type": "text", "text": text}})
		}
	}
	for i := range out {
		if b, ok := out[i].Content.([]any); ok && len(b) == 1 {
			if m, ok := b[0].(map[string]any); ok && m["type"] == "text" {
				if t, ok := m["text"].(string); ok {
					out[i].Content = t
				}
			}
		}
	}
	return strings.Join(system, "\n\n"), out
}

func anthropicChat(ctx context.Context, base, key, model string, msgs []ChatMessage, tools []Tool) (ChatMessage, error) {
	if strings.TrimSpace(key) == "" {
		return ChatMessage{}, fmt.Errorf("anthropic api anahtari gerekli")
	}
	system, messages := toAnthropicMessages(msgs)
	body := map[string]any{
		"model":      model,
		"max_tokens": 2048,
		"messages":   messages,
	}
	if system != "" {
		body["system"] = system
	}
	if len(tools) > 0 {
		body["tools"] = anthropicTools(tools)
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimSuffix(base, "/")+"/v1/messages", bytes.NewReader(raw))
	if err != nil {
		return ChatMessage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", strings.TrimSpace(key))
	req.Header.Set("anthropic-version", "2023-06-01")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ChatMessage{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return ChatMessage{}, fmt.Errorf("anthropic %d: %s", resp.StatusCode, truncateRunes(e.Error.Message, 300))
		}
		return ChatMessage{}, fmt.Errorf("anthropic %d", resp.StatusCode)
	}
	var out struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return ChatMessage{}, err
	}
	var texts []string
	var calls []ToolCall
	for _, c := range out.Content {
		switch c.Type {
		case "text":
			if c.Text != "" {
				texts = append(texts, c.Text)
			}
		case "tool_use":
			args := c.Input
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			calls = append(calls, ToolCall{
				ID:   c.ID,
				Type: "function",
				Function: ToolCallFunc{
					Name:      c.Name,
					Arguments: args,
				},
			})
		}
	}
	return ChatMessage{Role: "assistant", Content: strings.Join(texts, "\n"), ToolCalls: calls}, nil
}

func testAnthropicProvider(ctx context.Context, base, key, model string) error {
	if strings.TrimSpace(model) == "" {
		model = "claude-sonnet-4-5"
	}
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("anthropic api anahtari gerekli")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	for _, candidate := range providerBaseCandidates(base) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate+"/models", nil)
		if err != nil {
			return err
		}
		req.Header.Set("x-api-key", strings.TrimSpace(key))
		req.Header.Set("anthropic-version", "2023-06-01")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return nil
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return &providerAuthError{msg: "api anahtari gecersiz veya yetkisiz"}
		}
		if len(body) > 0 {
			continue
		}
	}
	if _, err := anthropicChat(ctx, base, key, model, []ChatMessage{{Role: "user", Content: "ping"}}, nil); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.agent.prov.List())
	case "POST":
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Label   string `json:"label"`
			Type    string `json:"type"`
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
			Model   string `json:"model"`
		}
		if !decodeJSON(w, r, 8<<10, &req) {
			return
		}
		p, err := s.agent.prov.Add(req.Label, req.Type, req.BaseURL, req.APIKey, req.Model)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		s.log.Info("provider added", "id", p.ID, "label", p.Label)
		writeJSON(w, 200, p.view())
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleProviderItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/providers/")), "/")
	if id == "" || strings.HasPrefix(id, "test") {
		writeErr(w, 400, "id required")
		return
	}
	switch r.Method {
	case "PUT":
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Label   *string `json:"label"`
			BaseURL *string `json:"base_url"`
			APIKey  *string `json:"api_key"`
			Model   *string `json:"model"`
		}
		if !decodeJSON(w, r, 8<<10, &req) {
			return
		}
		p, err := s.agent.prov.Update(id, req.Label, req.BaseURL, req.APIKey, req.Model, true)
		if err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		writeJSON(w, 200, p.view())
	case "DELETE":
		if !s.checkRate(w, r, true) {
			return
		}
		if s.agent.prov.Delete(id) {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		writeErr(w, 404, "not found")
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleProviderTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/providers/test/")), "/")
	p := s.agent.prov.Get(id)
	if p == nil {
		writeErr(w, 404, "not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var err error
	if p.Type == "anthropic" {
		err = testAnthropicProvider(ctx, p.BaseURL, p.APIKey, p.Model)
	} else {
		err = testOpenAIProvider(ctx, p.BaseURL, p.APIKey, p.Model)
	}
	if err != nil {
		s.log.Warn("provider test failed", "id", id, "err", err)
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
