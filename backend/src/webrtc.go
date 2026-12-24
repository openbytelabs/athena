package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"

	wincompat "athena/backend/windows"
)

type rtcSession struct {
	id        string
	pc        *webrtc.PeerConnection
	cancel    context.CancelFunc
	startOnce sync.Once
}

func (r *remoteRuntime) signalWSURL() string {
	r.mu.Lock()
	server := r.server
	r.mu.Unlock()
	if strings.HasPrefix(server, "https://") {
		server = "wss://" + strings.TrimPrefix(server, "https://")
	} else if strings.HasPrefix(server, "http://") {
		server = "ws://" + strings.TrimPrefix(server, "http://")
	}
	return strings.TrimRight(server, "/") + "/api/agent/signal"
}

func (r *remoteRuntime) rtcConnSnapshot() *websocket.Conn {
	r.rtcMu.Lock()
	defer r.rtcMu.Unlock()
	return r.rtcConn
}

func (r *remoteRuntime) setRTCConn(conn *websocket.Conn) {
	r.rtcMu.Lock()
	r.rtcConn = conn
	r.rtcMu.Unlock()
}

func (r *remoteRuntime) sendSignal(v any) error {
	conn := r.rtcConnSnapshot()
	if conn == nil {
		return fmt.Errorf("signal connection closed")
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	r.rtcWriteMu.Lock()
	defer r.rtcWriteMu.Unlock()
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return conn.WriteMessage(websocket.TextMessage, data)
}

func (r *remoteRuntime) dialSignal(ctx context.Context, token string) (*websocket.Conn, error) {
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.DialContext(ctx, r.signalWSURL(), header)
	return conn, err
}

func (r *remoteRuntime) webrtcSignalLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		token, _, paired := r.session()
		if token == "" || !paired {
			sleepContext(ctx, 2*time.Second)
			continue
		}
		conn, err := r.dialSignal(ctx, token)
		if err != nil {
			sleepContext(ctx, 3*time.Second)
			continue
		}
		r.setRTCConn(conn)
		r.readSignalLoop(ctx, conn)
		r.closeRTCSession("")
		r.setRTCConn(nil)
		conn.Close()
		sleepContext(ctx, 1*time.Second)
	}
}

func (r *remoteRuntime) readSignalLoop(ctx context.Context, conn *websocket.Conn) {
	conn.SetReadLimit(256 << 10)
	for {
		if ctx.Err() != nil {
			return
		}
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		r.handleSignalMessage(ctx, data)
	}
}

func (r *remoteRuntime) handleSignalMessage(ctx context.Context, data []byte) {
	var msg map[string]any
	if json.Unmarshal(data, &msg) != nil {
		return
	}
	sessionID := remoteString(msg, "session")
	switch remoteString(msg, "type") {
	case "viewer_disconnected":
		r.closeRTCSession(sessionID)
	case "sdp":
		r.handleRTCOffer(ctx, sessionID, msg)
	case "ice":
		r.addRTCIce(sessionID, msg)
	}
}

func (r *remoteRuntime) addRTCIce(sessionID string, msg map[string]any) {
	r.rtcMu.Lock()
	sess := r.rtcSess
	r.rtcMu.Unlock()
	if sess == nil || sess.id != sessionID || sess.pc == nil {
		return
	}
	candidate := remoteString(msg, "candidate")
	if candidate == "" {
		return
	}
	init := webrtc.ICECandidateInit{Candidate: candidate}
	if mid := remoteString(msg, "sdpMid"); mid != "" {
		init.SDPMid = &mid
	}
	if v, ok := msg["sdpMLineIndex"].(float64); ok {
		index := uint16(v)
		init.SDPMLineIndex = &index
	}
	_ = sess.pc.AddICECandidate(init)
}

func (r *remoteRuntime) setRTCSession(sess *rtcSession) {
	r.rtcMu.Lock()
	old := r.rtcSess
	r.rtcSess = sess
	r.rtcMu.Unlock()
	if old != nil && old != sess {
		old.cancel()
		_ = old.pc.Close()
	}
}

