package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEnqueueCoalescesMouseMoves(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{ID: "dev1", Paired: true}
	first := store.Enqueue(dev, "mouse", map[string]any{"x": 0.1, "y": 0.2})
	store.Enqueue(dev, "mouse", map[string]any{"x": 0.5, "y": 0.6})
	cmds := store.TakeCommands("dev1")
	if len(cmds) != 1 {
		t.Fatalf("pending mouse moves = %d, want 1", len(cmds))
	}
	if cmds[0].Params["x"] != 0.5 || cmds[0].Params["y"] != 0.6 {
		t.Fatalf("latest mouse params = %v, want x=0.5 y=0.6", cmds[0].Params)
	}
	select {
	case res := <-first.done:
		if !res.OK {
			t.Fatalf("superseded mouse result ok = %v, want true", res.OK)
		}
	default:
		t.Fatal("superseded mouse command was not completed")
	}
}

func TestEnqueueKeepsClicksAndScrolls(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{ID: "dev1", Paired: true}
	store.Enqueue(dev, "mouse", map[string]any{"x": 0.1, "y": 0.2})
	store.Enqueue(dev, "click", map[string]any{"x": 0.3, "y": 0.4})
	store.Enqueue(dev, "scroll", map[string]any{"delta": -3})
	store.Enqueue(dev, "mouse", map[string]any{"x": 0.9, "y": 0.8})
	cmds := store.TakeCommands("dev1")
	if len(cmds) != 3 {
		t.Fatalf("pending commands = %d, want 3", len(cmds))
	}
}

func TestLatestFrameLongPollWakesOnPush(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		store.PushFrame("dev1", "aW1hZ2U=")
	}()
	start := time.Now()
	seq, data, ok := store.LatestFrame("dev1", 0, 5*time.Second)
	if !ok {
		t.Fatal("long poll returned no frame")
	}
	if seq != 1 || data != "aW1hZ2U=" {
		t.Fatalf("frame = %d %q, want 1 aW1hZ2U=", seq, data)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("long poll woke after %s, want promptly", time.Since(start))
	}
	if store.HasFreshFrame("dev1", 15*time.Second) != true {
		t.Fatal("freshly pushed frame should be fresh")
	}
	store.TouchFramePull("dev1")
	if !store.FrameWatching("dev1", time.Minute) {
		t.Fatal("frame pull should mark device as watching")
	}
}

func TestPairEndpointsStoreE2EPublicKeys(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: store, key: "admin", tailscaleOnly: false, claims: newClaimLimiter()}

	startBody := strings.NewReader(`{"name":"MacBook","os":"darwin","ip":"100.64.0.10","e2e_pub":" desktop-pub "}`)
	startReq := httptest.NewRequest(http.MethodPost, "/api/agent/pair", startBody)
	startRec := httptest.NewRecorder()
	s.pairStart(startRec, startReq)
	if startRec.Code != http.StatusOK {
		t.Fatalf("pairStart status = %d body = %s", startRec.Code, startRec.Body.String())
	}
	dev := store.ByIP("100.64.0.10")
	if dev == nil {
		t.Fatal("device was not created")
	}
	if dev.E2EPub != "desktop-pub" {
		t.Fatalf("stored desktop e2e pub = %q, want desktop-pub", dev.E2EPub)
	}

	claimBody := strings.NewReader(`{"code":"` + dev.PairCode + `","name":"iPhone","e2e_pub":" mobile-pub "}`)
	claimReq := httptest.NewRequest(http.MethodPost, "/api/pair/claim", claimBody)
	claimRec := httptest.NewRecorder()
	s.pairClaim(claimRec, claimReq)
	if claimRec.Code != http.StatusOK {
		t.Fatalf("pairClaim status = %d body = %s", claimRec.Code, claimRec.Body.String())
	}
	updated := store.Get(dev.ID)
	if updated == nil || updated.MobileE2EPub != "mobile-pub" {
		t.Fatalf("stored mobile e2e pub = %+v, want mobile-pub", updated)
	}
	if !strings.Contains(claimRec.Body.String(), `"e2e_pub":"desktop-pub"`) {
		t.Fatalf("claim response missing desktop e2e pub: %s", claimRec.Body.String())
	}
}

func TestTakeCommandsPrioritizesPointerActions(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{ID: "dev1", Paired: true}
	store.Enqueue(dev, "screen", map[string]any{"width": 960, "quality": 45})
	store.Enqueue(dev, "status", nil)
	store.Enqueue(dev, "mouse", map[string]any{"x": 0.5, "y": 0.5})
	cmds := store.TakeCommands("dev1")
	if len(cmds) != 3 {
		t.Fatalf("pending commands = %d, want 3", len(cmds))
	}
	if cmds[0].Action != "mouse" {
		t.Fatalf("first command = %s, want mouse", cmds[0].Action)
	}
	if cmds[2].Action != "screen" {
		t.Fatalf("last command = %s, want screen", cmds[2].Action)
	}
}
