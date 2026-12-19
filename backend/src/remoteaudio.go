package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type remoteAudioStatus struct {
	MicAllowed   bool   `json:"mic_allowed"`
	PhoneAllowed bool   `json:"phone_allowed"`
	MicActive    bool   `json:"mic_active"`
	PhoneActive  bool   `json:"phone_active"`
	MicChunks    int    `json:"mic_chunks"`
	PhoneChunks  int    `json:"phone_chunks"`
	MicAt        int64  `json:"mic_at"`
	PhoneAt      int64  `json:"phone_at"`
	MicError     string `json:"mic_error,omitempty"`
}

func (r *remoteRuntime) audioSnapshot() remoteAudioStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	status := remoteAudioStatus{
		MicAllowed:   r.micAllowed,
		PhoneAllowed: r.phoneAllowed,
		MicChunks:    r.micChunks,
		PhoneChunks:  r.phoneChunks,
		MicError:     r.micErr,
	}
	if !r.micLast.IsZero() {
		status.MicAt = r.micLast.Unix()
		status.MicActive = r.micAllowed && now.Sub(r.micLast) < 2*time.Second
	}
	if !r.phoneLast.IsZero() {
		status.PhoneAt = r.phoneLast.Unix()
		status.PhoneActive = r.phoneAllowed && now.Sub(r.phoneLast) < 2*time.Second
	}
	return status
}

func (r *remoteRuntime) setMicError(message string) {
	r.mu.Lock()
	r.micErr = message
	r.mu.Unlock()
}

func (r *remoteRuntime) setAudioPolicy(mic, phone bool) error {
	r.mu.Lock()
	r.micAllowed = mic
	r.phoneAllowed = phone
	r.audioSynced = false
	if !mic {
		r.micErr = ""
	}
	if !phone {
		r.audioChunks = nil
	}
	r.save()
	r.mu.Unlock()
	r.mu.Lock()
	ctx := r.ctx
	r.mu.Unlock()
	if ctx == nil {
		return nil
	}
	if err := r.syncAudioPolicy(ctx); err != nil {
		if r.log != nil {
			r.log.Warn("audio policy sync", "error", err)
		}
	}
	return nil
}

func (r *remoteRuntime) syncAudioPolicy(ctx context.Context) error {
	token, _, paired := r.session()
	if token == "" || !paired {
		return nil
	}
	r.mu.Lock()
	mic := r.micAllowed
	phone := r.phoneAllowed
	r.mu.Unlock()
	_, err := r.post(ctx, "/api/agent/audio/policy", map[string]any{
		"up":   phone,
		"down": mic,
	}, token, 20*time.Second)
	if err == nil {
		r.mu.Lock()
		r.audioSynced = true
		r.mu.Unlock()
	}
	return err
}

func (r *remoteRuntime) pushMicChunk(ctx context.Context, chunk string) error {
	chunk = strings.TrimSpace(chunk)
	if chunk == "" {
		return nil
	}
	if len(chunk) > 256<<10 {
		return fmt.Errorf("ses parçası çok büyük")
	}
	r.mu.Lock()
	allowed := r.micAllowed
	r.mu.Unlock()
	if !allowed {
		return fmt.Errorf("bilgisayarda mikrofon paylaşımı kapalı")
	}
	token, _, paired := r.session()
	if token == "" || !paired {
		return fmt.Errorf("eşleştirme gerekli")
	}
	wire := chunk
	if raw, err := base64.StdEncoding.DecodeString(chunk); err == nil && len(raw) > 0 {
		if enc, done := r.e2eEncrypt(raw); done {
			wire = base64.StdEncoding.EncodeToString(enc)
		}
	}
	if _, err := r.post(ctx, "/api/audio", map[string]any{"chunk": wire}, token, 15*time.Second); err != nil {
		return err
	}
	r.mu.Lock()
	r.micLast = time.Now()
	r.micChunks++
	r.mu.Unlock()
	return nil
}

