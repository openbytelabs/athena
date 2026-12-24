package main

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type claimAttempts struct {
	count int
	start time.Time
}

type claimLimiter struct {
	mu    sync.Mutex
	fails map[string]*claimAttempts
}

func newClaimLimiter() *claimLimiter {
	return &claimLimiter{fails: map[string]*claimAttempts{}}
}

func (l *claimLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.fails[ip]
	if a == nil {
		return false
	}
	if time.Since(a.start) > 10*time.Minute {
		delete(l.fails, ip)
		return false
	}
	return a.count >= 60
}

func (l *claimLimiter) miss(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.fails[ip]
	if a == nil || time.Since(a.start) > 10*time.Minute {
		l.fails[ip] = &claimAttempts{count: 1, start: time.Now()}
		return
	}
	a.count++
}

func (l *claimLimiter) clear(ip string) {
	l.mu.Lock()
	delete(l.fails, ip)
	l.mu.Unlock()
}

var allowedActions = map[string]bool{
	"open_app": true, "open_url": true, "close_app": true, "mouse": true, "click": true, "scroll": true,
	"type": true, "key": true, "terminal": true, "spotify": true, "volume": true,
	"mute": true, "shutdown": true, "reboot": true, "sleep": true, "screen": true,
	"location": true, "audio_play": true, "audio_listen": true, "audio_stop": true,
	"apps": true, "screen_start": true, "screen_stop": true, "status": true, "power": true,
	"sysinfo": true, "message_send": true, "bridge_creds": true,
	"fs_list": true, "fs_export": true, "fs_delete": true, "fs_import": true,
}

type deviceView struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	OS           string    `json:"os"`
	TailscaleIP  string    `json:"tailscale_ip"`
	Online       bool      `json:"online"`
	Paired       bool      `json:"paired"`
	LastSeen     time.Time `json:"last_seen"`
	E2EPub       string    `json:"e2e_pub,omitempty"`
	MobileE2EPub string    `json:"mobile_e2e_pub,omitempty"`
}

func view(d *Device) deviceView {
	return deviceView{ID: d.ID, Name: d.Name, OS: d.OS, TailscaleIP: d.TailscaleIP, Online: d.Online, Paired: d.Paired, LastSeen: d.LastSeen, E2EPub: d.E2EPub, MobileE2EPub: d.MobileE2EPub}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, "invalid body")
		return false
	}
	return true
}

