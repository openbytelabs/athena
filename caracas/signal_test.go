package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func signalTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := NewStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	store.Add(&Device{ID: "dev1", Name: "Mac", Token: "devtoken", Paired: true, MobileTokens: []string{"mobtoken"}})
	s := &Server{store: store, key: "adminkey"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/agent/signal", s.agent(s.agentSignal))
	mux.HandleFunc("GET /api/devices/{id}/signal", s.viewerSignal)
	mux.HandleFunc("GET /viewer/{id}", s.viewerPage)
	return httptest.NewServer(mux)
}

func wsURL(server *httptest.Server, path string) string {
	return "ws" + strings.TrimPrefix(server.URL, "http") + path
}

func dialWS(t *testing.T, url string, header http.Header) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(url, header)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readSignalJSON(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer conn.SetReadDeadline(time.Time{})
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg map[string]any
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("unmarshal %s: %v", data, err)
	}
	return msg
}

func TestSignalRelayBetweenAgentAndViewer(t *testing.T) {
	server := signalTestServer(t)
	defer server.Close()
	agentHeader := http.Header{}
	agentHeader.Set("Authorization", "Bearer devtoken")
	agent := dialWS(t, wsURL(server, "/api/agent/signal"), agentHeader)
	viewer := dialWS(t, wsURL(server, "/api/devices/dev1/signal?token=mobtoken"), nil)
	joined := readSignalJSON(t, agent)
	if joined["type"] != "viewer_connected" {
		t.Fatalf("expected viewer_connected, got %v", joined)
	}
	session, _ := joined["session"].(string)
	if session == "" {
		t.Fatal("empty session")
	}
	if err := viewer.WriteJSON(map[string]any{"type": "sdp", "sdp": map[string]any{"type": "offer", "sdp": "v=0"}}); err != nil {
		t.Fatal(err)
	}
	offer := readSignalJSON(t, agent)
	if offer["type"] != "sdp" || offer["session"] != session {
		t.Fatalf("unexpected offer relay %v", offer)
	}
	if err := agent.WriteJSON(map[string]any{"type": "sdp", "session": session, "sdp": map[string]any{"type": "answer", "sdp": "v=0"}}); err != nil {
		t.Fatal(err)
	}
	answer := readSignalJSON(t, viewer)
	if answer["type"] != "sdp" || answer["session"] != session {
		t.Fatalf("unexpected answer relay %v", answer)
	}
	viewer.Close()
	gone := readSignalJSON(t, agent)
	if gone["type"] != "viewer_disconnected" || gone["session"] != session {
		t.Fatalf("unexpected disconnect relay %v", gone)
	}
}

func TestSignalViewerWithoutAgentGetsError(t *testing.T) {
	server := signalTestServer(t)
	defer server.Close()
	viewer := dialWS(t, wsURL(server, "/api/devices/dev1/signal?token=mobtoken"), nil)
	msg := readSignalJSON(t, viewer)
	if msg["type"] != "error" {
		t.Fatalf("expected error, got %v", msg)
	}
}

func TestSignalBadTokenRejected(t *testing.T) {
	server := signalTestServer(t)
	defer server.Close()
	resp, err := http.Get(server.URL + "/api/devices/dev1/signal?token=wrong")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestViewerPageTokenGuard(t *testing.T) {
	server := signalTestServer(t)
	defer server.Close()
	resp, err := http.Get(server.URL + "/viewer/dev1?token=wrong")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
	resp, err = http.Get(server.URL + "/viewer/dev1?token=mobtoken")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	body := string(buf[:n])
	for _, want := range []string{"RTCPeerConnection", "athenaRTC", "createDataChannel"} {
		if !strings.Contains(body, want) {
			t.Fatalf("viewer page missing %q", want)
		}
	}
}
