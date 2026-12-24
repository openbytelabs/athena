package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type signalConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *signalConn) sendJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteMessage(websocket.TextMessage, data)
}

type signalHub struct {
	mu           sync.Mutex
	agents       map[string]*signalConn
	viewers      map[string]*signalConn
	viewerDevice map[string]string
}

func newSignalHub() *signalHub {
	return &signalHub{
		agents:       map[string]*signalConn{},
		viewers:      map[string]*signalConn{},
		viewerDevice: map[string]string{},
	}
}

func (s *Store) ensureSignalHub() *signalHub {
	s.mu.Lock()
	if s.Signal == nil {
		s.Signal = newSignalHub()
	}
	hub := s.Signal
	s.mu.Unlock()
	return hub
}

func (h *signalHub) setAgent(deviceID string, conn *signalConn) *signalConn {
	h.mu.Lock()
	old := h.agents[deviceID]
	h.agents[deviceID] = conn
	h.mu.Unlock()
	return old
}

func (h *signalHub) agent(deviceID string) *signalConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.agents[deviceID]
}

func (h *signalHub) clearAgent(deviceID string, conn *signalConn) {
	h.mu.Lock()
	if h.agents[deviceID] == conn {
		delete(h.agents, deviceID)
	}
	h.mu.Unlock()
}

func (h *signalHub) addViewer(session, deviceID string, conn *signalConn) {
	h.mu.Lock()
	h.viewers[session] = conn
	h.viewerDevice[session] = deviceID
	h.mu.Unlock()
}

func (h *signalHub) viewer(session string) *signalConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.viewers[session]
}

func (h *signalHub) removeViewer(session string, conn *signalConn) {
	h.mu.Lock()
	if h.viewers[session] == conn {
		delete(h.viewers, session)
		delete(h.viewerDevice, session)
	}
	h.mu.Unlock()
}

func (h *signalHub) closeViewers(deviceID string) {
	h.mu.Lock()
	var conns []*signalConn
	for session, conn := range h.viewers {
		if h.viewerDevice[session] == deviceID {
			conns = append(conns, conn)
			delete(h.viewers, session)
			delete(h.viewerDevice, session)
		}
	}
	h.mu.Unlock()
	for _, conn := range conns {
		_ = conn.sendJSON(map[string]any{"type": "closed"})
		conn.conn.Close()
	}
}

func (s *Server) signalTokenOK(r *http.Request, deviceID string) bool {
	token := r.URL.Query().Get("token")
	if token == "" {
		token = bearer(r)
	}
	if token == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.key)) == 1 {
		return true
	}
	if d := s.store.ByMobileToken(token); d != nil && d.ID == deviceID {
		return true
	}
	if d := s.store.ByToken(token); d != nil && d.ID == deviceID {
		return true
	}
	return false
}

func (s *Server) agentSignal(w http.ResponseWriter, r *http.Request, d *Device) {
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	hub := s.store.ensureSignalHub()
	sc := &signalConn{conn: conn}
	if old := hub.setAgent(d.ID, sc); old != nil {
		old.conn.Close()
	}
	defer func() {
		hub.clearAgent(d.ID, sc)
		hub.closeViewers(d.ID)
	}()
	conn.SetReadLimit(256 << 10)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		session, _ := msg["session"].(string)
		if session == "" {
			continue
		}
		if viewer := hub.viewer(session); viewer != nil {
			_ = viewer.sendJSON(msg)
		}
	}
}

func (s *Server) viewerSignal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d := s.store.Get(id)
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.signalTokenOK(r, id) {
		writeErr(w, 403, "forbidden")
		return
	}
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	hub := s.store.ensureSignalHub()
	session := newID()
	sc := &signalConn{conn: conn}
	hub.addViewer(session, id, sc)
	defer func() {
		hub.removeViewer(session, sc)
		if agent := hub.agent(id); agent != nil {
			_ = agent.sendJSON(map[string]any{"type": "viewer_disconnected", "session": session})
		}
	}()
	agent := hub.agent(id)
	if agent == nil {
		_ = sc.sendJSON(map[string]any{"type": "error", "message": "agent offline"})
		return
	}
	if err := agent.sendJSON(map[string]any{"type": "viewer_connected", "session": session}); err != nil {
		_ = sc.sendJSON(map[string]any{"type": "error", "message": "agent offline"})
		return
	}
	conn.SetReadLimit(256 << 10)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg map[string]any
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		msg["session"] = session
		agent := hub.agent(id)
		if agent == nil {
			_ = sc.sendJSON(map[string]any{"type": "error", "message": "agent offline"})
			return
		}
		if err := agent.sendJSON(msg); err != nil {
			_ = sc.sendJSON(map[string]any{"type": "error", "message": "agent offline"})
			return
		}
	}
}

func (s *Server) viewerPage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d := s.store.Get(id)
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.signalTokenOK(r, id) {
		writeErr(w, 403, "forbidden")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(viewerHTML))
}