func bearer(r *http.Request) string {
	return strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
		OS   string `json:"os"`
		IP   string `json:"ip"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ip := net.ParseIP(strings.TrimSpace(in.IP))
	if ip == nil {
		writeErr(w, 400, "invalid tailscale ip")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Caracas Device"
	}
	osName := strings.ToLower(strings.TrimSpace(in.OS))
	if osName == "" {
		osName = "unknown"
	}
	now := time.Now().UTC()
	token := newID() + newID()
	existing := s.store.ByIP(ip.String())
	var dev *Device
	if existing != nil {
		dev = s.store.Mutate(existing.ID, func(d *Device) {
			if d.Name == "" {
				d.Name = name
			}
			d.OS = osName
			d.Token = token
			d.Paired = true
			d.Online = true
			d.LastSeen = now
		})
	} else if s.openRegistration {
		d := &Device{ID: newID(), Name: name, OS: osName, TailscaleIP: ip.String(), Token: token, Paired: true, Online: true, LastSeen: now, CreatedAt: now}
		s.store.Add(d)
		dev = d
	} else {
		writeJSON(w, 403, map[string]string{"error": "device is not added in caracas", "hint": "add the device with its tailscale ip in the caracas app first"})
		return
	}
	if dev == nil {
		writeErr(w, 409, "device could not be paired")
		return
	}
	writeJSON(w, 200, map[string]any{"device_id": dev.ID, "token": token, "name": dev.Name, "heartbeat": 300})
}

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		OS     string `json:"os"`
		IP     string `json:"ip"`
		Force  bool   `json:"force"`
		E2EPub string `json:"e2e_pub"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ip := net.ParseIP(strings.TrimSpace(in.IP))
	if ip == nil {
		writeErr(w, 400, "invalid tailscale ip")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Athena"
	}
	osName := strings.ToLower(strings.TrimSpace(in.OS))
	if osName == "" {
		osName = "unknown"
	}
	now := time.Now().UTC()
	// Prefer the stored device token over the current IP. The agent can move
	// between Tailscale, LAN and other networks without losing its pairing.
	dev := s.store.ByToken(bearer(r))
	if dev == nil {
		dev = s.store.ByIP(ip.String())
	}
	if dev == nil {
		token := newID() + newID()
		code := newCode()
		device := &Device{
			ID:          newID(),
			Name:        name,
			OS:          osName,
			TailscaleIP: ip.String(),
			Token:       token,
			PairCode:    code,
			PairUntil:   now.Add(10 * time.Minute),
			E2EPub:      strings.TrimSpace(in.E2EPub),
			CreatedAt:   now,
		}
		s.store.Add(device)
		writeJSON(w, 200, map[string]any{
			"device_id":  device.ID,
			"token":      token,
			"paired":     false,
			"code":       code,
			"expires_in": 600,
			"heartbeat":  300,
		})
		return
	}
	code := dev.PairCode
	until := dev.PairUntil
	refresh := in.Force && dev.Token != ""
	if refresh {
		code = newCode()
		until = now.Add(10 * time.Minute)
	} else if code == "" || now.After(until) {
		if dev.Paired {
			code = ""
			until = time.Time{}
		} else {
			code = newCode()
			until = now.Add(10 * time.Minute)
		}
	}
	updated := s.store.Mutate(dev.ID, func(d *Device) {
		if strings.TrimSpace(d.Name) == "" || d.Name == "Athena" || d.Name == "Caracas Device" {
			d.Name = name
		}
		d.OS = osName
		d.TailscaleIP = ip.String()
		d.PairCode = code
		d.PairUntil = until
		if strings.TrimSpace(in.E2EPub) != "" {
			d.E2EPub = strings.TrimSpace(in.E2EPub)
		}
	})
	if updated == nil {
		writeErr(w, 409, "device could not be paired")
		return
	}
	expires := int64(0)
	if !until.IsZero() {
		expires = int64(time.Until(until).Seconds())
		if expires < 0 {
			expires = 0
		}
	}
	writeJSON(w, 200, map[string]any{
		"device_id":  updated.ID,
		"token":      updated.Token,
		"paired":     updated.Paired,
		"code":       code,
		"expires_in": expires,
		"heartbeat":  300,
	})
}

