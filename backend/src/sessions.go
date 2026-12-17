package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type sessionRec struct {
	Messages []ChatMessage `json:"messages"`
	Updated  int64         `json:"updated"`
	Folder   string        `json:"folder,omitempty"`
}

type SessionInfo struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updated_at"`
	Count     int    `json:"count"`
	Folder    string `json:"folder,omitempty"`
}

type Folder struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
}

type FolderStore struct {
	mu    sync.Mutex
	db    *sql.DB
	dir   string
	recs  map[string]*Folder
	order []string
}

func NewFolderStore(db *sql.DB, dir string) *FolderStore {
	s := &FolderStore{db: db, dir: dir, recs: make(map[string]*Folder)}
	s.load()
	return s
}

func (s *FolderStore) load() {
	rows, err := s.db.Query(`SELECT id, name, created_at FROM folders ORDER BY rowid`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.CreatedAt); err != nil || f.ID == "" {
			continue
		}
		cp := f
		s.recs[f.ID] = &cp
		s.order = append(s.order, f.ID)
	}
	if len(s.recs) == 0 {
		s.importLegacy()
	}
}

func (s *FolderStore) importLegacy() {
	p := legacyPath(s.dir, "folders.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var items []*Folder
	if err := json.Unmarshal(b, &items); err != nil {
		return
	}
	for _, f := range items {
		if f != nil && f.ID != "" {
			s.recs[f.ID] = f
			s.order = append(s.order, f.ID)
		}
	}
	s.persistLocked()
}

func (s *FolderStore) persistLocked() {
	if _, err := s.db.Exec(`DELETE FROM folders`); err != nil {
		return
	}
	for _, id := range s.order {
		f, ok := s.recs[id]
		if !ok {
			continue
		}
		_, _ = s.db.Exec(`INSERT INTO folders (id, name, created_at) VALUES (?, ?, ?)`, f.ID, f.Name, f.CreatedAt)
	}
}

func (s *FolderStore) Add(name string) (*Folder, error) {
	name = strings.TrimSpace(truncateRunes(name, 60))
	if name == "" {
		return nil, fmt.Errorf("name required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.recs) >= 100 {
		return nil, fmt.Errorf("folder limit reached")
	}
	f := &Folder{ID: fmt.Sprintf("fg_%d", time.Now().UnixNano()), Name: name, CreatedAt: now()}
	s.recs[f.ID] = f
	s.order = append(s.order, f.ID)
	s.persistLocked()
	cp := *f
	return &cp, nil
}

func (s *FolderStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recs[id]; !ok {
		return false
	}
	delete(s.recs, id)
	kept := s.order[:0]
	for _, k := range s.order {
		if k != id {
			kept = append(kept, k)
		}
	}
	s.order = kept
	s.persistLocked()
	return true
}

func (s *FolderStore) List() []*Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Folder, 0, len(s.order))
	for _, id := range s.order {
		if f, ok := s.recs[id]; ok {
			cp := *f
			out = append(out, &cp)
		}
	}
	return out
}

func (s *FolderStore) Exists(id string) bool {
	if id == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.recs[id]
	return ok
}

type SessionStore struct {
	mu      sync.Mutex
	db      *sql.DB
	dir     string
	recs    map[string]*sessionRec
	Folders *FolderStore
}

func NewSessionStore(db *sql.DB, dir string) *SessionStore {
	s := &SessionStore{db: db, dir: dir, recs: make(map[string]*sessionRec)}
	s.load()
	return s
}

func (s *SessionStore) load() {
	rows, err := s.db.Query(`SELECT id, messages, updated, folder FROM sessions`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, msgs, folder string
		var updated int64
		if err := rows.Scan(&id, &msgs, &updated, &folder); err != nil {
			continue
		}
		var list []ChatMessage
		if err := json.Unmarshal([]byte(msgs), &list); err != nil || len(list) == 0 {
			continue
		}
		s.recs[id] = &sessionRec{Messages: list, Updated: updated, Folder: folder}
	}
	if len(s.recs) == 0 {
		s.importLegacy()
	}
}