func (r *remoteRuntime) closeRTCSession(sessionID string) {
	r.rtcMu.Lock()
	sess := r.rtcSess
	if sess != nil && (sessionID == "" || sess.id == sessionID) {
		r.rtcSess = nil
	} else {
		sess = nil
	}
	r.rtcMu.Unlock()
	if sess != nil {
		sess.cancel()
		_ = sess.pc.Close()
	}
}

func (r *remoteRuntime) currentRTCSession(sessionID string) *rtcSession {
	r.rtcMu.Lock()
	defer r.rtcMu.Unlock()
	if r.rtcSess != nil && r.rtcSess.id == sessionID {
		return r.rtcSess
	}
	return nil
}

func (r *remoteRuntime) handleRTCOffer(ctx context.Context, sessionID string, msg map[string]any) {
	if sessionID == "" {
		return
	}
	rawSDP, ok := msg["sdp"]
	if !ok {
		return
	}
	raw, err := json.Marshal(rawSDP)
	if err != nil {
		return
	}
	var offer webrtc.SessionDescription
	if json.Unmarshal(raw, &offer) != nil {
		return
	}
	r.closeRTCSession("")
	mediaEngine := &webrtc.MediaEngine{}
	if err := mediaEngine.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:     webrtc.MimeTypeH264,
			ClockRate:    90000,
			SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42001f",
			RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "ccm", Parameter: "fir"}},
		},
		PayloadType: 96,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		return
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(mediaEngine))
	config := webrtc.Configuration{ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}}}
	pc, err := api.NewPeerConnection(config)
	if err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		return
	}
	sessCtx, cancel := context.WithCancel(ctx)
	sess := &rtcSession{id: sessionID, pc: pc, cancel: cancel}
	r.setRTCSession(sess)
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{
		MimeType:  webrtc.MimeTypeH264,
		ClockRate: 90000,
	}, "video", "athena-screen")
	if err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	if _, err := pc.AddTrack(track); err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	pc.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		_ = r.sendSignal(map[string]any{"type": "ice", "session": sessionID, "candidate": candidate.ToJSON().Candidate, "sdpMid": "0", "sdpMLineIndex": 0})
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(message webrtc.DataChannelMessage) {
			r.handleRTCControl(sessCtx, message.Data)
		})
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			sess.startOnce.Do(func() {
				go r.capturePublish(sessCtx, sessionID, track)
			})
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			r.closeRTCSession(sessionID)
		}
	})
	if err := pc.SetRemoteDescription(offer); err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	select {
	case <-webrtc.GatheringCompletePromise(pc):
	case <-time.After(5 * time.Second):
	case <-sessCtx.Done():
		return
	}
	if r.currentRTCSession(sessionID) == nil {
		return
	}
	local := pc.LocalDescription()
	if local == nil {
		r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": "answer olusturulamadi"})
		r.closeRTCSession(sessionID)
		return
	}
	if err := r.sendSignal(map[string]any{"type": "sdp", "session": sessionID, "sdp": local}); err != nil {
		r.closeRTCSession(sessionID)
	}
}

func (r *remoteRuntime) handleRTCControl(ctx context.Context, raw []byte) {
	var msg map[string]any
	if json.Unmarshal(raw, &msg) != nil {
		return
	}
	switch remoteString(msg, "t") {
	case "mouse":
		x, hasX := remoteFloat(msg, "x")
		y, hasY := remoteFloat(msg, "y")
		if !hasX || !hasY {
			return
		}
		r.queueMove(ctx, "", remoteMoveJob{params: map[string]any{"action": "move", "x": x, "y": y}})
	case "click":
		x, hasX := remoteFloat(msg, "x")
		y, hasY := remoteFloat(msg, "y")
		if !hasX || !hasY {
			return
		}
		action := "click"
		if remoteString(msg, "button") == "right" {
			action = "right"
		}
		params := map[string]any{"action": action, "x": x, "y": y, "button": remoteString(msg, "button")}
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			_, _, _ = r.execute(cctx, "click", params)
		}()
	case "scroll":
		params := map[string]any{"delta": remoteInt(msg, "delta", 0)}
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			_, _, _ = r.execute(cctx, "scroll", params)
		}()
	case "key":
		params := map[string]any{"key": remoteString(msg, "key"), "modifiers": msg["modifiers"]}
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			_, _, _ = r.execute(cctx, "key", params)
		}()
	case "type":
		params := map[string]any{"text": remoteString(msg, "text")}
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			_, _, _ = r.execute(cctx, "type", params)
		}()
	}
}