func (s *Server) pairClaim(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		E2EPub string `json:"e2e_pub"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ip := clientIP(r)
	if s.claims.blocked(ip) {
		writeErr(w, 429, "çok fazla eşleştirme denemesi, biraz bekle")
		return
	}
	code := strings.Join(strings.Fields(in.Code), "")
	if len(code) != 6 {
		writeErr(w, 400, "6 haneli eşleştirme kodu gerekli")
		return
	}
	dev := s.store.ByPairCode(code)
	if dev == nil {
		s.claims.miss(ip)
		writeErr(w, 404, "eşleştirme kodu geçersiz veya süresi doldu")
		return
	}
	s.claims.clear(ip)
	mobileToken := newID() + newID()
	updated := s.store.Mutate(dev.ID, func(d *Device) {
		d.Paired = true
		if strings.TrimSpace(in.E2EPub) != "" {
			d.MobileE2EPub = strings.TrimSpace(in.E2EPub)
		}
		d.MobileTokens = append(d.MobileTokens, mobileToken)
		if len(d.MobileTokens) > 100 {
			d.MobileTokens = d.MobileTokens[len(d.MobileTokens)-100:]
		}
		if strings.TrimSpace(d.Name) == "" {
			d.Name = strings.TrimSpace(in.Name)
		}
	})
	if updated == nil {
		writeErr(w, 409, "cihaz eşleştirilemedi")
		return
	}
	writeJSON(w, 200, map[string]any{
		"device": view(updated),
		"token":  mobileToken,
	})
}

func (s *Server) pairRevoke(w http.ResponseWriter, r *http.Request) {
	token := bearer(r)
	d := s.store.ByMobileToken(token)
	if d == nil {
		writeErr(w, 401, "unauthorized")
		return
	}
	s.store.Mutate(d.ID, func(d *Device) {
		kept := make([]string, 0, len(d.MobileTokens))
		for _, t := range d.MobileTokens {
			if t != token {
				kept = append(kept, t)
			}
		}
		d.MobileTokens = kept
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentOffline(w http.ResponseWriter, r *http.Request, d *Device) {
	s.store.Mutate(d.ID, func(d *Device) {
		d.LastSeen = time.Time{}
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentStatus(w http.ResponseWriter, r *http.Request, d *Device) {
	s.store.Touch(d.ID)
	pending := d.PairCode != "" && time.Now().Before(d.PairUntil)
	writeJSON(w, 200, map[string]any{"device": view(d), "paired": d.Paired, "pair_pending": pending})
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	list := s.store.List()
	own := mobileDeviceID(r)
	out := make([]deviceView, 0, len(list))
	for i := range list {
		if own != "" && list[i].ID != own {
			continue
		}
		out = append(out, view(&list[i]))
	}
	writeJSON(w, 200, out)
}

func (s *Server) addDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		TailscaleIP string `json:"tailscale_ip"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.TailscaleIP = strings.TrimSpace(in.TailscaleIP)
	if in.Name == "" {
		writeErr(w, 400, "device name required")
		return
	}
	ip := net.ParseIP(in.TailscaleIP)
	if ip == nil {
		writeErr(w, 400, "invalid tailscale ip")
		return
	}
	if s.store.ByIP(ip.String()) != nil {
		writeErr(w, 409, "device already added")
		return
	}
	now := time.Now().UTC()
	d := &Device{ID: newID(), Name: in.Name, TailscaleIP: ip.String(), Paired: false, CreatedAt: now}
	s.store.Add(d)
	writeJSON(w, 201, view(d))
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if !s.store.Delete(r.PathValue("id")) {
		writeErr(w, 404, "device not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sendCommand(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Paired {
		writeErr(w, 409, "agent is not running on this device")
		return
	}
	if !d.Online {
		writeErr(w, 409, "device offline")
		return
	}
	var in struct {
		Action string         `json:"action"`
		Params map[string]any `json:"params"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !allowedActions[in.Action] {
		writeErr(w, 400, "unsupported action")
		return
	}
	c := s.store.Enqueue(d, in.Action, in.Params)
	writeJSON(w, 202, map[string]string{"id": c.ID})
}

func (s *Server) getCommand(w http.ResponseWriter, r *http.Request) {
	res, known := s.store.Wait(r.PathValue("id"), 0)
	if !known {
		writeErr(w, 404, "command not found")
		return
	}
	if res == nil {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
		return
	}
	writeJSON(w, 200, map[string]any{"status": "done", "ok": res.OK, "output": res.Output, "data": res.Data, "enc": res.Enc})
}

func (s *Server) frame(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Online {
		writeErr(w, 409, "device offline")
		return
	}
	c := s.store.Enqueue(d, "screen", map[string]any{"quality": 55})
	res, _ := s.store.Wait(c.ID, 8*time.Second)
	if res == nil {
		writeErr(w, 504, "capture timeout")
		return
	}
	if !res.OK {
		writeErr(w, 502, res.Output)
		return
	}
	writeJSON(w, 200, map[string]string{"image": res.Data})
}

func (s *Server) apps(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Online {
		writeErr(w, 409, "device offline")
		return
	}
	c := s.store.Enqueue(d, "apps", nil)
	res, _ := s.store.Wait(c.ID, 10*time.Second)
	if res == nil {
		writeErr(w, 504, "apps timeout")
		return
	}
	if !res.OK {
		writeErr(w, 502, res.Output)
		return
	}
	if res.Enc {
		writeJSON(w, 200, map[string]any{"apps": []any{}, "enc": true, "data": res.Data})
		return
	}
	var out struct {
		Apps []map[string]string `json:"apps"`
	}
	if strings.TrimSpace(res.Data) == "" || json.Unmarshal([]byte(res.Data), &out) != nil {
		out.Apps = []map[string]string{}
	}
	if out.Apps == nil {
		out.Apps = []map[string]string{}
	}
	writeJSON(w, 200, map[string]any{"apps": out.Apps, "frontmost": ""})
}

func (s *Server) screen(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Online {
		writeErr(w, 409, "device offline")
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	width, _ := strconv.Atoi(r.URL.Query().Get("width"))
	if width < 240 {
		width = 960
	}
	if width > 1920 {
		width = 1920
	}
	quality, _ := strconv.Atoi(r.URL.Query().Get("quality"))
	if quality < 20 {
		quality = 45
	}
	if quality > 90 {
		quality = 90
	}
	s.store.TouchFramePull(d.ID)
	if s.store.HasFreshFrame(d.ID, 15*time.Second) {
		waitSeconds, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		if waitSeconds < 0 {
			waitSeconds = 0
		}
		if waitSeconds > 15 {
			waitSeconds = 15
		}
		seq, data, ok := s.store.LatestFrame(d.ID, after, time.Duration(waitSeconds)*time.Second)
		if !ok {
			writeJSON(w, 200, map[string]any{"seq": after, "frames": []string{}})
			return
		}
		writeJSON(w, 200, map[string]any{"seq": seq, "frames": []string{data}})
		return
	}
	c := s.store.Enqueue(d, "screen", map[string]any{"quality": quality, "width": width})
	res, _ := s.store.Wait(c.ID, 8*time.Second)
	if res == nil {
		writeErr(w, 504, "capture timeout")
		return
	}
	if !res.OK {
		writeErr(w, 502, res.Output)
		return
	}
	frames := []string{}
	if strings.TrimSpace(res.Data) != "" {
		frames = append(frames, res.Data)
	}
	writeJSON(w, 200, map[string]any{"seq": after + len(frames), "frames": frames})
}

func (s *Server) framePush(w http.ResponseWriter, r *http.Request, d *Device) {
	var in struct {
		Data string `json:"data"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Data) == "" {
		writeErr(w, 400, "frame data required")
		return
	}
	seq := s.store.PushFrame(d.ID, in.Data)
	writeJSON(w, 200, map[string]any{"seq": seq})
}

func (s *Server) frameStatus(w http.ResponseWriter, r *http.Request, d *Device) {
	writeJSON(w, 200, map[string]any{"seq": s.store.FrameSeq(d.ID), "watching": s.store.FrameWatching(d.ID, 15*time.Second)})
}

func (s *Server) audioFeed(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.AudioDown {
		writeErr(w, http.StatusConflict, "bilgisayarda ses paylaşımına izin verilmedi")
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	wait := 15 * time.Second
	if raw := r.URL.Query().Get("wait"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 && seconds <= 30 {
			wait = time.Duration(seconds) * time.Second
		}
	}
	s.store.TouchAudioListener(d.ID)
	seq, chunks := s.store.WaitAudio(d.ID, after, wait)
	if chunks == nil {
		chunks = []string{}
	}
	writeJSON(w, 200, map[string]any{"seq": seq, "chunks": chunks})
}

func (s *Server) deviceAudioUpload(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Paired || !d.Online {
		writeErr(w, http.StatusConflict, "device offline")
		return
	}
	if !d.AudioUp {
		writeErr(w, http.StatusConflict, "bilgisayarda telefon sesi kabul edilmiyor")
		return
	}
	var in struct {
		Chunk string `json:"chunk"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Chunk) != "" {
		s.store.PushAudioUp(d.ID, in.Chunk)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceAudioStatus(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	writeJSON(w, 200, map[string]any{"up": d.AudioUp, "down": d.AudioDown})
}

func (s *Server) agentAudioPolicy(w http.ResponseWriter, r *http.Request, d *Device) {
	var in struct {
		Up   bool `json:"up"`
		Down bool `json:"down"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.store.Mutate(d.ID, func(dev *Device) {
		dev.AudioUp = in.Up
		dev.AudioDown = in.Down
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentAudioFeed(w http.ResponseWriter, r *http.Request, d *Device) {
	if !d.AudioUp {
		writeJSON(w, 200, map[string]any{"seq": 0, "chunks": []string{}, "up": false})
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	wait := 20 * time.Second
	if raw := r.URL.Query().Get("wait"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 && seconds <= 30 {
			wait = time.Duration(seconds) * time.Second
		}
	}
	seq, chunks := s.store.WaitAudioUp(d.ID, after, wait)
	if chunks == nil {
		chunks = []string{}
	}
	writeJSON(w, 200, map[string]any{"seq": seq, "chunks": chunks, "up": true})
}

func (s *Server) agentAudioListener(w http.ResponseWriter, r *http.Request, d *Device) {
	writeJSON(w, 200, map[string]any{
		"listening": s.store.AudioListenerActive(d.ID, 25*time.Second),
	})
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.store.NoticesList())
}

func (s *Server) registerPush(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Token) == "" {
		writeErr(w, 400, "token required")
		return
	}
	if in.Platform == "" {
		in.Platform = "ios"
	}
	s.store.AddPush(PushToken{Token: in.Token, Platform: in.Platform, CreatedAt: time.Now().UTC()})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request, d *Device) {
	s.store.Touch(d.ID)
	writeJSON(w, 200, map[string]any{"ok": true, "server_time": time.Now().UTC(), "heartbeat": 300})
}

func (s *Server) poll(w http.ResponseWriter, r *http.Request, d *Device) {
	s.store.Touch(d.ID)
	wake := s.store.WakeChan(d.ID)
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	for {
		cmds := s.store.TakeCommands(d.ID)
		if len(cmds) > 0 {
			out := make([]map[string]any, 0, len(cmds))
			for _, c := range cmds {
				out = append(out, map[string]any{"id": c.ID, "action": c.Action, "params": c.Params})
			}
			writeJSON(w, 200, map[string]any{"commands": out})
			return
		}
		select {
		case <-wake:
		case <-deadline.C:
			writeJSON(w, 200, map[string]any{"commands": []any{}})
			return
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) commandResult(w http.ResponseWriter, r *http.Request, d *Device) {
	var in struct {
		ID     string `json:"id"`
		OK     bool   `json:"ok"`
		Output string `json:"output"`
		Data   string `json:"data"`
		Enc    bool   `json:"enc"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.ID == "" {
		writeErr(w, 400, "command id required")
		return
	}
	s.store.Finish(in.ID, Result{OK: in.OK, Output: in.Output, Data: in.Data, Enc: in.Enc})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) audioChunk(w http.ResponseWriter, r *http.Request, d *Device) {
	if !d.AudioDown {
		writeErr(w, http.StatusConflict, "bilgisayarda ses paylaşımı kapalı")
		return
	}
	var in struct {
		Chunk string `json:"chunk"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Chunk) > 0 {
		s.store.PushAudio(d.ID, in.Chunk)
	}
	w.WriteHeader(http.StatusNoContent)
}
