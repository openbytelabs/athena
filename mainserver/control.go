package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func (a *App) attachNodeOwner(r *http.Request, nodeID string) {
	token := strings.TrimSpace(r.Header.Get("X-User-Token"))
	if token == "" || nodeID == "" {
		return
	}
	_, user, err := a.store.GetSessionByToken(token)
	if err != nil || user == nil {
		return
	}
	a.store.SetServerOwner(nodeID, user.ID)
}

func (a *App) controlNodeFor(user *User) string {
	if user == nil {
		return ""
	}
	usable := func(n *ServerNode) bool {
		if n == nil || n.Revoked || n.Status == "offline" || n.Capacity <= 0 {
			return false
		}
		if !hasService(n.Services, "control") {
			return false
		}
		return n.LastHeartbeat == 0 || nowUnix()-n.LastHeartbeat <= a.cfg.OfflineAfterSec
	}
	if user.ConnectedNode != "" {
		if n := a.store.GetServer(user.ConnectedNode); usable(n) {
			return n.ID
		}
	}
	best := ""
	var bestBeat int64
	for _, n := range a.store.ListServers() {
		if n.OwnerUserID != user.ID || !usable(n) {
			continue
		}
		if n.LastHeartbeat >= bestBeat {
			best = n.ID
			bestBeat = n.LastHeartbeat
		}
	}
	return best
}

func (a *App) handleControl(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "control", "api", "chat")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("control|"+user.ID, 2400); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "control rate limit exceeded")
		return
	}
	suffix := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/control"), "/")
	if suffix == "" {
		writeErr(w, http.StatusNotFound, "control action required")
		return
	}
	if suffix == "files/upload" {
		a.handleControlUpload(w, r, user, client)
		return
	}
	action, payload, err := controlActionPayload(r, suffix)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid control payload")
		return
	}
	if len(raw) > 24<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, "control payload too large")
		return
	}
	nodeID := a.controlNodeFor(user)
	if nodeID == "" {
		writeErr(w, http.StatusConflict, "bilgisayar bağlı değil; Athena masaüstü uygulamasını aç")
		return
	}
	result, err := a.router.routeAndExecute(r.Context(), RouteRequest{Service: "control", ForceNodeID: nodeID}, payload, user.ID, client.ID)
	if err != nil {
		a.log.Warn("control forward failed", "node", nodeID, "action", action, "err", err)
		writeErr(w, http.StatusBadGateway, "bilgisayara ulaşılamadı")
		return
	}
	if action == "screen" {
		if out, ok := result.Result.(map[string]any); ok {
			data, _ := out["data"].(string)
			buf, derr := base64.StdEncoding.DecodeString(data)
			if derr == nil && len(buf) > 0 {
				mime, _ := out["mime"].(string)
				if mime == "" {
					mime = "image/jpeg"
				}
				w.Header().Set("Content-Type", mime)
				w.Header().Set("Cache-Control", "no-store")
				if v, ok := out["screen_w"].(float64); ok {
					w.Header().Set("X-Screen-Width", strconv.Itoa(int(v)))
				}
				if v, ok := out["screen_h"].(float64); ok {
					w.Header().Set("X-Screen-Height", strconv.Itoa(int(v)))
				}
				if v, ok := out["frame_w"].(float64); ok {
					w.Header().Set("X-Frame-Width", strconv.Itoa(int(v)))
				}
				if v, ok := out["frame_h"].(float64); ok {
					w.Header().Set("X-Frame-Height", strconv.Itoa(int(v)))
				}
				if v, ok := out["at"].(float64); ok {
					w.Header().Set("X-Frame-At", strconv.FormatInt(int64(v), 10))
				}
				_, _ = w.Write(buf)
				return
			}
		}
		writeErr(w, http.StatusBadGateway, "ekran görüntüsü okunamadı")
		return
	}
	writeJSON(w, http.StatusOK, result.Result)
}

func controlActionPayload(r *http.Request, suffix string) (string, map[string]any, error) {
	payload := map[string]any{}
	query := r.URL.Query()
	method := r.Method
	switch method {
	case http.MethodGet:
		switch suffix {
		case "status":
			payload["action"] = "status"
			payload["refresh"] = strings.TrimSpace(query.Get("refresh")) == "1"
			return "status", payload, nil
		case "screen":
			payload["action"] = "screen"
			payload["width"] = atoiDefault(strings.TrimSpace(query.Get("width")), 0)
			payload["quality"] = atoiDefault(strings.TrimSpace(query.Get("quality")), 0)
			return "screen", payload, nil
		case "apps":
			payload["action"] = "apps.read"
			return "apps.read", payload, nil
		case "files":
			payload["action"] = "files.read"
			payload["path"] = strings.TrimSpace(query.Get("path"))
			return "files.read", payload, nil
		case "clipboard":
			payload["action"] = "clipboard.read"
			return "clipboard.read", payload, nil
		case "volume":
			payload["action"] = "volume.read"
			return "volume.read", payload, nil
		case "media":
			payload["action"] = "media.read"
			return "media.read", payload, nil
		}
		return "", nil, errString("desteklenmeyen kontrol isteği")
	case http.MethodPost:
		actions := map[string]string{
			"mouse":      "mouse",
			"key":        "key",
			"type":       "type",
			"volume":     "volume.set",
			"media":      "media.action",
			"power":      "power",
			"app":        "app",
			"open":       "open",
			"reveal":     "reveal",
			"search":     "search",
			"youtube":    "youtube",
			"settings":   "settings",
			"clipboard":  "clipboard.set",
			"screenshot": "screenshot",
			"files/send": "files.send",
			"inbox":      "inbox",
		}
		action, ok := actions[suffix]
		if !ok {
			return "", nil, errString("desteklenmeyen kontrol isteği")
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			return "", nil, errString("istek okunamadı")
		}
		if len(body) > 0 {
			if err := json.Unmarshal(body, &payload); err != nil {
				return "", nil, errString("geçersiz kontrol verisi")
			}
		}
		payload["action"] = action
		return action, payload, nil
	default:
		return "", nil, errString("method not allowed")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func (a *App) handleControlUpload(w http.ResponseWriter, r *http.Request, user *User, client *Client) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	nodeID := a.controlNodeFor(user)
	if nodeID == "" {
		writeErr(w, http.StatusConflict, "bilgisayar bağlı değil; Athena masaüstü uygulamasını aç")
		return
	}
	open := strings.TrimSpace(r.URL.Query().Get("open")) == "1"
	r.Body = http.MaxBytesReader(w, r.Body, 24<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "yükleme formu geçersiz")
		return
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, "yükleme okunamadı")
			return
		}
		if part.FileName() == "" {
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, 16<<20))
		_ = part.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "dosya okunamadı")
			return
		}
		name := part.FileName()
		if i := strings.LastIndexAny(name, `/\`); i >= 0 {
			name = name[i+1:]
		}
		payload := map[string]any{
			"action": "files.upload",
			"name":   name,
			"data":   base64.StdEncoding.EncodeToString(data),
			"open":   open,
		}
		result, err := a.router.routeAndExecute(r.Context(), RouteRequest{Service: "control", ForceNodeID: nodeID}, payload, user.ID, client.ID)
		if err != nil {
			a.log.Warn("control upload failed", "node", nodeID, "err", err)
			writeErr(w, http.StatusBadGateway, "dosya gönderilemedi")
			return
		}
		writeJSON(w, http.StatusOK, result.Result)
		return
	}
	writeErr(w, http.StatusBadRequest, "dosya bulunamadı")
}
