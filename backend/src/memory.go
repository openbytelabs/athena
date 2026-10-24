package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type MemoryEntry struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Session   string `json:"session"`
	CreatedAt int64  `json:"created_at"`
}

type MemoryStore struct {
	mu    sync.Mutex
	db    *sql.DB
	dir   string
	items []MemoryEntry
}

func NewMemoryStore(db *sql.DB, dir string) *MemoryStore {
	m := &MemoryStore{db: db, dir: dir}
	m.load()
	return m
}

func (m *MemoryStore) load() {
	rows, err := m.db.Query(`SELECT id, text, session, created_at FROM memory ORDER BY rowid`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var e MemoryEntry
		if err := rows.Scan(&e.ID, &e.Text, &e.Session, &e.CreatedAt); err != nil || e.ID == "" {
			continue
		}
		m.items = append(m.items, e)
	}
	if len(m.items) == 0 {
		m.importLegacy()
	}
}

func (m *MemoryStore) importLegacy() {
	p := legacyPath(m.dir, "memory.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var items []MemoryEntry
	if err := json.Unmarshal(b, &items); err != nil {
		return
	}
	for _, e := range items {
		if e.ID != "" {
			m.items = append(m.items, e)
		}
	}
	m.persistLocked()
}

func (m *MemoryStore) persistLocked() {
	if _, err := m.db.Exec(`DELETE FROM memory`); err != nil {
		return
	}
	for _, e := range m.items {
		_, _ = m.db.Exec(`INSERT INTO memory (id, text, session, created_at) VALUES (?, ?, ?, ?)`, e.ID, e.Text, e.Session, e.CreatedAt)
	}
}

func (m *MemoryStore) Add(session, text string) MemoryEntry {
	text = strings.TrimSpace(truncateRunes(text, 1000))
	e := MemoryEntry{
		ID:        fmt.Sprintf("mem_%d", time.Now().UnixNano()),
		Text:      text,
		Session:   cleanSession(session),
		CreatedAt: time.Now().Unix(),
	}
	m.mu.Lock()
	m.items = append(m.items, e)
	if len(m.items) > 500 {
		m.items = m.items[len(m.items)-500:]
	}
	m.persistLocked()
	m.mu.Unlock()
	return e
}

func (m *MemoryStore) Search(query string, limit int) []MemoryEntry {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query = strings.ToLower(strings.TrimSpace(query))
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MemoryEntry, 0, limit)
	for i := len(m.items) - 1; i >= 0 && len(out) < limit; i-- {
		if query == "" || strings.Contains(strings.ToLower(m.items[i].Text), query) {
			out = append(out, m.items[i])
		}
	}
	return out
}

func (m *MemoryStore) Delete(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, e := range m.items {
		if e.ID == id {
			m.items = append(m.items[:i], m.items[i+1:]...)
			m.persistLocked()
			return true
		}
	}
	return false
}

func (m *MemoryStore) Recent(n int) []MemoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n <= 0 || n > 50 {
		n = 10
	}
	if len(m.items) <= n {
		out := make([]MemoryEntry, len(m.items))
		copy(out, m.items)
		return out
	}
	out := make([]MemoryEntry, n)
	copy(out, m.items[len(m.items)-n:])
	return out
}

func (s *Server) handleMemory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		if !s.checkRate(w, r, false) {
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		writeJSON(w, 200, s.agent.mem.Search(q, 50))
	case "POST":
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Text    string `json:"text"`
			Session string `json:"session"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		if strings.TrimSpace(req.Text) == "" {
			writeErr(w, 400, "text required")
			return
		}
		e := s.agent.mem.Add(req.Session, req.Text)
		writeJSON(w, 200, e)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleMemoryItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != "DELETE" {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/memory/")
	id = strings.TrimSuffix(strings.TrimSpace(id), "/")
	if id == "" || len(id) > 64 {
		writeErr(w, 400, "id required")
		return
	}
	if s.agent.mem.Delete(id) {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeErr(w, 404, "not found")
}
