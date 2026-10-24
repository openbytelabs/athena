package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Widget struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	Title     string            `json:"title"`
	Side      string            `json:"side"`
	Config    map[string]string `json:"config"`
	CreatedAt int64             `json:"created_at"`
}

func widgetSide(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "right", "sag", "sağ":
		return "right"
	default:
		return "left"
	}
}

var validWidgetTypes = map[string]bool{
	"system":   true,
	"weather":  true,
	"dir":      true,
	"clock":    true,
	"notes":    true,
	"calendar": true,
}

type WidgetStore struct {
	mu    sync.Mutex
	db    *sql.DB
	dir   string
	recs  map[string]*Widget
	order []string
}

func NewWidgetStore(db *sql.DB, dir string) *WidgetStore {
	s := &WidgetStore{db: db, dir: dir, recs: make(map[string]*Widget)}
	s.load()
	return s
}

func (s *WidgetStore) load() {
	rows, err := s.db.Query(`SELECT id, type, title, side, config, created_at FROM widgets ORDER BY rowid`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var w Widget
		var cfg string
		if err := rows.Scan(&w.ID, &w.Type, &w.Title, &w.Side, &cfg, &w.CreatedAt); err != nil || w.ID == "" {
			continue
		}
		w.Side = widgetSide(w.Side)
		w.Config = make(map[string]string)
		_ = json.Unmarshal([]byte(cfg), &w.Config)
		if w.Config == nil {
			w.Config = make(map[string]string)
		}
		cp := w
		s.recs[w.ID] = &cp
		s.order = append(s.order, w.ID)
	}
	if len(s.recs) == 0 {
		s.importLegacy()
	}
}

func (s *WidgetStore) importLegacy() {
	p := legacyPath(s.dir, "widgets.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var items []*Widget
	if err := json.Unmarshal(b, &items); err != nil {
		return
	}
	for _, w := range items {
		if w != nil && w.ID != "" && validWidgetTypes[w.Type] {
			w.Side = widgetSide(w.Side)
			s.recs[w.ID] = w
			s.order = append(s.order, w.ID)
		}
	}
	s.persistLocked()
}

func (s *WidgetStore) persistLocked() {
	if _, err := s.db.Exec(`DELETE FROM widgets`); err != nil {
		return
	}
	for _, id := range s.order {
		w, ok := s.recs[id]
		if !ok {
			continue
		}
		cfg, _ := json.Marshal(w.Config)
		if len(cfg) == 0 {
			cfg = []byte("{}")
		}
		_, _ = s.db.Exec(`INSERT INTO widgets (id, type, title, side, config, created_at) VALUES (?, ?, ?, ?, ?, ?)`, w.ID, w.Type, w.Title, widgetSide(w.Side), string(cfg), w.CreatedAt)
	}
}

func (s *WidgetStore) Add(wtype, title, side string, config map[string]string) (*Widget, error) {
	wtype = strings.ToLower(strings.TrimSpace(wtype))
	if !validWidgetTypes[wtype] {
		return nil, fmt.Errorf("type must be system, weather, dir, clock, notes or calendar")
	}
	title = strings.TrimSpace(truncateRunes(title, 80))
	if title == "" {
		title = map[string]string{"system": "Sistem", "weather": "Hava Durumu", "dir": "Dosyalar", "clock": "Saat", "notes": "Notlar", "calendar": "Takvim"}[wtype]
	}
	cfg := make(map[string]string)
	for k, v := range config {
		v = strings.TrimSpace(truncateRunes(v, 300))
		if v != "" {
			cfg[k] = v
		}
	}
	w := &Widget{
		ID:        fmt.Sprintf("wg_%d", time.Now().UnixNano()),
		Type:      wtype,
		Title:     title,
		Side:      widgetSide(side),
		Config:    cfg,
		CreatedAt: now(),
	}
	s.mu.Lock()
	s.recs[w.ID] = w
	s.order = append(s.order, w.ID)
	s.persistLocked()
	s.mu.Unlock()
	return w, nil
}

func (s *WidgetStore) Update(id string, title, side *string, config map[string]string) (*Widget, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.recs[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	if title != nil {
		if v := strings.TrimSpace(truncateRunes(*title, 80)); v != "" {
			w.Title = v
		}
	}
	if side != nil {
		w.Side = widgetSide(*side)
	}
	if config != nil {
		if w.Config == nil {
			w.Config = make(map[string]string)
		}
		for k, v := range config {
			v = strings.TrimSpace(truncateRunes(v, 300))
			if v == "" {
				delete(w.Config, k)
			} else {
				w.Config[k] = v
			}
		}
	}
	s.persistLocked()
	cp := *w
	return &cp, nil
}

func (s *WidgetStore) Delete(id string) bool {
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

func (s *WidgetStore) List() []*Widget {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Widget, 0, len(s.order))
	for _, id := range s.order {
		if w, ok := s.recs[id]; ok {
			cp := *w
			out = append(out, &cp)
		}
	}
	return out
}

func (s *Server) handleWidgets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.agent.wid.List())
	case "POST":
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Type   string            `json:"type"`
			Title  string            `json:"title"`
			Side   string            `json:"side"`
			Config map[string]string `json:"config"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		wg, err := s.agent.wid.Add(req.Type, req.Title, req.Side, req.Config)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		s.log.Info("widget added", "id", wg.ID, "type", wg.Type, "side", wg.Side)
		writeJSON(w, 200, wg)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleWidgetItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/widgets/")), "/")
	if id == "" || len(id) > 64 {
		writeErr(w, 400, "id required")
		return
	}
	switch r.Method {
	case http.MethodDelete:
		if !s.checkRate(w, r, false) {
			return
		}
		if s.agent.wid.Delete(id) {
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		writeErr(w, 404, "not found")
	case http.MethodPut:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Title  *string           `json:"title"`
			Side   *string           `json:"side"`
			Config map[string]string `json:"config"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		wg, err := s.agent.wid.Update(id, req.Title, req.Side, req.Config)
		if err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		writeJSON(w, 200, wg)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleWeather(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	if latS, lonS := strings.TrimSpace(r.URL.Query().Get("lat")), strings.TrimSpace(r.URL.Query().Get("lon")); latS != "" && lonS != "" {
		lat, err1 := strconv.ParseFloat(latS, 64)
		lon, err2 := strconv.ParseFloat(lonS, 64)
		if err1 != nil || err2 != nil {
			writeErr(w, 400, "invalid coordinates")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		text, err := GetWeatherCoords(ctx, lat, lon)
		if err != nil {
			writeErr(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"city": "", "text": text, "lat": latS, "lon": lonS})
		return
	}
	city := strings.TrimSpace(truncateRunes(r.URL.Query().Get("city"), 80))
	if city == "" {
		writeErr(w, 400, "city required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	text, err := GetWeather(ctx, city)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"city": city, "text": text})
}

func (s *Server) handleDir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	out, err := ListDir(path)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": path, "listing": out})
}
