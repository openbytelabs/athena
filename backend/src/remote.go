package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/skip2/go-qrcode"
)

type remoteState struct {
	Server       string `json:"server"`
	DeviceID     string `json:"device_id"`
	Token        string `json:"token"`
	Name         string `json:"name"`
	MicAllowed   bool   `json:"mic_allowed,omitempty"`
	PhoneAllowed bool   `json:"phone_allowed,omitempty"`
	E2EPriv      string `json:"e2e_priv,omitempty"`
}

type remoteView struct {
	Enabled    bool   `json:"enabled"`
	State      string `json:"state"`
	Server     string `json:"server"`
	DeviceID   string `json:"device_id"`
	Name       string `json:"name"`
	Paired     bool   `json:"paired"`
	Code       string `json:"code"`
	ExpiresIn  int    `json:"expires_in"`
	IP         string `json:"tailscale_ip"`
	Error      string `json:"error"`
	LastSeen   int64  `json:"last_seen"`
	QR         bool   `json:"qr"`
	Permission string `json:"permission"`
}

type remoteRuntime struct {
	log    *slog.Logger
	client *http.Client

	mu        sync.Mutex
	enabled   bool
	server    string
	name      string
	deviceID  string
	token     string
	paired    bool
	code      string
	codeUntil time.Time
	state     string
	lastErr   string
	ip        string
	lastSeen  time.Time
	started   bool
	pairWatch bool
	cancel    context.CancelFunc
	ctx       context.Context

	micAllowed   bool
	phoneAllowed bool
	micLast      time.Time
	phoneLast    time.Time
	micChunks    int
	phoneChunks  int
	audioSeq     int
	audioChunks  []string
	audioSynced  bool
	micErr       string
	moveCh       chan remoteMoveJob
	rtcMu        sync.Mutex
	rtcConn      *websocket.Conn
	rtcWriteMu   sync.Mutex
	rtcSess      *rtcSession
	pushMu       sync.Mutex
	pushRunning  bool
	pushGen      int64
	e2ePriv      *ecdh.PrivateKey
	e2eKey       []byte
	e2eMobilePub string
	e2eCheckedAt time.Time
	messageCreds func(platform string) (string, string)
}

type remoteMoveJob struct {
	id     string
	params map[string]any
}

func remoteEnvBool(key string) (bool, bool) {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "":
		return false, false
	case "0", "false", "off", "no", "kapali", "kapalı":
		return false, true
	case "1", "true", "on", "yes", "acik", "açık":
		return true, true
	}
	return false, false
}

func remoteMachineName() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("scutil", "--get", "ComputerName").Output(); err == nil {
			if name := strings.TrimSpace(string(out)); name != "" {
				return name
			}
		}
	}
	host, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(host)
}

func newRemoteRuntime(log *slog.Logger) *remoteRuntime {
	server := strings.TrimRight(strings.TrimSpace(os.Getenv("ATHENA_REMOTE_URL")), "/")
	if server == "" {
		server = "https://caracas.yigitkabak.tr"
	}
	name := strings.TrimSpace(os.Getenv("ATHENA_REMOTE_NAME"))
	if name == "" {
		name = remoteMachineName()
	}
	if name == "" {
		name = "Athena"
	}
	enabled := appModeActive
	if v, ok := remoteEnvBool("ATHENA_REMOTE"); ok {
		enabled = v
	}
	state := "disabled"
	if enabled {
		state = "connecting"
	}
	r := &remoteRuntime{
		log:     log,
		client:  &http.Client{},
		enabled: enabled,
		server:  server,
		name:    name,
		state:   state,
		moveCh:  make(chan remoteMoveJob, 1),
	}
	r.load()
	if r.e2ePriv == nil {
		if priv, err := ecdh.X25519().GenerateKey(rand.Reader); err == nil {
			r.e2ePriv = priv
			r.save()
		}
	}
	return r
}

func (r *remoteRuntime) e2ePublicB64() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.e2ePriv == nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(r.e2ePriv.PublicKey().Bytes())
}

func (r *remoteRuntime) encryptionKey() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.e2eKey) == 0 {
		return nil
	}
	key := make([]byte, len(r.e2eKey))
	copy(key, r.e2eKey)
	return key
}

func (r *remoteRuntime) setMobileE2EPub(value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	r.mu.Lock()
	if value == r.e2eMobilePub || r.e2ePriv == nil {
		r.mu.Unlock()
		return
	}
	priv := r.e2ePriv
	r.mu.Unlock()
	pubBytes, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return
	}
	pub, err := ecdh.X25519().NewPublicKey(pubBytes)
	if err != nil {
		return
	}
	shared, err := priv.ECDH(pub)
	if err != nil {
		return
	}
	key, err := hkdf.Key(sha256.New, shared, make([]byte, 32), "athena-e2e-v1", 32)
	if err != nil {
		return
	}
	r.mu.Lock()
	r.e2eMobilePub = value
	r.e2eKey = key
	r.mu.Unlock()
}

