package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTransferStoreUploadAndOpen(t *testing.T) {
	store, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewTransferStore: %v", err)
	}
	item, err := store.Create("dev1", "to_phone", "rapor.pdf", 11, "application/pdf", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := store.WriteAt("dev1", item.ID, 0, bytes.NewReader([]byte("hello ")), 11); err != nil {
		t.Fatalf("WriteAt first: %v", err)
	}
	if _, err := store.WriteAt("dev1", item.ID, 6, bytes.NewReader([]byte("world")), 11); err != nil {
		t.Fatalf("WriteAt second: %v", err)
	}
	done, err := store.Complete("dev1", item.ID, 11)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if done.State != transferReady {
		t.Fatalf("state = %q, want %q", done.State, transferReady)
	}
	f, snapshot, err := store.Open("dev1", item.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(raw) != "hello world" {
		t.Fatalf("content = %q", raw)
	}
	if snapshot.Name != "rapor.pdf" {
		t.Fatalf("name = %q", snapshot.Name)
	}
}

func TestTransferStoreWrongDeviceAndOffset(t *testing.T) {
	store, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewTransferStore: %v", err)
	}
	item, err := store.Create("dev1", "to_computer", "not.txt", 3, "", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := store.Get("dev2", item.ID); ok {
		t.Fatal("another device must not see the transfer")
	}
	if _, err := store.WriteAt("dev2", item.ID, 0, bytes.NewReader([]byte("abc")), 3); err == nil {
		t.Fatal("another device must not upload")
	}
	if _, err := store.WriteAt("dev1", item.ID, 2, bytes.NewReader([]byte("abc")), 3); err == nil {
		t.Fatal("out-of-order offset must fail")
	}
	if _, err := store.WriteAt("dev1", item.ID, 0, bytes.NewReader([]byte("abc")), 3); err != nil {
		t.Fatalf("ordered offset failed: %v", err)
	}
	if _, err := store.Complete("dev1", item.ID, 3); err != nil {
		t.Fatalf("Complete: %v", err)
	}
}

func TestTransferStoreCleanup(t *testing.T) {
	store, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewTransferStore: %v", err)
	}
	item, err := store.Create("dev1", "to_phone", "old.txt", 1, "", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	store.mu.Lock()
	store.items[item.ID].UpdatedAt = time.Now().Add(-2 * time.Hour)
	path := store.items[item.ID].path
	store.mu.Unlock()
	store.Cleanup(time.Hour)
	if _, ok := store.Get("dev1", item.ID); ok {
		t.Fatal("old transfer should be cleaned up")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("part file still present: %v", err)
	}
}

func TestTransferStoreRejectsLargeAndBadDirection(t *testing.T) {
	store, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewTransferStore: %v", err)
	}
	if _, err := store.Create("dev1", "sideways", "x", 1, "", ""); err == nil {
		t.Fatal("invalid direction must fail")
	}
	if _, err := store.Create("dev1", "to_phone", "x", maxTransferSize+1, "", ""); err == nil {
		t.Fatal("oversized transfer must fail")
	}
}