func (r *remoteRuntime) phoneAudioSince(after int) (int, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	start := after
	if start < 0 {
		start = 0
	}
	if start > len(r.audioChunks) {
		start = len(r.audioChunks)
	}
	out := make([]string, len(r.audioChunks)-start)
	copy(out, r.audioChunks[start:])
	return r.audioSeq, out
}

func (r *remoteRuntime) audioLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		allowed := r.phoneAllowed
		seq := r.audioSeq
		r.mu.Unlock()
		if !allowed {
			desktopAudio.stopPlayer()
			sleepContext(ctx, 800*time.Millisecond)
			continue
		}
		token, _, paired := r.session()
		if token == "" || !paired {
			desktopAudio.stopPlayer()
			sleepContext(ctx, 2*time.Second)
			continue
		}
		out, err := r.get(ctx, fmt.Sprintf("/api/agent/audio?after=%d&wait=20", seq), token, 26*time.Second)
		if err != nil {
			if ctx.Err() == nil {
				sleepContext(ctx, 2*time.Second)
			}
			continue
		}
		if up, ok := out["up"].(bool); ok && !up {
			sleepContext(ctx, 2*time.Second)
			continue
		}
		next := int(remoteInt64(out["seq"]))
		var chunks []string
		if raw, ok := out["chunks"].([]any); ok {
			for _, item := range raw {
				if value, ok := item.(string); ok && strings.TrimSpace(value) != "" {
					chunks = append(chunks, value)
				}
			}
		}
		if len(chunks) > 0 {
			if err := desktopAudio.ensurePlayer(); err != nil {
				desktopAudio.warn(err)
			}
			for _, chunk := range chunks {
				if data, err := base64.StdEncoding.DecodeString(chunk); err == nil && len(data) > 0 {
					if plain, done := r.e2eDecrypt(data); done {
						data = plain
					}
					desktopAudio.writePCM(data)
				}
			}
			r.mu.Lock()
			r.audioChunks = append(r.audioChunks, chunks...)
			if len(r.audioChunks) > 60 {
				r.audioChunks = r.audioChunks[len(r.audioChunks)-60:]
			}
			r.audioSeq = next
			r.phoneLast = time.Now()
			r.phoneChunks += len(chunks)
			r.mu.Unlock()
		} else {
			r.mu.Lock()
			r.audioSeq = next
			idle := !r.phoneLast.IsZero() && time.Since(r.phoneLast) > 15*time.Second
			r.mu.Unlock()
			if idle {
				desktopAudio.stopPlayer()
			}
		}
	}
}

func (s *Server) handleRemoteAudioStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeJSON(w, 200, remoteAudioStatus{})
		return
	}
	writeJSON(w, 200, s.remote.audioSnapshot())
}

func (s *Server) handleRemoteAudioPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeErr(w, 409, "uzaktan kontrol kapalı")
		return
	}
	var in struct {
		Mic   *bool `json:"mic"`
		Phone *bool `json:"phone"`
	}
	if !decodeJSON(w, r, 4<<10, &in) {
		return
	}
	snap := s.remote.audioSnapshot()
	mic := snap.MicAllowed
	phone := snap.PhoneAllowed
	if in.Mic != nil {
		mic = *in.Mic
	}
	if in.Phone != nil {
		phone = *in.Phone
	}
	if err := s.remote.setAudioPolicy(mic, phone); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, s.remote.audioSnapshot())
}

func (s *Server) handleRemoteMicChunk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeErr(w, 409, "uzaktan kontrol kapalı")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	var in struct {
		Chunk string `json:"chunk"`
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(body, &in) != nil {
		writeErr(w, 400, "ses parçası okunamadı")
		return
	}
	if err := s.remote.pushMicChunk(r.Context(), in.Chunk); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemotePhoneAudio(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeJSON(w, 200, map[string]any{"seq": 0, "chunks": []string{}})
		return
	}
	after, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("after")))
	seq, chunks := s.remote.phoneAudioSince(after)
	if chunks == nil {
		chunks = []string{}
	}
	writeJSON(w, 200, map[string]any{"seq": seq, "chunks": chunks})
}