func (r *remoteRuntime) refreshE2E(ctx context.Context) {
	r.mu.Lock()
	if time.Since(r.e2eCheckedAt) < 10*time.Second {
		r.mu.Unlock()
		return
	}
	r.e2eCheckedAt = time.Now()
	r.mu.Unlock()
	token, _, paired := r.session()
	if token == "" || !paired {
		return
	}
	out, err := r.get(ctx, "/api/agent/status", token, 10*time.Second)
	if err != nil {
		return
	}
	if dev, ok := out["device"].(map[string]any); ok {
		if v, ok := dev["mobile_e2e_pub"].(string); ok {
			r.setMobileE2EPub(v)
		}
	}
}

func e2eSeal(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func e2eOpen(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, fmt.Errorf("kısa şifreli veri")
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}

func (r *remoteRuntime) e2eEncrypt(plaintext []byte) ([]byte, bool) {
	key := r.encryptionKey()
	if len(key) == 0 {
		return plaintext, false
	}
	out, err := e2eSeal(key, plaintext)
	if err != nil {
		return plaintext, false
	}
	return out, true
}

func (r *remoteRuntime) e2eDecrypt(data []byte) ([]byte, bool) {
	key := r.encryptionKey()
	if len(key) == 0 {
		return data, false
	}
	out, err := e2eOpen(key, data)
	if err != nil {
		return data, false
	}
	return out, true
}

func remotePath() string {
	dir := dataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "remote.json")
}

func (r *remoteRuntime) load() {
	path := remotePath()
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var saved remoteState
	if json.Unmarshal(raw, &saved) != nil {
		return
	}
	if saved.Server != "" && saved.Server != r.server {
		return
	}
	if saved.Name != "" {
		r.name = saved.Name
	}
	r.deviceID = strings.TrimSpace(saved.DeviceID)
	r.token = strings.TrimSpace(saved.Token)
	r.micAllowed = saved.MicAllowed
	r.phoneAllowed = saved.PhoneAllowed
	if raw := strings.TrimSpace(saved.E2EPriv); raw != "" {
		if data, err := base64.StdEncoding.DecodeString(raw); err == nil {
			if priv, err := ecdh.X25519().NewPrivateKey(data); err == nil {
				r.e2ePriv = priv
			}
		}
	}
}

func (r *remoteRuntime) save() {
	path := remotePath()
	if path == "" {
		return
	}
	e2ePriv := ""
	if r.e2ePriv != nil {
		e2ePriv = base64.StdEncoding.EncodeToString(r.e2ePriv.Bytes())
	}
	raw, err := json.MarshalIndent(remoteState{
		Server:       r.server,
		DeviceID:     r.deviceID,
		Token:        r.token,
		Name:         r.name,
		MicAllowed:   r.micAllowed,
		PhoneAllowed: r.phoneAllowed,
		E2EPriv:      e2ePriv,
	}, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0600)
}

func (r *remoteRuntime) start(ctx context.Context) {
	r.mu.Lock()
	if !r.enabled || r.started {
		r.mu.Unlock()
		return
	}
	r.started = true
	runCtx, cancel := context.WithCancel(ctx)
	r.ctx = runCtx
	r.cancel = cancel
	r.mu.Unlock()
	go r.loop(runCtx)
	go r.audioLoop(runCtx)
	go r.micLoop(runCtx)
	go r.moveWorker(runCtx)
	go r.webrtcSignalLoop(runCtx)
}

func (r *remoteRuntime) stop() {
	r.mu.Lock()
	cancel := r.cancel
	r.cancel = nil
	token := r.token
	paired := r.paired
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	desktopAudio.stopPlayer()
	if token == "" || !paired {
		return
	}
	ctx, done := context.WithTimeout(context.Background(), 2*time.Second)
	defer done()
	_, _ = r.post(ctx, "/api/agent/offline", map[string]any{}, token, 2*time.Second)
}

func (r *remoteRuntime) setState(state string) {
	r.mu.Lock()
	r.state = state
	r.mu.Unlock()
}

func (r *remoteRuntime) fail(err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	r.mu.Lock()
	r.lastErr = msg
	if r.paired {
		r.state = "connecting"
	} else if r.code != "" {
		r.state = "waiting"
	} else {
		r.state = "error"
	}
	r.mu.Unlock()
	if r.log != nil && msg != "" {
		r.log.Warn("uzaktan baglanti", "err", msg)
	}
}

func (r *remoteRuntime) snapshot() remoteView {
	r.mu.Lock()
	defer r.mu.Unlock()
	expires := 0
	if !r.codeUntil.IsZero() {
		expires = int(time.Until(r.codeUntil).Seconds())
		if expires < 0 {
			expires = 0
		}
	}
	lastSeen := int64(0)
	if !r.lastSeen.IsZero() {
		lastSeen = r.lastSeen.Unix()
	}
	code := r.code
	if expires == 0 {
		code = ""
	}
	return remoteView{
		Enabled:   r.enabled,
		State:     r.state,
		Server:    r.server,
		DeviceID:  r.deviceID,
		Name:      r.name,
		Paired:    r.paired,
		Code:      code,
		ExpiresIn: expires,
		IP:        r.ip,
		Error:     r.lastErr,
		LastSeen:  lastSeen,
		QR:        code != "" && expires > 0,
	}
}

