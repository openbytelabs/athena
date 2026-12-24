package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPairStartKeepsDeviceTokenWhenIPChanges(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{
		ID:          "dev1",
		Name:        "MacBook",
		OS:          "darwin",
		TailscaleIP: "100.64.0.10",
		Token:       "secret-token",
		Paired:      true,
		Online:      true,
		LastSeen:    time.Now(),
		CreatedAt:   time.Now(),
	}
	store.Add(dev)
	s := &Server{store: store, key: "admin", tailscaleOnly: false}

	body := strings.NewReader(`{"name":"MacBook","os":"darwin","ip":"192.168.1.20"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/agent/pair", body)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec := httptest.NewRecorder()
	s.pairStart(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["device_id"] != "dev1" {
		t.Fatalf("device_id = %v, want dev1", out["device_id"])
	}
	if out["paired"] != true {
		t.Fatalf("paired = %v, want true", out["paired"])
	}
	if got := store.Get("dev1"); got == nil || got.TailscaleIP != "192.168.1.20" {
		t.Fatalf("stored IP = %v, want 192.168.1.20", got)
	}
	if len(store.Devices) != 1 {
		t.Fatalf("device count = %d, want 1", len(store.Devices))
	}
}
