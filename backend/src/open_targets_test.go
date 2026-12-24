package main

import (
	"context"
	"testing"
)

func TestOpenAppUnknownReturnsError(t *testing.T) {
	if _, err := OpenApp(context.Background(), "BoyleBirUygulamaYokXYZ123"); err == nil {
		t.Fatal("expected error for unknown app")
	}
}

func TestOpenURLInvalidReturnsError(t *testing.T) {
	browser, err := NewBrowser()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := browser.OpenURL(context.Background(), "http://", ""); err == nil {
		t.Fatal("expected error for invalid url")
	}
}

func TestRemoteOpenURLInvalidReturnsNotOk(t *testing.T) {
	runtime := &remoteRuntime{}
	ok, _, _ := runtime.execute(context.Background(), "open_url", map[string]any{"url": "http://"})
	if ok {
		t.Fatal("expected not ok for invalid url")
	}
}

func TestRemoteOpenAppUnknownReturnsNotOk(t *testing.T) {
	runtime := &remoteRuntime{}
	ok, _, _ := runtime.execute(context.Background(), "open_app", map[string]any{"name": "BoyleBirUygulamaYokXYZ123"})
	if ok {
		t.Fatal("expected not ok for unknown app")
	}
}