func (r *remoteRuntime) session() (string, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.token, r.deviceID, r.paired
}

func (r *remoteRuntime) setSession(deviceID, token string, paired bool) {
	r.mu.Lock()
	if deviceID != "" {
		r.deviceID = deviceID
	}
	if token != "" {
		r.token = token
	}
	r.paired = paired
	if paired {
		r.code = ""
		r.codeUntil = time.Time{}
		r.state = "online"
		r.lastErr = ""
		r.lastSeen = time.Now()
	} else if r.code != "" {
		r.state = "waiting"
	}
	r.save()
	r.mu.Unlock()
}

func (r *remoteRuntime) setCode(code string, expiresIn int) {
	r.mu.Lock()
	r.code = code
	if code == "" || expiresIn <= 0 {
		r.codeUntil = time.Time{}
	} else {
		r.codeUntil = time.Now().Add(time.Duration(expiresIn) * time.Second)
	}
	if !r.paired {
		if code != "" {
			r.state = "waiting"
		} else {
			r.state = "connecting"
		}
	}
	r.mu.Unlock()
}

func (r *remoteRuntime) resetSession() {
	r.mu.Lock()
	r.token = ""
	r.deviceID = ""
	r.paired = false
	r.code = ""
	r.codeUntil = time.Time{}
	r.state = "connecting"
	r.lastErr = ""
	r.save()
	r.mu.Unlock()
}

func (r *remoteRuntime) refreshPairing() error {
	r.mu.Lock()
	ctx := r.ctx
	token := r.token
	r.mu.Unlock()
	if ctx == nil {
		return fmt.Errorf("uzaktan kontrol hazır değil")
	}
	if token == "" {
		return fmt.Errorf("eşleştirme bekleniyor")
	}
	if err := r.pair(ctx, true); err != nil {
		r.fail(err)
		return err
	}
	if r.snapshot().Code != "" {
		r.watchPairing(ctx)
	}
	return nil
}

func (r *remoteRuntime) watchPairing(ctx context.Context) {
	r.mu.Lock()
	if r.pairWatch {
		r.mu.Unlock()
		return
	}
	r.pairWatch = true
	r.mu.Unlock()
	go func() {
		defer func() {
			r.mu.Lock()
			r.pairWatch = false
			r.mu.Unlock()
		}()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		deadline := time.NewTimer(10 * time.Minute)
		defer deadline.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-deadline.C:
				return
			case <-ticker.C:
				if err := r.checkStatus(ctx); err != nil {
					return
				}
				r.mu.Lock()
				code := r.code
				r.mu.Unlock()
				if code == "" {
					return
				}
			}
		}
	}()
}

func (r *remoteRuntime) post(ctx context.Context, path string, payload any, token string, timeout time.Duration) (map[string]any, error) {
	body := []byte("{}")
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = raw
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, r.server+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 400 {
		msg := strings.TrimSpace(string(raw))
		var fields map[string]any
		if json.Unmarshal(raw, &fields) == nil {
			if v, ok := fields["error"].(string); ok && strings.TrimSpace(v) != "" {
				msg = v
			}
		}
		if msg == "" {
			msg = http.StatusText(res.StatusCode)
		}
		return nil, remoteHTTPError(res.StatusCode, msg)
	}
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}

func (r *remoteRuntime) get(ctx context.Context, path string, token string, timeout time.Duration) (map[string]any, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, r.server+path, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 400 {
		msg := strings.TrimSpace(string(raw))
		var fields map[string]any
		if json.Unmarshal(raw, &fields) == nil {
			if v, ok := fields["error"].(string); ok && strings.TrimSpace(v) != "" {
				msg = v
			}
		}
		if msg == "" {
			msg = http.StatusText(res.StatusCode)
		}
		return nil, remoteHTTPError(res.StatusCode, msg)
	}
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out, nil
}

func remoteHTTPError(status int, msg string) error {
	switch status {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("uzaktan kontrol sunucusuna ulaşılamıyor (%d)", status)
	}
	return fmt.Errorf("HTTP %d: %s", status, msg)
}

func (r *remoteRuntime) tailscale() string {
	ip := tailscaleIPv4()
	if ip == "" {
		if list := lanIPv4List(); len(list) > 0 {
			ip = list[0]
		}
	}
	r.mu.Lock()
	r.ip = ip
	r.mu.Unlock()
	return ip
}

func (r *remoteRuntime) pair(ctx context.Context, force bool) error {
	ip := r.tailscale()
	if ip == "" {
		return fmt.Errorf("bu bilgisayarın ağ adresi bulunamadı")
	}
	r.mu.Lock()
	name := r.name
	token := r.token
	r.mu.Unlock()
	out, err := r.post(ctx, "/api/agent/pair", map[string]any{
		"name":    name,
		"os":      runtime.GOOS,
		"ip":      ip,
		"force":   force,
		"e2e_pub": r.e2ePublicB64(),
	}, token, 20*time.Second)
	if err != nil {
		return err
	}
	deviceID, _ := out["device_id"].(string)
	nextToken, _ := out["token"].(string)
	paired, _ := out["paired"].(bool)
	code, _ := out["code"].(string)
	expires := remoteInt(out, "expires_in", 0)
	r.setSession(deviceID, nextToken, paired)
	r.setCode(code, expires)
	r.mu.Lock()
	r.lastErr = ""
	r.mu.Unlock()
	return nil
}

