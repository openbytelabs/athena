package main

import (
	"testing"
	"time"
)

func TestAudioListenerWindow(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	if store.AudioListenerActive("dev1", time.Minute) {
		t.Fatal("listener should not be active before the phone pulls audio")
	}
	store.TouchAudioListener("dev1")
	if !store.AudioListenerActive("dev1", time.Minute) {
		t.Fatal("listener should be active right after a pull")
	}
	if store.AudioListenerActive("dev2", time.Minute) {
		t.Fatal("only the pulling device should count as a listener")
	}
}

func TestWaitAudioUpWakesOnChunk(t *testing.T) {
	store, err := NewStore(t.TempDir() + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		store.PushAudioUp("dev1", "cGluZw==")
	}()
	start := time.Now()
	seq, chunks := store.WaitAudioUp("dev1", 0, time.Second)
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("long poll did not wake promptly: %s", time.Since(start))
	}
	if seq != 1 || len(chunks) != 1 || chunks[0] != "cGluZw==" {
		t.Fatalf("seq = %d chunks = %v", seq, chunks)
	}
	if _, more := store.WaitAudioUp("dev1", seq, 50*time.Millisecond); len(more) != 0 {
		t.Fatalf("unexpected extra chunks: %v", more)
	}
}
