package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const taskChatSystem = "Sen Athena'sin. Kullaniciya sesli olarak okunacak tek bir durum bilgilendirmesi uret. En fazla iki cumle kullan. Kullanicinin yazdigi gorev komutunu harfi harfine okuma; isterseki bilgilendirme yap. Markdown, liste, emoji veya kod blogu kullanma. Sadece konusulacak metni yaz."

type Task struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	ClientID  string `json:"client_id,omitempty"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Message   string `json:"message"`
	At        int64  `json:"at"`
	Repeat    string `json:"repeat"`
	Model     string `json:"model,omitempty"`
	State     string `json:"state"`
	LastError string `json:"last_error,omitempty"`
	CallID    string `json:"call_id,omitempty"`
	FiredAt   int64  `json:"fired_at,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

func (s *Store) AddTask(t *Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Tasks == nil {
		s.state.Tasks = map[string]*Task{}
	}
	s.state.Tasks[t.ID] = t
	s.dirty = true
}

func (s *Store) GetTask(id string) *Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.state.Tasks[id]
	if !ok {
		return nil
	}
	cp := *t
	return &cp
}

func (s *Store) SaveTask(t *Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.state.Tasks[t.ID]; !ok {
		return
	}
	t.UpdatedAt = nowUnix()
	s.state.Tasks[t.ID] = t
	s.dirty = true
}

func (s *Store) ListTasksForUser(userID string) []*Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Task, 0, len(s.state.Tasks))
	for _, t := range s.state.Tasks {
		if t.UserID != userID {
			continue
		}
		cp := *t
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At == out[j].At {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].At < out[j].At
	})
	return out
}

func (s *Store) DueTasks(now int64) []*Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*Task{}
	for _, t := range s.state.Tasks {
		if t.State != "pending" || t.At > now {
			continue
		}
		cp := *t
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

var (
	taskRelativeRe   = regexp.MustCompile(`(\d+)\s*(saniye|sn|dakika|dk|saat|gun|day|hour|minute|second)`)
	taskClockRe      = regexp.MustCompile(`(\d{1,2})[:.](\d{2})`)
	taskHourRe       = regexp.MustCompile(`saat\s*(\d{1,2})`)
	taskClockSuffix  = regexp.MustCompile(`(\d{1,2})\s*'?\s*(de|da|te|ta)\b`)
	taskPartHourRe   = regexp.MustCompile(`(?:sabah|aksam|oglen|ogle|gece)\s*(\d{1,2})`)
	taskBareHourRe   = regexp.MustCompile(`(?:^|\s)(\d{1,2})(?:\s|$)`)
	taskTomorrowRe   = regexp.MustCompile(`yar[iı]n`)
	taskFillerRe     = regexp.MustCompile(`(?i)\b(yarın|yarin|bugün|bugun|saat|sonra|bana|beni|lütfen|lutfen|bunu|şunu|sunu|hatırlat|hatirlat|alarm|kurmak|kur|için|icin|diye)\b`)
	taskClockTextRe  = regexp.MustCompile(`(?i)\d{1,2}\s*'?\s*(de|da|te|ta)\b`)
	taskClockColonRe = regexp.MustCompile(`(?i)\d{1,2}[:.]\d{2}`)
	taskDurationRe   = regexp.MustCompile(`(?i)\d+\s*(saniye|sn|dakika|dk|saat|gün|gun)`)
)

func normTaskText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"ı", "i",
		"ş", "s",
		"ğ", "g",
		"ü", "u",
		"ö", "o",
		"ç", "c",
	)
	return replacer.Replace(s)
}

func taskRelativeSeconds(norm string) int64 {
	m := taskRelativeRe.FindStringSubmatch(norm)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0
	}
	switch {
	case strings.HasPrefix(m[2], "saniye"), m[2] == "sn", m[2] == "second":
		return int64(n)
	case strings.HasPrefix(m[2], "dakika"), m[2] == "dk", m[2] == "minute":
		return int64(n) * 60
	case strings.HasPrefix(m[2], "saat"), m[2] == "hour":
		return int64(n) * 3600
	default:
		return int64(n) * 86400
	}
}

func parseTaskMoment(input string, now time.Time) (time.Time, bool) {
	norm := normTaskText(input)
	if secs := taskRelativeSeconds(norm); secs > 0 {
		return now.Add(time.Duration(secs) * time.Second), true
	}
	tomorrow := taskTomorrowRe.MatchString(norm)
	part := taskPartOfDay(norm)
	hour := -1
	minute := 0
	switch {
	case taskClockRe.MatchString(norm):
		m := taskClockRe.FindStringSubmatch(norm)
		hour, _ = strconv.Atoi(m[1])
		minute, _ = strconv.Atoi(m[2])
	case taskHourRe.MatchString(norm):
		m := taskHourRe.FindStringSubmatch(norm)
		hour, _ = strconv.Atoi(m[1])
	case taskClockSuffix.MatchString(norm):
		m := taskClockSuffix.FindStringSubmatch(norm)
		hour, _ = strconv.Atoi(m[1])
	case part != "" && taskPartHourRe.MatchString(norm):
		m := taskPartHourRe.FindStringSubmatch(norm)
		hour, _ = strconv.Atoi(m[1])
	case (part != "" || tomorrow) && taskBareHourRe.MatchString(norm):
		m := taskBareHourRe.FindStringSubmatch(norm)
		hour, _ = strconv.Atoi(m[1])
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return time.Time{}, false
	}
	hour = taskAdjustHour(hour, part)
	return taskDayMoment(now, hour, minute, tomorrow), true
}

