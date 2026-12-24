package main

import (
	"context"
	"crypto/subtle"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type contextKey string

const mobileDeviceKey contextKey = "mobile_device_id"

type Server struct {
	store            *Store
	transfers        *TransferStore
	key              string
	tailscaleOnly    bool
	openRegistration bool
	pusher           *Pusher
	claims           *claimLimiter
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	store, err := NewStore(env("CARACAS_DATA", "data.json"))
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	transfers, err := NewTransferStore(transferDir(env("CARACAS_DATA", "data.json")))
	if err != nil {
		log.Fatalf("transfer store: %v", err)
	}
	// The Tailscale guard is opt-in. The public deployment is served through
	// Cloudflare/Caddy, which forwards the client's public IP, so a default-on
	// guard would reject every request even when the client is on the tailnet.
	s := &Server{
		store:            store,
		transfers:        transfers,
		key:              env("CARACAS_KEY", "caracas"),
		tailscaleOnly:    env("CARACAS_TAILSCALE_ONLY", "false") == "true",
		openRegistration: env("CARACAS_OPEN_REGISTRATION", "false") == "true",
		pusher:           newPusher(),
		claims:           newClaimLimiter(),
	}
	go s.watchOffline()
	go transfers.CleanupLoop()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "time": time.Now().UTC()})
	})
	mux.HandleFunc("POST /api/register", s.networkGuard(s.register))
	mux.HandleFunc("POST /api/agent/pair", s.networkGuard(s.pairStart))
	mux.HandleFunc("GET /api/agent/status", s.networkGuard(s.agent(s.agentStatus)))
	mux.HandleFunc("POST /api/heartbeat", s.networkGuard(s.agent(s.heartbeat)))
	mux.HandleFunc("POST /api/poll", s.networkGuard(s.agent(s.poll)))
	mux.HandleFunc("POST /api/result", s.networkGuard(s.agent(s.commandResult)))
	mux.HandleFunc("POST /api/agent/offline", s.networkGuard(s.agent(s.agentOffline)))
	mux.HandleFunc("POST /api/audio", s.networkGuard(s.agent(s.audioChunk)))
	mux.HandleFunc("POST /api/agent/frame", s.networkGuard(s.agent(s.framePush)))
	mux.HandleFunc("GET /api/agent/frame", s.networkGuard(s.agent(s.frameStatus)))
	mux.HandleFunc("GET /api/agent/stream", s.networkGuard(s.agent(s.agentStream)))
	mux.HandleFunc("GET /api/devices/{id}/stream", s.admin(s.viewerStream))
	mux.HandleFunc("GET /api/agent/signal", s.networkGuard(s.agent(s.agentSignal)))
	mux.HandleFunc("GET /api/devices/{id}/signal", s.networkGuard(s.viewerSignal))
	mux.HandleFunc("GET /viewer/{id}", s.networkGuard(s.viewerPage))
	mux.HandleFunc("GET /api/agent/audio", s.networkGuard(s.agent(s.agentAudioFeed)))
	mux.HandleFunc("GET /api/agent/audio/listener", s.networkGuard(s.agent(s.agentAudioListener)))
	mux.HandleFunc("POST /api/agent/audio/policy", s.networkGuard(s.agent(s.agentAudioPolicy)))
	mux.HandleFunc("POST /api/agent/transfers", s.networkGuard(s.agent(s.agentTransferCreate)))
	mux.HandleFunc("GET /api/agent/transfers/{id}", s.networkGuard(s.agent(s.agentTransferGet)))
	mux.HandleFunc("POST /api/agent/transfers/{id}/chunk", s.networkGuard(s.agent(s.agentTransferWrite)))
	mux.HandleFunc("POST /api/agent/transfers/{id}/complete", s.networkGuard(s.agent(s.agentTransferComplete)))
	mux.HandleFunc("GET /api/agent/transfers/{id}/content", s.networkGuard(s.agent(s.agentTransferContent)))
	mux.HandleFunc("POST /api/agent/transfers/{id}/status", s.networkGuard(s.agent(s.agentTransferStatus)))
	mux.HandleFunc("DELETE /api/agent/transfers/{id}", s.networkGuard(s.agent(s.agentTransferDelete)))
	mux.HandleFunc("POST /api/pair/claim", s.networkGuard(s.pairClaim))
	mux.HandleFunc("POST /api/pair/revoke", s.admin(s.pairRevoke))
	mux.HandleFunc("GET /api/devices", s.admin(s.listDevices))
	mux.HandleFunc("POST /api/devices", s.admin(s.addDevice))
	mux.HandleFunc("DELETE /api/devices/{id}", s.admin(s.deleteDevice))
	mux.HandleFunc("POST /api/devices/{id}/command", s.admin(s.sendCommand))
	mux.HandleFunc("GET /api/devices/{id}/frame", s.admin(s.frame))
	mux.HandleFunc("GET /api/devices/{id}/apps", s.admin(s.apps))
	mux.HandleFunc("GET /api/devices/{id}/screen", s.admin(s.screen))
	mux.HandleFunc("GET /api/devices/{id}/audio", s.admin(s.audioFeed))
	mux.HandleFunc("POST /api/devices/{id}/audio", s.admin(s.deviceAudioUpload))
	mux.HandleFunc("GET /api/devices/{id}/audio/status", s.admin(s.deviceAudioStatus))
	mux.HandleFunc("GET /api/devices/{id}/transfers", s.admin(s.deviceTransferList))
	mux.HandleFunc("POST /api/devices/{id}/transfers", s.admin(s.deviceTransferCreate))
	mux.HandleFunc("GET /api/devices/{id}/transfers/{tid}", s.admin(s.deviceTransferGet))
	mux.HandleFunc("POST /api/devices/{id}/transfers/{tid}/chunk", s.admin(s.deviceTransferWrite))
	mux.HandleFunc("POST /api/devices/{id}/transfers/{tid}/complete", s.admin(s.deviceTransferComplete))
	mux.HandleFunc("GET /api/devices/{id}/transfers/{tid}/content", s.admin(s.deviceTransferContent))
	mux.HandleFunc("DELETE /api/devices/{id}/transfers/{tid}", s.admin(s.deviceTransferDelete))
	mux.HandleFunc("GET /api/commands/{id}", s.admin(s.getCommand))
	mux.HandleFunc("GET /api/notifications", s.admin(s.notifications))
	mux.HandleFunc("POST /api/push", s.admin(s.registerPush))
	addr := env("CARACAS_ADDR", ":6060")
	log.Printf("caracas backend listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, logRequests(mux)))
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if time.Since(start) > 2*time.Second {
			log.Printf("slow %s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.Trim(r.RemoteAddr, "[]")
	}
	// Forwarded headers are only meaningful when the request comes from a
	// local reverse proxy (Caddy in the same host or Docker network). Any
	// other peer could spoof them and bypass the tailscale-only guard.
	if peer := net.ParseIP(host); peer != nil && (peer.IsLoopback() || peer.IsPrivate()) {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			return strings.TrimSpace(strings.Split(f, ",")[0])
		}
		if f := r.Header.Get("X-Real-IP"); f != "" {
			return strings.TrimSpace(f)
		}
	}
	return host
}