func (r *remoteRuntime) checkStatus(ctx context.Context) error {
	token, _, _ := r.session()
	if token == "" {
		return fmt.Errorf("eşleştirme bekleniyor")
	}
	out, err := r.get(ctx, "/api/agent/status", token, 15*time.Second)
	if err != nil {
		return err
	}
	paired, _ := out["paired"].(bool)
	name := ""
	mobilePub := ""
	if dev, ok := out["device"].(map[string]any); ok {
		if v, ok := dev["name"].(string); ok {
			name = strings.TrimSpace(v)
		}
		if v, ok := dev["mobile_e2e_pub"].(string); ok {
			mobilePub = v
		}
	}
	r.setMobileE2EPub(mobilePub)
	r.mu.Lock()
	if name != "" {
		r.name = name
	}
	r.mu.Unlock()
	pending, _ := out["pair_pending"].(bool)
	r.mu.Lock()
	currentCode := r.code
	currentUntil := r.codeUntil
	r.mu.Unlock()
	if paired {
		r.setSession("", "", true)
		if pending && currentCode != "" {
			r.mu.Lock()
			r.code = currentCode
			r.codeUntil = currentUntil
			r.mu.Unlock()
		}
	} else {
		r.mu.Lock()
		r.state = "waiting"
		r.lastErr = ""
		r.mu.Unlock()
	}
	return nil
}

func (r *remoteRuntime) loop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			r.setState("stopped")
			return
		}
		token, _, paired := r.session()
		if token == "" || !paired {
			if err := r.pair(ctx, false); err != nil {
				r.fail(err)
				sleepContext(ctx, 5*time.Second)
				continue
			}
		}
		if _, _, paired = r.session(); !paired {
			if err := r.checkStatus(ctx); err != nil {
				if strings.Contains(err.Error(), "HTTP 401") {
					r.resetSession()
				}
				r.fail(err)
				sleepContext(ctx, 3*time.Second)
				continue
			}
			if r.snapshot().Code == "" {
				if err := r.pair(ctx, false); err != nil {
					r.fail(err)
				}
			}
			sleepContext(ctx, 3*time.Second)
			continue
		}
		if err := r.poll(ctx); err != nil {
			if strings.Contains(err.Error(), "HTTP 401") {
				r.resetSession()
			}
			r.fail(err)
			sleepContext(ctx, 4*time.Second)
			continue
		}
		r.mu.Lock()
		r.state = "online"
		r.lastErr = ""
		r.lastSeen = time.Now()
		needsAudioSync := !r.audioSynced
		r.mu.Unlock()
		r.refreshE2E(ctx)
		if needsAudioSync {
			_ = r.syncAudioPolicy(ctx)
		}
	}
}

func (r *remoteRuntime) poll(ctx context.Context) error {
	token, _, _ := r.session()
	if token == "" {
		return fmt.Errorf("eşleştirme bekleniyor")
	}
	out, err := r.post(ctx, "/api/poll", map[string]any{}, token, 45*time.Second)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.lastSeen = time.Now()
	r.mu.Unlock()
	list, _ := out["commands"].([]any)
	for _, item := range list {
		cmd, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := cmd["id"].(string)
		action, _ := cmd["action"].(string)
		params, _ := cmd["params"].(map[string]any)
		if enc, ok := params["enc"].(string); ok && strings.TrimSpace(enc) != "" {
			if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc)); err == nil {
				if plain, done := r.e2eDecrypt(raw); done {
					var decodedParams map[string]any
					if json.Unmarshal(plain, &decodedParams) == nil {
						params = decodedParams
					}
				}
			}
		}
		if strings.EqualFold(strings.TrimSpace(action), "mouse") && remoteMouseMove(params) {
			r.queueMove(ctx, token, remoteMoveJob{id: id, params: params})
			continue
		}
		go r.run(ctx, token, id, action, params)
	}
	return nil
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

func (r *remoteRuntime) queueMove(ctx context.Context, token string, job remoteMoveJob) {
	select {
	case r.moveCh <- job:
		return
	default:
	}
	select {
	case old := <-r.moveCh:
		if old.id != "" {
			go func() { _ = r.result(ctx, token, old.id, true, "superseded", "") }()
		}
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
			token, _, _ := r.session()
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			okResult, output, data := r.execute(cctx, "mouse", job.params)
			cancel()
			if job.id != "" && token != "" {
				_ = r.result(ctx, token, job.id, okResult, output, data)
			}
		}
	}
}

func (r *remoteRuntime) startScreenPush() {
	r.mu.Lock()
	ctx := r.ctx
	r.mu.Unlock()
	if ctx == nil {
		return
	}
	r.pushMu.Lock()
	if r.pushRunning {
		r.pushMu.Unlock()
		return
	}
	r.pushRunning = true
	r.pushGen++
	gen := r.pushGen
	r.pushMu.Unlock()
	go r.screenPushLoop(ctx, gen)
}