type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if c.buf.Len() < c.max {
		remain := c.max - c.buf.Len()
		if len(p) > remain {
			p = p[:remain]
		}
		c.buf.Write(p)
	}
	return n, nil
}

func (c *cappedBuffer) String() string {
	return c.buf.String()
}

func parseMacCaptureIndex(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "Capture screen") {
			continue
		}
		space := strings.Index(line, "Capture")
		prefix := strings.TrimSpace(line[:space])
		open := strings.LastIndex(prefix, "[")
		closeIdx := strings.Index(prefix[open:], "]")
		if open >= 0 && closeIdx > 0 {
			value := strings.TrimSpace(prefix[open+1 : open+closeIdx])
			if value != "" {
				fields := strings.Fields(value)
				return fields[len(fields)-1]
			}
		}
	}
	return ""
}

func macCaptureDeviceIndex(ctx context.Context, ffmpegPath string) string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, ffmpegPath, "-f", "avfoundation", "-list_devices", "true", "-i", "").CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	return parseMacCaptureIndex(string(out))
}

func captureArgs(goos, macIndex string, width int) []string {
	var input []string
	switch goos {
	case "darwin":
		if macIndex == "" {
			macIndex = "1"
		}
		input = []string{"-f", "avfoundation", "-framerate", "30", "-capture_cursor", "1", "-i", macIndex + ":none"}
	case "windows":
		input = []string{"-f", "gdigrab", "-framerate", "30", "-i", "desktop"}
	case "linux":
		display := os.Getenv("DISPLAY")
		if display == "" {
			display = ":0.0"
		}
		input = []string{"-f", "x11grab", "-framerate", "30", "-i", display}
	default:
		return nil
	}
	if width <= 0 {
		width = 1280
	}
	args := []string{"-hide_banner", "-loglevel", "error"}
	args = append(args, input...)
	args = append(args,
		"-an",
		"-vf", fmt.Sprintf("scale=%d:-2,fps=30", width),
		"-c:v", "libx264",
		"-preset", "ultrafast",
		"-tune", "zerolatency",
		"-pix_fmt", "yuv420p",
		"-profile:v", "baseline",
		"-b:v", "2500k",
		"-maxrate", "3000k",
		"-bufsize", "6000k",
		"-g", "30",
		"-x264-params", "aud=1",
		"-f", "h264",
		"pipe:1",
	)
	return args
}

