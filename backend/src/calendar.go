package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type CalEvent struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Note      string `json:"note,omitempty"`
	At        int64  `json:"at"`
	Channel   string `json:"channel,omitempty"`
	Done      bool   `json:"done"`
	CreatedAt int64  `json:"created_at"`
}

type CalendarStore struct {
	mu   sync.Mutex
	db   *sql.DB
	dir  string
	recs map[string]*CalEvent
}

func NewCalendarStore(db *sql.DB, dir string) *CalendarStore {
	s := &CalendarStore{db: db, dir: dir, recs: make(map[string]*CalEvent)}
	s.load()
	return s
}

func (s *CalendarStore) load() {
	rows, err := s.db.Query(`SELECT id, title, note, at, channel, done, created_at FROM events`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var e CalEvent
		var done int
		if err := rows.Scan(&e.ID, &e.Title, &e.Note, &e.At, &e.Channel, &done, &e.CreatedAt); err != nil || e.ID == "" {
			continue
		}
		e.Done = done != 0
		cp := e
		s.recs[e.ID] = &cp
	}
	if len(s.recs) == 0 {
		s.importLegacy()
	}
}

func (s *CalendarStore) importLegacy() {
	p := legacyPath(s.dir, "calendar.json")
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var recs map[string]*CalEvent
	if err := json.Unmarshal(b, &recs); err != nil {
		return
	}
	for id, e := range recs {
		if e != nil && e.Title != "" {
			s.recs[id] = e
		}
	}
	s.persistLocked()
}