func (r *remoteRuntime) stopScreenPush() {
	r.pushMu.Lock()
	r.pushRunning = false
	r.pushGen++
	r.pushMu.Unlock()
}

func (r *remoteRuntime) pushActive(gen int64) bool {
	r.pushMu.Lock()
	defer r.pushMu.Unlock()
	return r.pushRunning && r.pushGen == gen
}

func (r *remoteRuntime) frameWatching(ctx context.Context) bool {
	token, _, _ := r.session()
	if token == "" {
		return true
	}
	out, err := r.get(ctx, "/api/agent/frame", token, 5*time.Second)
	if err != nil {
		return true
	}
	watching, _ := out["watching"].(bool)
	return watching
}

func (r *remoteRuntime) dialStream(ctx context.Context, token string) (*websocket.Conn, int, error) {
	url := r.server
	if strings.HasPrefix(url, "https://") {
		url = "wss://" + strings.TrimPrefix(url, "https://")
	} else if strings.HasPrefix(url, "http://") {
		url = "ws://" + strings.TrimPrefix(url, "http://")
	}
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, url+"/api/agent/stream", header)
	status := 0
	if resp != nil {
		status = resp.StatusCode
		if resp.Body != nil {
			resp.Body.Close()
		}
	}
	return conn, status, err
}

func (r *remoteRuntime) screenPushLoop(ctx context.Context, gen int64) {
	started := time.Now()
	pushes := 0
	var conn *websocket.Conn
	wsDisabled := false
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	for r.pushActive(gen) {
		if ctx.Err() != nil {
			return
		}
		frame, err := controlFrameCapture(ctx, 960, 45, true)
		if err != nil {
			sleepContext(ctx, 400*time.Millisecond)
			continue
		}
		token, _, _ := r.session()
		if token == "" {
			sleepContext(ctx, 400*time.Millisecond)
			continue
		}
		sent := false
		if !wsDisabled {
			if conn == nil {
				c, status, derr := r.dialStream(ctx, token)
				if derr == nil {
					conn = c
				} else if status == http.StatusNotFound {
					wsDisabled = true
				} else {
					sleepContext(ctx, 300*time.Millisecond)
					continue
				}
			}
			if conn != nil {
				wire := frame.Data
				if enc, done := r.e2eEncrypt(wire); done {
					wire = enc
				}
				conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
				if werr := conn.WriteMessage(websocket.BinaryMessage, wire); werr != nil {
					conn.Close()
					conn = nil
					sleepContext(ctx, 200*time.Millisecond)
					continue
				}
				sent = true
			}
		}
		if !sent && wsDisabled {
			wire := frame.Data
			if enc, done := r.e2eEncrypt(wire); done {
				wire = enc
			}
			if _, err := r.post(ctx, "/api/agent/frame", map[string]any{"data": base64.StdEncoding.EncodeToString(wire)}, token, 15*time.Second); err != nil {
				if strings.Contains(err.Error(), "HTTP 404") {
					break
				}
				sleepContext(ctx, 300*time.Millisecond)
				continue
			}
			sent = true
		}
		if !sent {
			continue
		}
		pushes++
		if pushes%25 == 0 && time.Since(started) > 20*time.Second && !r.frameWatching(ctx) {
			break
		}
		sleepContext(ctx, 10*time.Millisecond)
	}
	r.pushMu.Lock()
	if r.pushGen == gen {
		r.pushRunning = false
		r.pushGen++
	}
	r.pushMu.Unlock()
}

func (r *remoteRuntime) run(ctx context.Context, token, id, action string, params map[string]any) {
	cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	okResult, output, data := r.execute(cctx, action, params)
	cancel()
	if id != "" {
		if err := r.result(ctx, token, id, okResult, output, data); err != nil {
			r.fail(err)
		}
	}
}

func (r *remoteRuntime) result(ctx context.Context, token, id string, ok bool, output, data string) error {
	payload := map[string]any{
		"id":     id,
		"ok":     ok,
		"output": output,
		"data":   data,
	}
	if data != "" {
		if enc, done := r.e2eEncrypt([]byte(data)); done {
			payload["data"] = base64.StdEncoding.EncodeToString(enc)
			payload["enc"] = true
		}
	}
	_, err := r.post(ctx, "/api/result", payload, token, 20*time.Second)
	return err
}

func sleepContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func remoteString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	if v, ok := params[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func remoteBool(params map[string]any, key string) bool {
	if params == nil {
		return false
	}
	switch v := params[key].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v == "1" || strings.EqualFold(v, "true")
	}
	return false
}

func remoteFloat(params map[string]any, key string) (float64, bool) {
	if params == nil {
		return 0, false
	}
	switch v := params[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		return parsed, true
	}
	return 0, false
}

func remoteInt(params map[string]any, key string, def int) int {
	if v, ok := remoteFloat(params, key); ok {
		return int(v)
	}
	return def
}

func remoteData(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func remoteKeyCombo(raw string) (string, []string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parts := strings.FieldsFunc(raw, func(c rune) bool {
		return c == '+' || c == ' '
	})
	if len(parts) <= 1 {
		return raw, nil
	}
	key := parts[len(parts)-1]
	var mods []string
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(p) {
		case "cmd", "command", "meta", "super":
			mods = append(mods, "cmd")
		case "ctrl", "control":
			mods = append(mods, "ctrl")
		case "alt", "option", "opt":
			mods = append(mods, "alt")
		case "shift":
			mods = append(mods, "shift")
		}
	}
	return key, mods
}