func (s *SessionStore) importLegacy() {
	p := legacyPath(s.dir, "sessions.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var recs map[string]*sessionRec
	if err := json.Unmarshal(b, &recs); err != nil {
		return
	}
	for id, r := range recs {
		if r != nil && len(r.Messages) > 0 {
			s.recs[id] = r
		}
	}
	s.persistLocked()
}

func (s *SessionStore) persistLocked() {
	if _, err := s.db.Exec(`DELETE FROM sessions`); err != nil {
		return
	}
	for id, r := range s.recs {
		b, err := json.Marshal(r.Messages)
		if err != nil {
			continue
		}
		_, _ = s.db.Exec(`INSERT INTO sessions (id, messages, updated, folder) VALUES (?, ?, ?, ?)`, id, string(b), r.Updated, r.Folder)
	}
}

func sessionTitle(msgs []ChatMessage) string {
	for _, m := range msgs {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			t := strings.TrimSpace(truncateRunes(m.Content, 48))
			return strings.Join(strings.Fields(t), " ")
		}
	}
	return "Sohbet"
}

func (s *SessionStore) Load(id string) []ChatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.recs[id]
	if !ok {
		return nil
	}
	out := make([]ChatMessage, len(r.Messages))
	copy(out, r.Messages)
	return out
}

func (s *SessionStore) Save(id string, msgs []ChatMessage) {
	if len(msgs) > 60 {
		msgs = msgs[len(msgs)-60:]
	}
	cp := make([]ChatMessage, len(msgs))
	copy(cp, msgs)
	s.mu.Lock()
	folder := ""
	if r, ok := s.recs[id]; ok {
		folder = r.Folder
	}
	s.recs[id] = &sessionRec{Messages: cp, Updated: now(), Folder: folder}
	for len(s.recs) > 200 {
		oldest := ""
		var oldestAt int64
		first := true
		for k, r := range s.recs {
			if first || r.Updated < oldestAt {
				oldest, oldestAt, first = k, r.Updated, false
			}
		}
		if oldest == "" {
			break
		}
		delete(s.recs, oldest)
	}
	s.persistLocked()
	s.mu.Unlock()
}

func (s *SessionStore) SetFolder(id, folder string) bool {
	folder = strings.TrimSpace(folder)
	if folder != "" {
		if s.Folders == nil || !s.Folders.Exists(folder) {
			return false
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.recs[id]
	if !ok {
		return false
	}
	r.Folder = folder
	r.Updated = now()
	s.persistLocked()
	return true
}

func (s *SessionStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recs[id]; !ok {
		return false
	}
	delete(s.recs, id)
	s.persistLocked()
	return true
}

func (s *SessionStore) UnassignFolder(folder string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, r := range s.recs {
		if r.Folder == folder {
			r.Folder = ""
			changed = true
		}
	}
	if changed {
		s.persistLocked()
	}
}

func (s *SessionStore) List() []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SessionInfo, 0, len(s.recs))
	for id, r := range s.recs {
		out = append(out, SessionInfo{
			ID:        id,
			Title:     sessionTitle(r.Messages),
			UpdatedAt: r.Updated,
			Count:     len(r.Messages),
			Folder:    r.Folder,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	writeJSON(w, 200, s.agent.sess.List())
}

func (s *Server) handleSessionItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/sessions/")), "/")
	if !validID(id) {
		writeErr(w, 400, "id required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		msgs := s.agent.sess.Load(id)
		if msgs == nil {
			writeJSON(w, 200, map[string]any{"id": id, "messages": []ChatMessage{}})
			return
		}
		writeJSON(w, 200, map[string]any{"id": id, "messages": msgs})
	case http.MethodDelete:
		if !s.checkRate(w, r, false) {
			return
		}
		if s.agent.sess.Delete(id) {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		writeErr(w, 404, "not found")
	case http.MethodPut:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Folder string `json:"folder"`
		}
		if !decodeJSON(w, r, 2<<10, &req) {
			return
		}
		if !s.agent.sess.SetFolder(id, req.Folder) {
			writeErr(w, 404, "not found")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleFolders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.agent.sess.Folders.List())
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if !decodeJSON(w, r, 2<<10, &req) {
			return
		}
		f, err := s.agent.sess.Folders.Add(req.Name)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		s.log.Info("folder added", "id", f.ID, "name", f.Name)
		writeJSON(w, 200, f)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleFolderItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/folders/")), "/")
	if !validID(id) {
		writeErr(w, 400, "id required")
		return
	}
	if s.agent.sess.Folders.Delete(id) {
		s.agent.sess.UnassignFolder(id)
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeErr(w, 404, "not found")
}
