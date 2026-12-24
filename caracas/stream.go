package main

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var streamUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 << 10,
	WriteBufferSize: 64 << 10,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type streamViewer struct {
	conn   *websocket.Conn
	ch     chan []byte
	done   chan struct{}
	once   sync.Once
	remove func()
}

type streamHub struct {
	mu      sync.Mutex
	agents  map[string]*websocket.Conn
	viewers map[string]map[*streamViewer]bool
}

func newStreamHub() *streamHub {
	return &streamHub{
		agents:  map[string]*websocket.Conn{},
		viewers: map[string]map[*streamViewer]bool{},
	}
}

func (h *streamHub) setAgent(deviceID string, conn *websocket.Conn) {
	h.mu.Lock()
	old := h.agents[deviceID]
	h.agents[deviceID] = conn
	h.mu.Unlock()
	if old != nil && old != conn {
		old.Close()
	}
}

func (h *streamHub) clearAgent(deviceID string, conn *websocket.Conn) {
	h.mu.Lock()
	if h.agents[deviceID] == conn {
		delete(h.agents, deviceID)
	}
	h.mu.Unlock()
}

func (h *streamHub) addViewer(deviceID string, conn *websocket.Conn) *streamViewer {
	v := &streamViewer{conn: conn, ch: make(chan []byte, 1), done: make(chan struct{})}
	h.mu.Lock()
	set := h.viewers[deviceID]
	if set == nil {
		set = map[*streamViewer]bool{}
		h.viewers[deviceID] = set
	}
	set[v] = true
	h.mu.Unlock()
	v.remove = func() {
		v.once.Do(func() {
			close(v.done)
			h.mu.Lock()
			delete(set, v)
			h.mu.Unlock()
			conn.Close()
		})
	}
	go h.writeLoop(v)
	return v
}

func (h *streamHub) writeLoop(v *streamViewer) {
	for {
		select {
		case <-v.done:
			return
		case data := <-v.ch:
			v.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
			if err := v.conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
				v.remove()
				return
			}
		}
	}
}

func (h *streamHub) relay(deviceID string, data []byte) {
	h.mu.Lock()
	set := h.viewers[deviceID]
	viewers := make([]*streamViewer, 0, len(set))
	for v := range set {
		viewers = append(viewers, v)
	}
	h.mu.Unlock()
	for _, v := range viewers {
		select {
		case v.ch <- data:
			continue
		default:
		}
		select {
		case <-v.ch:
		default:
		}
		select {
		case v.ch <- data:
		default:
		}
	}
}

func (s *Server) agentStream(w http.ResponseWriter, r *http.Request, d *Device) {
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	hub := s.store.ensureHub()
	hub.setAgent(d.ID, conn)
	defer hub.clearAgent(d.ID, conn)
	conn.SetReadLimit(2 << 20)
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.BinaryMessage {
			s.store.relayFrame(d.ID, data)
		}
	}
}

func (s *Server) viewerStream(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !d.Paired {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	s.store.TouchFramePull(d.ID)
	v := s.store.ensureHub().addViewer(d.ID, conn)
	defer v.remove()
	conn.SetReadLimit(64 << 10)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}