func taskPartOfDay(norm string) string {
	for _, part := range []string{"sabah", "aksam", "oglen", "ogle", "gece"} {
		if strings.Contains(norm, part) {
			return part
		}
	}
	return ""
}

func taskAdjustHour(hour int, part string) int {
	switch part {
	case "aksam", "oglen", "ogle", "gece":
		if hour < 12 {
			return hour + 12
		}
	}
	return hour
}

func taskDayMoment(now time.Time, hour, minute int, tomorrow bool) time.Time {
	moment := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if tomorrow || !moment.After(now) {
		moment = moment.AddDate(0, 0, 1)
	}
	return moment
}

func taskRequestWanted(norm string) bool {
	hasWhen := strings.Contains(norm, "sonra") || strings.Contains(norm, "saat") ||
		strings.Contains(norm, "yarin") || taskClockRe.MatchString(norm) ||
		taskClockSuffix.MatchString(norm) || taskPartOfDay(norm) != ""
	if !hasWhen {
		return false
	}
	call := strings.Contains(norm, "ara") || strings.Contains(norm, "arar misin") ||
		strings.Contains(norm, "arayabilir") || strings.Contains(norm, "telefon") ||
		strings.Contains(norm, "call me") || strings.Contains(norm, "ring")
	inform := strings.Contains(norm, "bilgilendir") || strings.Contains(norm, "hatirlat") ||
		strings.Contains(norm, "rapor") || strings.Contains(norm, "durum") ||
		strings.Contains(norm, "goster") || strings.Contains(norm, "soyle") ||
		strings.Contains(norm, "kontrol") || strings.Contains(norm, "bakiye") ||
		strings.Contains(norm, "hava durumu")
	return call || inform
}

func taskName(message string) string {
	name := taskFillerRe.ReplaceAllString(message, " ")
	name = taskClockTextRe.ReplaceAllString(name, " ")
	name = taskClockColonRe.ReplaceAllString(name, " ")
	name = taskDurationRe.ReplaceAllString(name, " ")
	name = strings.Join(strings.Fields(name), " ")
	name = strings.Trim(name, " .,!?:;'\"")
	if name == "" {
		return "Hatırlatma"
	}
	if runes := []rune(name); len(runes) > 0 {
		name = strings.ToUpper(string(runes[0])) + string(runes[1:])
		if len(runes) > 60 {
			name = string([]rune(name)[:60])
		}
	}
	return name
}

func (a *App) buildTask(user *User, clientID, message, timeText string, at, delaySeconds int64, repeat, model string) (*Task, error) {
	message = cleanText(message, 600)
	if message == "" {
		return nil, errors.New("message required")
	}
	kind := "call"
	repeat = strings.ToLower(strings.TrimSpace(repeat))
	if repeat != "daily" && repeat != "weekly" {
		repeat = "once"
	}
	moment := time.Time{}
	switch {
	case at > 0:
		moment = time.Unix(at, 0)
	case delaySeconds > 0:
		moment = time.Now().Add(time.Duration(delaySeconds) * time.Second)
	default:
		parsed, ok := parseTaskMoment(timeText, time.Now())
		if !ok {
			parsed, ok = parseTaskMoment(message, time.Now())
			if !ok {
				return nil, errors.New("schedule time required")
			}
		}
		moment = parsed
	}
	if moment.Unix() <= nowUnix() {
		return nil, errors.New("schedule time must be in the future")
	}
	task := &Task{
		ID:        newID("task_", 12),
		UserID:    user.ID,
		ClientID:  cleanText(clientID, 96),
		Kind:      kind,
		Name:      taskName(message),
		Message:   message,
		At:        moment.Unix(),
		Repeat:    repeat,
		Model:     cleanText(model, 120),
		State:     "pending",
		CreatedAt: nowUnix(),
		UpdatedAt: nowUnix(),
	}
	a.store.AddTask(task)
	return task, nil
}