func remoteModifiers(params map[string]any) []string {
	raw, _ := params["modifiers"].([]any)
	var mods []string
	for _, item := range raw {
		if v, ok := item.(string); ok && strings.TrimSpace(v) != "" {
			mods = append(mods, v)
		}
	}
	if v := remoteString(params, "modifiers"); v != "" {
		for _, part := range strings.Split(v, ",") {
			if strings.TrimSpace(part) != "" {
				mods = append(mods, strings.TrimSpace(part))
			}
		}
	}
	return mods
}

func (r *remoteRuntime) execute(ctx context.Context, action string, params map[string]any) (bool, string, string) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "status":
		resp := controlStatusResponse{
			OS:    runtime.GOOS,
			Home:  sandboxRoot(),
			Inbox: controlInbox(),
			At:    time.Now().Unix(),
		}
		volumeCtx, cancelVolume := context.WithTimeout(ctx, 1500*time.Millisecond)
		resp.Volume = controlVolumeRead(volumeCtx)
		cancelVolume()
		mediaCtx, cancelMedia := context.WithTimeout(ctx, 2500*time.Millisecond)
		resp.Media = controlMediaRead(mediaCtx)
		cancelMedia()
		screenCtx, cancelScreen := context.WithTimeout(ctx, 1500*time.Millisecond)
		if info, err := macScreenInfo(screenCtx); err == nil {
			resp.Screen = info
		}
		cancelScreen()
		permCtx, cancelPerm := context.WithTimeout(ctx, 5*time.Second)
		resp.Permissions = controlPermissionsRead(permCtx, false)
		cancelPerm()
		frontCtx, cancelFront := context.WithTimeout(ctx, 1200*time.Millisecond)
		if name, err := controlFrontmost(frontCtx); err == nil {
			resp.Frontmost = name
		}
		cancelFront()
		return true, "", remoteData(resp)
	case "screen":
		frame, err := controlFrameCapture(ctx, remoteInt(params, "width", 960), remoteInt(params, "quality", 55), true)
		if err != nil {
			return false, err.Error(), ""
		}
		raw := frame.Data
		if enc, done := r.e2eEncrypt(raw); done {
			raw = enc
		}
		return true, frame.MIME, base64.StdEncoding.EncodeToString(raw)
	case "screen_start":
		r.startScreenPush()
		return true, "ok", ""
	case "screen_stop":
		r.stopScreenPush()
		return true, "ok", ""
	case "sysinfo":
		return remoteSysinfo(ctx)
	case "bridge_creds":
		return r.remoteBridgeCreds()
	case "message_send":
		platform := strings.ToLower(strings.TrimSpace(remoteString(params, "platform")))
		text := strings.TrimSpace(remoteString(params, "text"))
		target := strings.TrimSpace(remoteString(params, "target"))
		if text == "" {
			return false, "mesaj metni gerekli", ""
		}
		if err := r.remoteSendMessage(ctx, platform, target, text); err != nil {
			return false, err.Error(), ""
		}
		return true, "gönderildi", ""
	case "apps":
		appsCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		list, front, err := controlApps(appsCtx)
		if err != nil {
			return false, err.Error(), ""
		}
		items := make([]map[string]string, 0, len(list))
		for _, name := range list {
			items = append(items, map[string]string{"name": name, "path": name})
		}
		return true, "", remoteData(map[string]any{"apps": items, "frontmost": front})
	case "mouse":
		message, err := remoteMouse(ctx, params, false)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "click":
		message, err := remoteMouse(ctx, params, true)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "scroll":
		delta := remoteInt(params, "delta", 0)
		if delta == 0 {
			dy := remoteInt(params, "dy", 0)
			delta = -dy
		}
		message, err := controlMouse(ctx, controlMouseRequest{Action: "scroll", Delta: delta})
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "type":
		message, err := controlTypeText(ctx, remoteString(params, "text"))
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "key":
		key, mods := remoteKeyCombo(remoteString(params, "key"))
		mods = append(mods, remoteModifiers(params)...)
		message, err := controlPressKey(ctx, key, mods)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "spotify":
		mode := strings.ToLower(remoteString(params, "action"))
		if mode == "open" {
			message, err := controlOpenApp(ctx, "Spotify")
			if err != nil {
				return false, err.Error(), ""
			}
			return true, message, ""
		}
		if mode == "close" {
			if runtime.GOOS != "darwin" {
				return false, "Spotify kapatma bu sistemde desteklenmiyor", ""
			}
			out, err := exec.CommandContext(ctx, "osascript", "-e", `tell application "Spotify" to quit`).CombinedOutput()
			if err != nil {
				return false, strings.TrimSpace(string(out)), ""
			}
			return true, "Spotify kapatıldı.", ""
		}
		if mode == "pause" {
			mode = "pause"
		} else if mode == "play" {
			mode = "play"
		} else if mode == "next" || mode == "previous" {
		} else {
			mode = "play_pause"
		}
		media, err := controlMediaAction(ctx, mode)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, media.State, remoteData(media)
	case "volume":
		level := remoteInt(params, "level", -1)
		var muted *bool
		if _, ok := params["muted"]; ok {
			v := remoteBool(params, "muted")
			muted = &v
		}
		if err := controlVolumeSet(ctx, level, muted); err != nil {
			return false, err.Error(), ""
		}
		info := controlVolumeRead(ctx)
		return true, "Ses ayarlandı.", remoteData(info)
	case "mute":
		muted := true
		if _, ok := params["muted"]; ok {
			muted = remoteBool(params, "muted")
		}
		level := controlVolumeRead(ctx).Level
		if err := controlVolumeSet(ctx, level, &muted); err != nil {
			return false, err.Error(), ""
		}
		info := controlVolumeRead(ctx)
		return true, "Ses durumu değişti.", remoteData(info)
	case "open_app":
		message, err := controlOpenApp(ctx, remoteString(params, "name"))
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "open_url":
		browser, berr := NewBrowser()
		if berr != nil {
			return false, berr.Error(), ""
		}
		opened, err := browser.OpenURL(ctx, remoteString(params, "url"), "")
		if err != nil {
			return false, err.Error(), ""
		}
		return true, opened + " açıldı.", ""
	case "close_app":
		name := remoteString(params, "name")
		if name == "" {
			return false, "uygulama adı gerekli", ""
		}
		if runtime.GOOS != "darwin" {
			return false, "uygulama kapatma bu sistemde desteklenmiyor", ""
		}
		script := fmt.Sprintf(`tell application %q to quit`, name)
		out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
		if err != nil {
			return false, strings.TrimSpace(string(out)), ""
		}
		return true, name + " kapatıldı.", ""
	case "power":
		mode := strings.ToLower(remoteString(params, "action"))
		message, err := controlPower(ctx, mode, true)
		if err != nil {
			return false, err.Error(), ""
		}
		return true, message, ""
	case "terminal":
		return false, "terminal uzaktan desteklenmiyor", ""
	case "fs_list":
		return remoteFileList(params)
	case "fs_export":
		return remoteFileExport(r, ctx, params)
	case "fs_import":
		return remoteFileImport(r, ctx, params)
	case "fs_delete":
		return remoteFileDelete(params)
	case "location", "audio_play", "audio_listen", "audio_stop":
		return false, "bu işlem desteklenmiyor", ""
	}
	return false, "desteklenmeyen işlem: " + action, ""
}