func (r *remoteRuntime) capturePublish(ctx context.Context, sessionID string, track *webrtc.TrackLocalStaticSample) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		_ = r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": "ffmpeg bulunamadı"})
		r.closeRTCSession(sessionID)
		return
	}
	width := 1280
	if runtime.GOOS == "darwin" {
		if info, ierr := macScreenInfo(ctx); ierr == nil && info.Width > 0 {
			width = info.Width
			if width > 1280 {
				width = 1280
			}
		}
	}
	macIndex := "1"
	if runtime.GOOS == "darwin" {
		if idx := macCaptureDeviceIndex(ctx, ffmpegPath); idx != "" {
			macIndex = idx
		}
	}
	args := captureArgs(runtime.GOOS, macIndex, width)
	if args == nil {
		_ = r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": "ekran yakalama bu sistemde desteklenmiyor"})
		r.closeRTCSession(sessionID)
		return
	}
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	if runtime.GOOS == "windows" {
		wincompat.HideWindow(cmd)
	}
	errBuf := &cappedBuffer{max: 8192}
	cmd.Stderr = errBuf
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	if err := cmd.Start(); err != nil {
		_ = r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": err.Error()})
		r.closeRTCSession(sessionID)
		return
	}
	splitter := &annexBSplitter{}
	buf := make([]byte, 32<<10)
	for {
		n, rerr := stdout.Read(buf)
		if n > 0 {
			for _, au := range splitter.feed(buf[:n]) {
				if werr := track.WriteSample(media.Sample{Data: au, Duration: 33 * time.Millisecond}); werr != nil {
					return
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	for _, au := range splitter.flush() {
		_ = track.WriteSample(media.Sample{Data: au, Duration: 33 * time.Millisecond})
	}
	_ = cmd.Wait()
	if ctx.Err() == nil {
		detail := strings.TrimSpace(errBuf.String())
		if detail == "" {
			detail = "ekran yakalama başlatılamadı"
		}
		_ = r.sendSignal(map[string]any{"type": "error", "session": sessionID, "message": truncateRunes(detail, 200)})
		r.closeRTCSession(sessionID)
	}
}

type annexBSplitter struct {
	buf      []byte
	cur      [][]byte
	hasSlice bool
}

func annexBStartCodes(b []byte) []int {
	var pos []int
	for i := 0; i+2 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			pos = append(pos, i)
		}
	}
	return pos
}

func (s *annexBSplitter) addSegment(seg []byte) ([]byte, bool) {
	if len(seg) < 4 {
		return nil, false
	}
	nalType := seg[3] & 0x1f
	boundary := (nalType == 9 || nalType == 7) && s.hasSlice
	var out []byte
	done := false
	if boundary {
		out = bytes.Join(s.cur, nil)
		done = true
		s.cur = nil
		s.hasSlice = false
	}
	s.cur = append(s.cur, seg)
	if nalType == 1 || nalType == 5 {
		s.hasSlice = true
	}
	return out, done
}

func (s *annexBSplitter) feed(chunk []byte) [][]byte {
	s.buf = append(s.buf, chunk...)
	pos := annexBStartCodes(s.buf)
	if len(pos) == 0 {
		if len(s.buf) > 3 {
			s.buf = append([]byte(nil), s.buf[len(s.buf)-3:]...)
		}
		return nil
	}
	if pos[0] > 0 {
		s.buf = append([]byte(nil), s.buf[pos[0]:]...)
		pos = annexBStartCodes(s.buf)
	}
	var out [][]byte
	for i := 0; i+1 < len(pos); i++ {
		seg := append([]byte(nil), s.buf[pos[i]:pos[i+1]]...)
		if au, done := s.addSegment(seg); done {
			out = append(out, au)
		}
	}
	s.buf = append([]byte(nil), s.buf[pos[len(pos)-1]:]...)
	return out
}

func (s *annexBSplitter) flush() [][]byte {
	var out [][]byte
	if len(s.buf) > 0 {
		pos := annexBStartCodes(s.buf)
		if len(pos) > 0 {
			rest := append([]byte(nil), s.buf[pos[0]:]...)
			s.buf = nil
			if au, done := s.addSegment(rest); done {
				out = append(out, au)
			}
		} else {
			s.buf = nil
		}
	}
	if len(s.cur) > 0 {
		out = append(out, bytes.Join(s.cur, nil))
		s.cur = nil
		s.hasSlice = false
	}
	return out
}

type remoteMoveJob struct {
	params map[string]any
}

func remoteMouseMove(params map[string]any) bool {
	if remoteBool(params, "click") {
		return false
	}
	switch strings.ToLower(remoteString(params, "action")) {
	case "", "move":
		return true
	}
	return false
}

func (r *remoteRuntime) queueMove(ctx context.Context, sessionID string, job remoteMoveJob) {
	if r.moveCh == nil {
		return
	}
	select {
	case r.moveCh <- job:
		return
	default:
	}
	select {
	case <-r.moveCh:
	default:
	}
	select {
	case r.moveCh <- job:
	default:
	}
}

func (r *remoteRuntime) moveWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-r.moveCh:
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_, _, _ = r.execute(cctx, "mouse", job.params)
			cancel()
		}
	}
}