func (a *App) handleTasks(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "calls")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		list := a.store.ListTasksForUser(user.ID)
		writeJSON(w, http.StatusOK, map[string]any{"tasks": list, "count": len(list)})
	case http.MethodPost:
		if ok, wait := a.auth.limiter.allow("tasks|"+user.ID, 60); !ok {
			w.Header().Set("Retry-After", intString(wait))
			writeErr(w, http.StatusTooManyRequests, "task rate limit exceeded")
			return
		}
		var req struct {
			Message      string `json:"message"`
			Time         string `json:"time"`
			At           int64  `json:"at"`
			DelaySeconds int64  `json:"delay_seconds"`
			Repeat       string `json:"repeat"`
			Model        string `json:"model"`
			Kind         string `json:"kind"`
			Name         string `json:"name"`
		}
		if !decodeJSON(w, r, 16<<10, &req, true) {
			return
		}
		task, err := a.buildTask(user, client.ID, req.Message, req.Time, req.At, req.DelaySeconds, req.Repeat, req.Model)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if name := cleanText(req.Name, 80); name != "" {
			task.Name = name
			a.store.SaveTask(task)
		}
		a.log.Info("task scheduled", "task_id", task.ID, "user", user.ID, "at", task.At)
		writeJSON(w, http.StatusCreated, map[string]any{"task": task})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleTaskItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.auth.RequireClient(w, r, "calls"); !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "task id required")
		return
	}
	task := a.store.GetTask(id)
	if task == nil || task.UserID != user.ID {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	switch r.Method {
	case http.MethodDelete:
		task.State = "cancelled"
		task.UpdatedAt = nowUnix()
		a.store.SaveTask(task)
		a.log.Info("task cancelled", "task_id", task.ID, "user", user.ID)
		writeJSON(w, http.StatusOK, map[string]any{"task": task})
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"task": task})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) startTaskScheduler() {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			a.runDueTasks()
		}
	}()
}

func (a *App) runDueTasks() {
	for _, task := range a.store.DueTasks(nowUnix()) {
		a.fireTask(task)
	}
}

func (a *App) fireTask(task *Task) {
	user := a.store.GetUser(task.UserID)
	if user == nil {
		task.State = "failed"
		task.LastError = "user not found"
		a.store.SaveTask(task)
		return
	}
	text := a.resolveTaskText(task, user)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	call, err := a.createAthenaCall(ctx, task.UserID, text, "schedule", task.ID)
	if err != nil {
		task.State = "failed"
		task.LastError = cleanText(err.Error(), 200)
		a.store.SaveTask(task)
		a.log.Error("task call failed", "task_id", task.ID, "err", err)
		return
	}
	task.CallID = call.ID
	task.FiredAt = nowUnix()
	task.LastError = ""
	if task.Repeat == "daily" {
		task.At = task.At + 86400
		a.store.SaveTask(task)
		a.log.Info("task repeated", "task_id", task.ID, "next", task.At)
		return
	}
	if task.Repeat == "weekly" {
		task.At = task.At + 604800
		a.store.SaveTask(task)
		a.log.Info("task repeated", "task_id", task.ID, "next", task.At)
		return
	}
	task.State = "done"
	a.store.SaveTask(task)
	a.log.Info("task fired", "task_id", task.ID, "call_id", call.ID)
}

func (a *App) resolveTaskText(task *Task, user *User) string {
	prompt := strings.TrimSpace(task.Message)
	if prompt == "" {
		prompt = "Kullaniciya kisa bir durum bilgilendirmesi yap."
	}
	instruction := "Kullanici sana su gorevi verdi: \"" + prompt + "\". Bu gorev metnini harfi harfine tekrarlama; gorevi yerine getirmek icin gerekiyorsa guncel bilgiye bak ve sesli okunmaya uygun, en fazla iki cumlelik dogal bir bilgilendirme uret."
	provider := a.chatProviderFor(user, task.Model)
	payload := map[string]any{
		"message":           instruction,
		"session":           "task-" + task.ID,
		"model":             cleanText(task.Model, 120),
		"user_id":           user.ID,
		"client_id":         task.ClientID,
		"suppress_schedule": true,
	}
	if provider != nil {
		payload["provider"] = a.chatProviderPayload(provider)
		payload["account_provider"] = provider.ID
	}
	rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer rcancel()
	if result, err := a.router.routeAndExecute(rctx, RouteRequest{Service: "chat"}, payload, user.ID, task.ClientID); err == nil && result != nil {
		if out, ok := result.Result.(map[string]any); ok {
			if reply, ok := out["reply"].(string); ok && strings.TrimSpace(reply) != "" {
				return cleanText(reply, 500)
			}
		}
	}
	if provider != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if reply, err := a.directChatWith(ctx, provider, taskChatSystem, instruction); err == nil && strings.TrimSpace(reply) != "" {
			return cleanText(reply, 500)
		} else if err != nil {
			a.log.Warn("task direct chat failed", "task_id", task.ID, "err", err)
		}
	}
	return "Hatırlatman için aradım. " + cleanText(prompt, 240)
}

func taskConfirmationText(task *Task) string {
	moment := time.Unix(task.At, 0)
	switch task.Repeat {
	case "daily":
		return fmt.Sprintf("Tamam, her gün %s'de seni arayacağım.", moment.Format("15:04"))
	case "weekly":
		return fmt.Sprintf("Tamam, her hafta %s'de seni arayacağım.", moment.Format("15:04"))
	default:
		return fmt.Sprintf("Tamam, %s'de seni arayacağım.", moment.Format("15:04"))
	}
}
