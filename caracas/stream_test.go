package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStreamRelayDeliversFrames(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	store.Add(&Device{ID: "dev1", Name: "MacBook", OS: "darwin", Token: "agent-secret", Paired: true, Online: true, LastSeen: time.Now(), CreatedAt: time.Now()})
	s := &Server{store: store, key: "admin", tailscaleOnly: false, claims: newClaimLimiter()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/agent/stream", s.networkGuard(s.agent(s.agentStream)))
	mux.HandleFunc("GET /api/devices/{id}/stream", s.admin(s.viewerStream))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	agentHeader := http.Header{}
	agentHeader.Set("Authorization", "Bearer agent-secret")
	agentConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/api/agent/stream", agentHeader)
	if err != nil {
		t.Fatalf("agent dial: %v", err)
	}
	defer agentConn.Close()

	viewerHeader := http.Header{}
	viewerHeader.Set("Authorization", "Bearer admin")
	viewerConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/api/devices/dev1/stream", viewerHeader)
	if err != nil {
		t.Fatalf("viewer dial: %v", err)
	}
	defer viewerConn.Close()

	if err := agentConn.WriteMessage(websocket.BinaryMessage, []byte("frame-one")); err != nil {
		t.Fatalf("agent write: %v", err)
	}
	viewerConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, data, err := viewerConn.ReadMessage()
	if err != nil {
		t.Fatalf("viewer read: %v", err)
	}
	if string(data) != "frame-one" {
		t.Fatalf("viewer got %q, want frame-one", data)
	}

	if err := agentConn.WriteMessage(websocket.BinaryMessage, []byte("frame-two")); err != nil {
		t.Fatal(err)
	}
	if err := agentConn.WriteMessage(websocket.BinaryMessage, []byte("frame-three")); err != nil {
		t.Fatal(err)
	}
	last := ""
	for i := 0; i < 3 && last != "frame-three"; i++ {
		viewerConn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, data, err = viewerConn.ReadMessage()
		if err != nil {
			t.Fatalf("viewer read latest: %v", err)
		}
		last = string(data)
	}
	if last != "frame-three" {
		t.Fatalf("viewer last frame = %q, want frame-three", last)
	}
}

func TestStreamViewerMobileTokenDial(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	store.Add(&Device{ID: "dev1", Name: "MacBook", OS: "darwin", Token: "agent-secret", Paired: true, Online: true, MobileTokens: []string{"mobile-secret"}, LastSeen: time.Now(), CreatedAt: time.Now()})
	s := &Server{store: store, key: "admin", tailscaleOnly: false, claims: newClaimLimiter()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/devices/{id}/stream", s.admin(s.viewerStream))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")

	badHeader := http.Header{}
	badHeader.Set("Authorization", "Bearer wrong-token")
	if conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/api/devices/dev1/stream", badHeader); err == nil {
		conn.Close()
		t.Fatal("expected handshake failure for wrong token")
	}

	goodHeader := http.Header{}
	goodHeader.Set("Authorization", "Bearer mobile-secret")
	conn, _, err := websocket.DefaultDialer.Dial(wsBase+"/api/devices/dev1/stream", goodHeader)
	if err != nil {
		t.Fatalf("mobile token dial: %v", err)
	}
	conn.Close()
}