func (s *CalendarStore) persistLocked() {
	if _, err := s.db.Exec(`DELETE FROM events`); err != nil {
		return
	}
	for id, e := range s.recs {
		done := 0
		if e.Done {
			done = 1
		}
		_, _ = s.db.Exec(`INSERT INTO events (id, title, note, at, channel, done, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, e.Title, e.Note, e.At, e.Channel, done, e.CreatedAt)
	}
}

func normalizeChannel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "telegram", "tg":
		return "telegram"
	case "slack":
		return "slack"
	case "discord", "dc":
		return "discord"
	case "none", "yok", "sessiz":
		return "none"
	default:
		return "both"
	}
}

func (s *CalendarStore) Add(title, note string, at int64, channel string) (*CalEvent, error) {
	title = strings.TrimSpace(truncateRunes(title, 200))
	if title == "" {
		return nil, fmt.Errorf("title required")
	}
	if at <= time.Now().Unix() {
		return nil, fmt.Errorf("time must be in the future")
	}
	e := &CalEvent{
		ID:        fmt.Sprintf("ev_%d", time.Now().UnixNano()),
		Title:     title,
		Note:      strings.TrimSpace(truncateRunes(note, 500)),
		At:        at,
		Channel:   normalizeChannel(channel),
		CreatedAt: now(),
	}
	s.mu.Lock()
	if len(s.recs) >= 1000 {
		s.mu.Unlock()
		return nil, fmt.Errorf("calendar full")
	}
	s.recs[e.ID] = e
	s.persistLocked()
	s.mu.Unlock()
	return e, nil
}

func (s *CalendarStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.recs[id]; !ok {
		return false
	}
	delete(s.recs, id)
	s.persistLocked()
	return true
}

func (s *CalendarStore) Upcoming(limit int) []*CalEvent {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	cutoff := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*CalEvent, 0, len(s.recs))
	for _, e := range s.recs {
		if !e.Done && e.At >= cutoff-3600 {
			cp := *e
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (s *CalendarStore) Due() []*CalEvent {
	nowTs := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*CalEvent
	for _, e := range s.recs {
		if !e.Done && e.At <= nowTs {
			cp := *e
			out = append(out, &cp)
		}
	}
	return out
}

func (s *CalendarStore) MarkDone(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.recs[id]; ok {
		e.Done = true
		s.persistLocked()
	}
}

func (s *CalendarStore) Prune() {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := time.Now().Add(-30 * 24 * time.Hour).Unix()
	changed := false
	for id, e := range s.recs {
		if e.Done && e.At < cutoff {
			delete(s.recs, id)
			changed = true
		}
	}
	if changed {
		s.persistLocked()
	}
}

var hmRe = regexp.MustCompile(`(\d{1,2})[:.](\d{2})`)
var saatRe = regexp.MustCompile(`saat\s*(\d{1,2})\b`)
var dateRe = regexp.MustCompile(`(\d{1,2})[./-](\d{1,2})(?:[./-](\d{2,4}))?`)
var isoRe = regexp.MustCompile(`(\d{4})-(\d{1,2})-(\d{1,2})`)
var relRe = regexp.MustCompile(`(\d+)\s*(saniye|sn|second|dakika|dk|minute|saat|hour|gun|gün|day)`)

func relSeconds(n int, unit string) int64 {
	switch unit {
	case "saniye", "sn", "second":
		return int64(n)
	case "dakika", "dk", "minute":
		return int64(n) * 60
	case "saat", "hour":
		return int64(n) * 3600
	default:
		return int64(n) * 86400
	}
}

func findTimeAfter(s string, from int) (int, int, bool) {
	if from < 0 || from > len(s) {
		from = 0
	}
	m := hmRe.FindStringSubmatch(s[from:])
	if m == nil {
		return 9, 0, false
	}
	hh, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if hh > 23 || mi > 59 {
		return 9, 0, false
	}
	return hh, mi, true
}

func parseReminderTime(input string, now time.Time) (time.Time, error) {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if m := relRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n <= 0 || n > 100000 {
			return time.Time{}, fmt.Errorf("invalid amount")
		}
		return now.Add(time.Duration(relSeconds(n, m[2])) * time.Second), nil
	}
	loc := now.Location()
	y, mo, d := now.Date()
	if m := isoRe.FindStringSubmatch(s); m != nil {
		yy, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		dd, _ := strconv.Atoi(m[3])
		hh, mi, _ := findTimeAfter(s, isoRe.FindStringIndex(s)[1])
		t := time.Date(yy, time.Month(mm), dd, hh, mi, 0, 0, loc)
		if mm < 1 || mm > 12 || dd < 1 || dd > 31 || hh > 23 || mi > 59 {
			return time.Time{}, fmt.Errorf("invalid date")
		}
		return t, nil
	}
	if m := dateRe.FindStringSubmatch(s); m != nil {
		dd, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		yy := y
		if m[3] != "" {
			yy, _ = strconv.Atoi(m[3])
			if yy < 100 {
				yy += 2000
			}
		} else if mm < int(mo) || (mm == int(mo) && dd < d) {
			yy++
		}
		hh, mi, _ := findTimeAfter(s, dateRe.FindStringIndex(s)[1])
		if mm < 1 || mm > 12 || dd < 1 || dd > 31 || hh > 23 || mi > 59 {
			return time.Time{}, fmt.Errorf("invalid date")
		}
		return time.Date(yy, time.Month(mm), dd, hh, mi, 0, 0, loc), nil
	}
	if m := hmRe.FindStringSubmatch(s); m != nil {
		hh, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		if hh > 23 || mi > 59 {
			return time.Time{}, fmt.Errorf("invalid time")
		}
		t := time.Date(y, mo, d, hh, mi, 0, 0, loc)
		if !t.After(now) {
			t = t.Add(24 * time.Hour)
		}
		if strings.Contains(s, "yarın") || strings.Contains(s, "yarin") {
			t = time.Date(y, mo, d, hh, mi, 0, 0, loc).Add(24 * time.Hour)
			if !t.After(now) {
				t = t.Add(24 * time.Hour)
			}
		}
		return t, nil
	}
	if m := saatRe.FindStringSubmatch(s); m != nil {
		hh, _ := strconv.Atoi(m[1])
		if hh > 23 {
			return time.Time{}, fmt.Errorf("invalid time")
		}
		t := time.Date(y, mo, d, hh, 0, 0, 0, loc)
		if !t.After(now) {
			t = t.Add(24 * time.Hour)
		}
		if strings.Contains(s, "yarın") || strings.Contains(s, "yarin") {
			t = time.Date(y, mo, d, hh, 0, 0, 0, loc).Add(24 * time.Hour)
			if !t.After(now) {
				t = t.Add(24 * time.Hour)
			}
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("time not understood")
}

func (a *Agent) deliver(channel, text string) {
	text = strings.TrimSpace(truncateRunes(text, 2000))
	if text == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	switch normalizeChannel(channel) {
	case "none":
		return
	case "telegram":
		if a.cfg.TelegramBotToken == "" || a.cfg.TelegramChatID == "" {
			a.log.Warn("deliver skipped, telegram not configured")
			return
		}
		if err := SendTelegramMessage(ctx, a.cfg.TelegramBotToken, a.cfg.TelegramChatID, text); err != nil {
			a.log.Error("deliver telegram failed", "err", err)
		}
	case "slack":
		if a.cfg.SlackBotToken == "" || a.cfg.SlackChannelID == "" {
			a.log.Warn("deliver skipped, slack not configured")
			return
		}
		if err := SendSlackMessage(ctx, a.cfg.SlackBotToken, a.cfg.SlackChannelID, text); err != nil {
			a.log.Error("deliver slack failed", "err", err)
		}
	case "discord":
		if a.cfg.DiscordWebhook == "" {
			a.log.Warn("deliver skipped, discord not configured")
			return
		}
		if err := SendDiscordMessage(ctx, a.cfg.DiscordWebhook, text); err != nil {
			a.log.Error("deliver discord failed", "err", err)
		}
	default:
		sent := false
		if a.cfg.TelegramBotToken != "" && a.cfg.TelegramChatID != "" {
			if err := SendTelegramMessage(ctx, a.cfg.TelegramBotToken, a.cfg.TelegramChatID, text); err != nil {
				a.log.Error("deliver telegram failed", "err", err)
			} else {
				sent = true
			}
		}
		if a.cfg.SlackBotToken != "" && a.cfg.SlackChannelID != "" {
			if err := SendSlackMessage(ctx, a.cfg.SlackBotToken, a.cfg.SlackChannelID, text); err != nil {
				a.log.Error("deliver slack failed", "err", err)
			} else {
				sent = true
			}
		}
		if !sent {
			a.log.Warn("deliver skipped, no channel configured")
		}
	}
}

func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.agent.cal.Upcoming(200))
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Title   string `json:"title"`
			Note    string `json:"note"`
			At      int64  `json:"at"`
			When    string `json:"when"`
			Channel string `json:"channel"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		at := req.At
		if at <= 0 && strings.TrimSpace(req.When) != "" {
			t, err := parseReminderTime(req.When, time.Now())
			if err != nil {
				writeErr(w, 400, "zaman anlasilmadi: "+err.Error())
				return
			}
			at = t.Unix()
		}
		e, err := s.agent.cal.Add(req.Title, req.Note, at, req.Channel)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		s.log.Info("calendar added", "id", e.ID, "at", e.At)
		writeJSON(w, 200, e)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleCalendarItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	id := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/calendar/")), "/")
	if id == "" || len(id) > 64 {
		writeErr(w, 400, "id required")
		return
	}
	if s.agent.cal.Delete(id) {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	writeErr(w, 404, "not found")
}