func remoteSampleCPUPercent(ctx context.Context) (float64, error) {
	first, err := cpu.TimesWithContext(ctx, false)
	if err != nil || len(first) == 0 {
		return 0, fmt.Errorf("cpu times unavailable")
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(700 * time.Millisecond):
	}
	second, err := cpu.TimesWithContext(ctx, false)
	if err != nil || len(second) == 0 {
		return 0, fmt.Errorf("cpu times unavailable")
	}
	totalDelta := second[0].Total() - first[0].Total()
	if totalDelta <= 0 {
		return 0, nil
	}
	idleDelta := second[0].Idle - first[0].Idle
	percent := (1 - idleDelta/totalDelta) * 100
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return math.Round(percent*10) / 10, nil
}

func remoteSysinfo(ctx context.Context) (bool, string, string) {
	info := map[string]any{"os": runtime.GOOS}
	if hostInfo, err := host.InfoWithContext(ctx); err == nil && hostInfo != nil {
		info["hostname"] = hostInfo.Hostname
		info["uptimeSeconds"] = int64(hostInfo.Uptime)
	}
	if percent, err := remoteSampleCPUPercent(ctx); err == nil {
		info["cpuPercent"] = percent
	}
	if models, err := cpu.InfoWithContext(ctx); err == nil && len(models) > 0 {
		info["cpuModel"] = strings.TrimSpace(models[0].ModelName)
		info["cpuCores"] = len(models)
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		info["ramTotal"] = vm.Total
		info["ramUsed"] = vm.Used
		info["ramPercent"] = vm.UsedPercent
	}
	root := "/"
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	if usage, err := disk.UsageWithContext(ctx, root); err == nil && usage != nil {
		info["diskPath"] = usage.Path
		info["diskTotal"] = usage.Total
		info["diskUsed"] = usage.Used
		info["diskPercent"] = usage.UsedPercent
	}
	return true, "", remoteData(info)
}

func (r *remoteRuntime) remoteBridgeCreds() (bool, string, string) {
	creds := map[string]string{}
	if r.messageCreds != nil {
		if token, target := r.messageCreds("telegram"); token != "" || target != "" {
			creds["telegramToken"] = token
			creds["telegramChat"] = target
		}
		if token, target := r.messageCreds("slack"); token != "" || target != "" {
			creds["slackToken"] = token
			creds["slackChannel"] = target
		}
	}
	if len(creds) == 0 {
		creds["telegramToken"] = os.Getenv("TELEGRAM_BOT_TOKEN")
		creds["telegramChat"] = os.Getenv("TELEGRAM_CHAT_ID")
		creds["slackToken"] = os.Getenv("SLACK_BOT_TOKEN")
		creds["slackChannel"] = os.Getenv("SLACK_CHANNEL_ID")
	}
	return true, "", remoteData(creds)
}