func tailscaleIP(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	_, cg, _ := net.ParseCIDR("fd7a:115c:a1e0::/48")
	return cg.Contains(ip)
}

func (s *Server) networkGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.tailscaleOnly && !tailscaleIP(net.ParseIP(clientIP(r))) {
			writeJSON(w, 403, map[string]string{"error": "tailscale network required", "hint": "connect through the server tailscale address or set CARACAS_TAILSCALE_ONLY=false"})
			return
		}
		next(w, r)
	}
}

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return s.networkGuard(func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r)
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.key)) == 1 {
			next(w, r)
			return
		}
		if d := s.store.ByMobileToken(token); d != nil {
			ctx := context.WithValue(r.Context(), mobileDeviceKey, d.ID)
			next(w, r.WithContext(ctx))
			return
		}
		writeErr(w, 401, "unauthorized")
	})
}

func mobileDeviceID(r *http.Request) string {
	v, _ := r.Context().Value(mobileDeviceKey).(string)
	return v
}

func (s *Server) deviceAllowed(r *http.Request, deviceID string) bool {
	own := mobileDeviceID(r)
	return own == "" || own == deviceID
}

func (s *Server) agent(next func(http.ResponseWriter, *http.Request, *Device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		d := s.store.ByToken(bearer(r))
		if d == nil {
			writeErr(w, 401, "unknown device")
			return
		}
		next(w, r, d)
	}
}

func (s *Server) watchOffline() {
	ticker := time.NewTicker(20 * time.Second)
	for range ticker.C {
		for _, d := range s.store.SweepOffline() {
			n := s.store.AddNotice(d, "offline", d.Name+" bağlantısı kesildi")
			s.pusher.Send(n, s.store.PushTokens())
		}
	}
}
