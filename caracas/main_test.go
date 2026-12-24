package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTailscaleIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"100.64.0.1", true},
		{"100.114.173.121", true},
		{"100.127.255.255", true},
		{"100.128.0.1", false},
		{"8.8.8.8", false},
		{"192.168.1.10", false},
		{"fd7a:115c:a1e0::f739:ad7a", true},
		{"fd7b:115c:a1e0::1", false},
	}
	for _, c := range cases {
		if got := tailscaleIP(net.ParseIP(c.ip)); got != c.want {
			t.Errorf("tailscaleIP(%s) = %v, want %v", c.ip, got, c.want)
		}
	}
}

func TestClientIPUsesForwardedHeadersOnlyFromProxy(t *testing.T) {
	proxy := &http.Request{
		RemoteAddr: "127.0.0.1:51234",
		Header:     http.Header{"X-Forwarded-For": {"100.64.0.5, 10.0.0.1"}},
	}
	if got := clientIP(proxy); got != "100.64.0.5" {
		t.Fatalf("proxied client IP = %q, want 100.64.0.5", got)
	}

	realIP := &http.Request{
		RemoteAddr: "172.18.0.4:40000",
		Header:     http.Header{},
	}
	realIP.Header.Set("X-Real-IP", "100.64.0.6")
	if got := clientIP(realIP); got != "100.64.0.6" {
		t.Fatalf("real IP = %q, want 100.64.0.6", got)
	}

	direct := &http.Request{
		RemoteAddr: "203.0.113.9:12345",
		Header:     http.Header{"X-Forwarded-For": {"100.64.0.5"}},
	}
	if got := clientIP(direct); got != "203.0.113.9" {
		t.Fatalf("direct client IP = %q, want 203.0.113.9", got)
	}
}

func TestNetworkGuard(t *testing.T) {
	next := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}

	off := &Server{tailscaleOnly: false}
	rec := httptest.NewRecorder()
	off.networkGuard(next)(rec, &http.Request{
		RemoteAddr: "203.0.113.9:12345",
		Header:     http.Header{},
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("guard off status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	on := &Server{tailscaleOnly: true}
	rec = httptest.NewRecorder()
	on.networkGuard(next)(rec, &http.Request{
		RemoteAddr: "127.0.0.1:51234",
		Header:     http.Header{"X-Forwarded-For": {"203.0.113.9"}},
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guard on public status = %d, want %d", rec.Code, http.StatusForbidden)
	}

	rec = httptest.NewRecorder()
	on.networkGuard(next)(rec, &http.Request{
		RemoteAddr: "127.0.0.1:51234",
		Header:     http.Header{"X-Forwarded-For": {"100.64.0.5"}},
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("guard on tailnet status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}