func (r *remoteRuntime) remoteSendMessage(ctx context.Context, platform, target, text string) error {
	creds := func(p string) (string, string) {
		if r.messageCreds != nil {
			if token, dest := r.messageCreds(p); token != "" || dest != "" {
				return token, dest
			}
		}
		switch p {
		case "telegram":
			return os.Getenv("TELEGRAM_BOT_TOKEN"), os.Getenv("TELEGRAM_CHAT_ID")
		case "slack":
			return os.Getenv("SLACK_BOT_TOKEN"), os.Getenv("SLACK_CHANNEL_ID")
		}
		return "", ""
	}
	switch platform {
	case "telegram":
		token, chatID := creds("telegram")
		token = strings.TrimSpace(token)
		if strings.TrimSpace(target) != "" {
			chatID = strings.TrimSpace(target)
		} else {
			chatID = strings.TrimSpace(chatID)
		}
		if token == "" || chatID == "" {
			return fmt.Errorf("Telegram bağlı değil: TELEGRAM_BOT_TOKEN ve TELEGRAM_CHAT_ID ayarlanmamış")
		}
		return SendTelegramMessage(ctx, token, chatID, text)
	case "slack":
		token, channel := creds("slack")
		token = strings.TrimSpace(token)
		if strings.TrimSpace(target) != "" {
			channel = strings.TrimSpace(target)
		} else {
			channel = strings.TrimSpace(channel)
		}
		if token == "" || channel == "" {
			return fmt.Errorf("Slack bağlı değil: SLACK_BOT_TOKEN ve SLACK_CHANNEL_ID ayarlanmamış")
		}
		return SendSlackMessage(ctx, token, channel, text)
	default:
		return fmt.Errorf("geçersiz platform")
	}
}

func remoteMouse(ctx context.Context, params map[string]any, forceClick bool) (string, error) {
	action := strings.ToLower(remoteString(params, "action"))
	x, hasX := remoteFloat(params, "x")
	y, hasY := remoteFloat(params, "y")
	dx, hasDX := remoteFloat(params, "dx")
	dy, hasDY := remoteFloat(params, "dy")
	click := forceClick || remoteBool(params, "click")
	switch action {
	case "scroll":
		delta := remoteInt(params, "delta", 0)
		if delta == 0 {
			delta = -int(dy)
		}
		return controlMouse(ctx, controlMouseRequest{Action: "scroll", Delta: delta})
	case "move_rel":
		return controlMouse(ctx, controlMouseRequest{Action: "move_rel", DX: dx, DY: dy})
	case "":
	default:
		if action != "move" && action != "click" && action != "right" && action != "double" {
			return "", fmt.Errorf("geçersiz fare işlemi")
		}
	}
	if click {
		button := strings.ToLower(remoteString(params, "button"))
		clicks := remoteInt(params, "clicks", 1)
		act := action
		if act == "" || act == "move" {
			act = "click"
		}
		if act == "click" && (button == "right" || button == "secondary") {
			act = "right"
		}
		if act == "click" && clicks >= 2 {
			act = "double"
		}
		if !hasX || !hasY {
			if act == "right" {
				act = "right_current"
			} else {
				return controlMouse(ctx, controlMouseRequest{Action: "click_current"})
			}
		}
		return controlMouse(ctx, controlMouseRequest{Action: act, X: x, Y: y})
	}
	if hasX && hasY {
		return controlMouse(ctx, controlMouseRequest{Action: actionOrMove(action), X: x, Y: y})
	}
	if hasDX || hasDY || action == "move_rel" {
		return controlMouse(ctx, controlMouseRequest{Action: "move_rel", DX: dx, DY: dy})
	}
	return "", fmt.Errorf("fare konumu gerekli")
}

func actionOrMove(action string) string {
	if action == "" {
		return "move"
	}
	return action
}

func (s *Server) remoteStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeJSON(w, 200, remoteView{State: "disabled"})
		return
	}
	writeJSON(w, 200, s.remote.snapshot())
}

func (s *Server) remotePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeErr(w, 409, "uzaktan kontrol kapalı")
		return
	}
	if err := s.remote.refreshPairing(); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, s.remote.snapshot())
}

func (s *Server) remoteQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if s.remote == nil {
		writeErr(w, 409, "uzaktan kontrol kapalı")
		return
	}
	view := s.remote.snapshot()
	if !view.Enabled {
		writeErr(w, 409, "uzaktan kontrol kapalı")
		return
	}
	if !view.QR || view.Code == "" {
		if view.Paired {
			writeErr(w, 409, "cihaz zaten eşleşmiş")
		} else {
			writeErr(w, 409, "eşleştirme kodu hazır değil")
		}
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "athena-remote",
		"url":  view.Server,
		"code": view.Code,
		"name": view.Name,
	})
	png, err := qrcode.Encode(string(payload), qrcode.Medium, 720)
	if err != nil {
		writeErr(w, 500, "qr üretilemedi")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