func TestTransferRoutesAgentToPhone(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	transfers, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{ID: "dev1", Name: "Mac", Token: "agent-token", MobileTokens: []string{"mobile-token"}, Paired: true, Online: true, LastSeen: time.Now()}
	store.Add(dev)
	s := &Server{store: store, transfers: transfers, key: "admin"}

	// Agent creates the export.
	req := httptest.NewRequest(http.MethodPost, "/api/agent/transfers", strings.NewReader(`{"direction":"to_phone","name":"a.txt","size":6,"mime":"text/plain"}`))
	req.Header.Set("Authorization", "Bearer agent-token")
	rec := httptest.NewRecorder()
	s.agent(s.agentTransferCreate)(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatal("missing transfer id")
	}

	// Agent uploads two chunks.
	for _, part := range []struct {
		offset int
		text   string
	}{{0, "abc"}, {3, "def"}} {
		req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/chunk?offset=%d&size=6", part.offset), strings.NewReader(part.text))
		req.SetPathValue("id", id)
		req.Header.Set("Authorization", "Bearer agent-token")
		rec = httptest.NewRecorder()
		s.agent(s.agentTransferWrite)(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("chunk %d status = %d body = %s", part.offset, rec.Code, rec.Body.String())
		}
	}
	req = httptest.NewRequest(http.MethodPost, "/complete", strings.NewReader(`{"size":6}`))
	req.SetPathValue("id", id)
	req.Header.Set("Authorization", "Bearer agent-token")
	rec = httptest.NewRecorder()
	s.agent(s.agentTransferComplete)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete status = %d body = %s", rec.Code, rec.Body.String())
	}

	// Mobile reads the finished transfer.
	req = httptest.NewRequest(http.MethodGet, "/api/devices/dev1/transfers/"+id, nil)
	req.SetPathValue("id", "dev1")
	req.SetPathValue("tid", id)
	req.Header.Set("Authorization", "Bearer mobile-token")
	rec = httptest.NewRecorder()
	s.admin(s.deviceTransferGet)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mobile get status = %d body = %s", rec.Code, rec.Body.String())
	}
	var view map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	if view["state"] != transferReady {
		t.Fatalf("state = %v, want ready", view["state"])
	}

	req = httptest.NewRequest(http.MethodGet, "/api/devices/dev1/transfers/"+id+"/content", nil)
	req.SetPathValue("id", "dev1")
	req.SetPathValue("tid", id)
	req.Header.Set("Authorization", "Bearer mobile-token")
	rec = httptest.NewRecorder()
	s.admin(s.deviceTransferContent)(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "abcdef" {
		t.Fatalf("content status = %d body = %q", rec.Code, rec.Body.String())
	}
}

func TestTransferRoutesPhoneToComputerEnqueuesImport(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	transfers, err := NewTransferStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dev := &Device{ID: "dev1", Name: "Mac", Token: "agent-token", MobileTokens: []string{"mobile-token"}, Paired: true, Online: true, LastSeen: time.Now()}
	store.Add(dev)
	s := &Server{store: store, transfers: transfers, key: "admin"}

	req := httptest.NewRequest(http.MethodPost, "/api/devices/dev1/transfers", strings.NewReader(`{"direction":"to_computer","name":"phone.jpg","size":3,"mime":"image/jpeg","target":"AthenaAktarim"}`))
	req.SetPathValue("id", "dev1")
	req.Header.Set("Authorization", "Bearer mobile-token")
	rec := httptest.NewRecorder()
	s.admin(s.deviceTransferCreate)(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id, _ := created["id"].(string)

	req = httptest.NewRequest(http.MethodPost, "/chunk", strings.NewReader("xyz"))
	req.SetPathValue("id", "dev1")
	req.SetPathValue("tid", id)
	req.Header.Set("Authorization", "Bearer mobile-token")
	rec = httptest.NewRecorder()
	s.admin(s.deviceTransferWrite)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chunk status = %d body = %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/complete", strings.NewReader(`{"size":3}`))
	req.SetPathValue("id", "dev1")
	req.SetPathValue("tid", id)
	req.Header.Set("Authorization", "Bearer mobile-token")
	rec = httptest.NewRecorder()
	s.admin(s.deviceTransferComplete)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete status = %d body = %s", rec.Code, rec.Body.String())
	}
	store.mu.Lock()
	pending := append([]*Command(nil), store.Pending["dev1"]...)
	store.mu.Unlock()
	if len(pending) == 0 || pending[len(pending)-1].Action != "fs_import" {
		t.Fatalf("expected fs_import enqueued, got %+v", pending)
	}
	if pending[len(pending)-1].Params["transfer_id"] != id {
		t.Fatalf("transfer_id = %v, want %s", pending[len(pending)-1].Params["transfer_id"], id)
	}
}
