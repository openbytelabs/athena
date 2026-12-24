package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	wincompat "athena/backend/windows"
)

type controlScreenInfo struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Scale  float64 `json:"scale"`
}

type controlVolumeInfo struct {
	Level int  `json:"level"`
	Muted bool `json:"muted"`
}

type controlMediaInfo struct {
	Available bool   `json:"available"`
	Playing   bool   `json:"playing"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	State     string `json:"state"`
	Source    string `json:"source"`
	Hint      string `json:"hint,omitempty"`
}

type controlPermissions struct {
	Accessibility   bool   `json:"accessibility"`
	ScreenRecording bool   `json:"screen_recording"`
	ScreenStatus    string `json:"screen_status,omitempty"`
}

type controlStatusResponse struct {
	OS          string             `json:"os"`
	Screen      controlScreenInfo  `json:"screen"`
	Volume      controlVolumeInfo  `json:"volume"`
	Media       controlMediaInfo   `json:"media"`
	Permissions controlPermissions `json:"permissions"`
	Frontmost   string             `json:"frontmost"`
	Home        string             `json:"home"`
	Inbox       string             `json:"inbox"`
	At          int64              `json:"at"`
}

type controlFileEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

type controlFileList struct {
	Path    string             `json:"path"`
	Parent  string             `json:"parent"`
	Home    string             `json:"home"`
	Inbox   string             `json:"inbox"`
	Entries []controlFileEntry `json:"entries"`
}

type controlFrame struct {
	Data        []byte
	MIME        string
	ScreenW     int
	ScreenH     int
	ScreenScale float64
	FrameW      int
	FrameH      int
	At          int64
}

var controlAXCache struct {
	sync.Mutex
	ok bool
	at time.Time
}

var controlScreenPermCache struct {
	sync.Mutex
	ok bool
	at time.Time
}

var controlFrameCache struct {
	sync.Mutex
	key   string
	frame controlFrame
	at    time.Time
}

var controlCaptureMu sync.Mutex

var controlScreenInfoCache struct {
	sync.Mutex
	info controlScreenInfo
	at   time.Time
}

type controlBridgePermissions struct {
	Platform         string `json:"platform"`
	Accessibility    bool   `json:"accessibility"`
	ScreenRecording  bool   `json:"screen_recording"`
	ScreenStatus     string `json:"screen_status"`
	Microphone       bool   `json:"microphone"`
	MicrophoneStatus string `json:"microphone_status"`
}

var controlBridgePermCache struct {
	sync.Mutex
	value controlBridgePermissions
	at    time.Time
}

var controlBridgeClient = &http.Client{
	Timeout:   25 * time.Second,
	Transport: &http.Transport{Proxy: nil},
}

func controlBridgeConfig() (string, string, bool) {
	if runtime.GOOS != "darwin" {
		return "", "", false
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("ATHENA_CAPTURE_URL")), "/")
	if base == "" {
		return "", "", false
	}
	return base, strings.TrimSpace(os.Getenv("ATHENA_CAPTURE_TOKEN")), true
}

func controlBridgeFetch(ctx context.Context, path string, limit int64) (int, http.Header, []byte, error) {
	base, token, ok := controlBridgeConfig()
	if !ok {
		return 0, nil, nil, fmt.Errorf("ekran köprüsü hazır değil")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	if token != "" {
		req.Header.Set("X-Athena-Token", token)
	}
	res, err := controlBridgeClient.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("ekran köprüsüne ulaşılamadı: %s", truncateRunes(err.Error(), 160))
	}
	defer res.Body.Close()
	if limit <= 0 {
		limit = 32 << 20
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return res.StatusCode, res.Header, nil, err
	}
	return res.StatusCode, res.Header, data, nil
}

func controlBridgePermissionsRead(ctx context.Context, refresh bool) (controlBridgePermissions, bool) {
	if _, _, ok := controlBridgeConfig(); !ok {
		return controlBridgePermissions{}, false
	}
	controlBridgePermCache.Lock()
	if !refresh && time.Since(controlBridgePermCache.at) < 2*time.Second {
		value := controlBridgePermCache.value
		controlBridgePermCache.Unlock()
		return value, true
	}
	controlBridgePermCache.Unlock()
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	code, _, data, err := controlBridgeFetch(cctx, "/permissions", 64<<10)
	if err != nil || code != http.StatusOK {
		return controlBridgePermissions{}, false
	}
	var value controlBridgePermissions
	if err := json.Unmarshal(data, &value); err != nil {
		return controlBridgePermissions{}, false
	}
	controlBridgePermCache.Lock()
	controlBridgePermCache.value = value
	controlBridgePermCache.at = time.Now()
	controlBridgePermCache.Unlock()
	return value, true
}

func controlPermissionsRead(ctx context.Context, refresh bool) controlPermissions {
	if value, ok := controlBridgePermissionsRead(ctx, refresh); ok {
		return controlPermissions{
			Accessibility:   value.Accessibility,
			ScreenRecording: value.ScreenRecording,
			ScreenStatus:    value.ScreenStatus,
		}
	}
	if runtime.GOOS == "windows" {
		return controlPermissions{
			Accessibility:   true,
			ScreenRecording: true,
		}
	}
	return controlPermissions{
		Accessibility:   macAccessibilityTrusted(ctx),
		ScreenRecording: macScreenPermission(ctx, refresh),
	}
}

func controlAccessibilityReady(ctx context.Context) (bool, bool) {
	if _, _, ok := controlBridgeConfig(); !ok {
		return true, false
	}
	value, ok := controlBridgePermissionsRead(ctx, false)
	if !ok {
		return true, false
	}
	return value.Accessibility, true
}

func runJXA(ctx context.Context, script string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "osascript", "-l", "JavaScript", "-e", script).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("%s", truncateRunes(text, 400))
	}
	return text, nil
}

func macAccessibilityTrusted(ctx context.Context) bool {
	controlAXCache.Lock()
	if time.Since(controlAXCache.at) < 5*time.Second {
		ok := controlAXCache.ok
		controlAXCache.Unlock()
		return ok
	}
	controlAXCache.Unlock()
	out, err := runJXA(ctx, `ObjC.import("ApplicationServices"); $.AXIsProcessTrusted() ? "1" : "0"`)
	ok := err == nil && strings.TrimSpace(out) == "1"
	controlAXCache.Lock()
	controlAXCache.ok = ok
	controlAXCache.at = time.Now()
	controlAXCache.Unlock()
	return ok
}

func macScreenPermission(ctx context.Context, refresh bool) bool {
	if runtime.GOOS != "darwin" {
		return true
	}
	controlScreenPermCache.Lock()
	if !refresh && time.Since(controlScreenPermCache.at) < 20*time.Second {
		ok := controlScreenPermCache.ok
		controlScreenPermCache.Unlock()
		return ok
	}
	controlScreenPermCache.Unlock()
	f, err := os.CreateTemp("", "athena-perm-*.png")
	if err != nil {
		return false
	}
	probe := f.Name()
	_ = f.Close()
	_ = os.Remove(probe)
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	runErr := exec.CommandContext(cctx, "screencapture", "-x", "-t", "png", "-R", "0,0,2,2", probe).Run()
	cancel()
	ok := runErr == nil
	if ok {
		if st, statErr := os.Stat(probe); statErr != nil || st.Size() == 0 {
			ok = false
		}
	}
	_ = os.Remove(probe)
	controlScreenPermCache.Lock()
	controlScreenPermCache.ok = ok
	controlScreenPermCache.at = time.Now()
	controlScreenPermCache.Unlock()
	return ok
}

func macScreenInfo(ctx context.Context) (controlScreenInfo, error) {
	if runtime.GOOS != "darwin" {
		return controlScreenInfo{}, fmt.Errorf("screen info unsupported on %s", runtime.GOOS)
	}
	controlScreenInfoCache.Lock()
	if time.Since(controlScreenInfoCache.at) < 60*time.Second && controlScreenInfoCache.info.Width > 0 {
		info := controlScreenInfoCache.info
		controlScreenInfoCache.Unlock()
		return info, nil
	}
	controlScreenInfoCache.Unlock()
	out, err := runJXA(ctx, `ObjC.import("AppKit"); var s=$.NSScreen.mainScreen; JSON.stringify({width:Math.round(s.frame.size.width),height:Math.round(s.frame.size.height),scale:s.backingScaleFactor})`)
	if err != nil {
		return controlScreenInfo{}, err
	}
	var info controlScreenInfo
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return controlScreenInfo{}, fmt.Errorf("invalid response")
	}
	controlScreenInfoCache.Lock()
	controlScreenInfoCache.info = info
	controlScreenInfoCache.at = time.Now()
	controlScreenInfoCache.Unlock()
	return info, nil
}

func controlVolumeRead(ctx context.Context) controlVolumeInfo {
	if runtime.GOOS == "windows" {
		level, muted, err := wincompat.VolumeState()
		if err != nil {
			return controlVolumeInfo{}
		}
		return controlVolumeInfo{Level: level, Muted: muted}
	}
	if runtime.GOOS != "darwin" {
		out, err := GetVolume()
		if err != nil {
			return controlVolumeInfo{}
		}
		fields := strings.Fields(out)
		level := 0
		if len(fields) > 0 {
			level, _ = strconv.Atoi(fields[len(fields)-1])
		}
		return controlVolumeInfo{Level: level}
	}
	out, err := exec.CommandContext(ctx, "osascript", "-e", "set v to get volume settings", "-e", "return (output volume of v as string) & \"|\" & (output muted of v as string)").Output()
	if err != nil {
		return controlVolumeInfo{}
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 2)
	level, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
	muted := false
	if len(parts) > 1 {
		muted = strings.EqualFold(strings.TrimSpace(parts[1]), "true")
	}
	return controlVolumeInfo{Level: level, Muted: muted}
}

func controlVolumeSet(ctx context.Context, level int, muted *bool) error {
	if level < 0 || level > 100 {
		return fmt.Errorf("ses seviyesi 0-100 arasında olmalı")
	}
	if runtime.GOOS == "windows" {
		return wincompat.SetVolumeState(level, muted)
	}
	if runtime.GOOS != "darwin" {
		if _, err := SetVolume(ctx, level); err != nil {
			return err
		}
		return nil
	}
	script := fmt.Sprintf("set volume output volume %d", level)
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ses ayarlanamadı: %s", truncateRunes(strings.TrimSpace(string(out)), 200))
	}
	if muted != nil {
		script = fmt.Sprintf("set volume output muted %t", *muted)
		out, err = exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
		if err != nil {
			return fmt.Errorf("ses ayarlanamadı: %s", truncateRunes(strings.TrimSpace(string(out)), 200))
		}
	}
	return nil
}

func controlProcessRunning(ctx context.Context, name string) bool {
	if runtime.GOOS == "windows" {
		return wincompat.ProcessRunning(name)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		return exec.CommandContext(ctx, "pgrep", "-x", name).Run() == nil
	}
	return false
}

func controlMediaApp(ctx context.Context) string {
	if controlProcessRunning(ctx, "Spotify") {
		return "Spotify"
	}
	if runtime.GOOS == "windows" {
		if controlProcessRunning(ctx, "AppleMusic") || controlProcessRunning(ctx, "Music") {
			return "Music"
		}
		return ""
	}
	if controlProcessRunning(ctx, "Music") {
		return "Music"
	}
	return ""
}

func controlMediaPlaceholder(ctx context.Context) controlMediaInfo {
	if runtime.GOOS == "windows" {
		app := controlMediaApp(ctx)
		if app == "" {
			return controlMediaInfo{Hint: "Spotify veya Music açık değil."}
		}
		return controlMediaInfo{Available: true, Source: app, Hint: "Parça bilgisi için Yenile'ye bas."}
	}
	if runtime.GOOS != "darwin" {
		return controlMediaInfo{Hint: "Medya kontrolü şimdilik macOS ve Windows üzerinde çalışıyor."}
	}
	app := controlMediaApp(ctx)
	if app == "" {
		return controlMediaInfo{Hint: "Spotify veya Music açık değil."}
	}
	return controlMediaInfo{Available: true, Source: app, Hint: "Parça bilgisi için Yenile'ye bas."}
}

func controlMediaRead(ctx context.Context) controlMediaInfo {
	if runtime.GOOS == "windows" {
		return controlMediaReadWindows(ctx)
	}
	if runtime.GOOS != "darwin" {
		return controlMediaInfo{Hint: "Medya kontrolü şimdilik macOS ve Windows üzerinde çalışıyor."}
	}
	app := controlMediaApp(ctx)
	if app == "" {
		return controlMediaInfo{Hint: "Spotify veya Music açık değil."}
	}
	script := `tell application "` + app + `"
try
return (name of current track) & (ASCII character 31) & (artist of current track) & (ASCII character 31) & (player state as string)
on error
return "" & (ASCII character 31) & "" & (ASCII character 31) & "stopped"
end try
end tell`
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		return controlMediaInfo{Available: true, Source: app, Hint: "Parça bilgisi okunamadı."}
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "\x1f")
	info := controlMediaInfo{Available: true, Source: app}
	if len(parts) > 0 {
		info.Title = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		info.Artist = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		info.State = strings.ToLower(strings.TrimSpace(parts[2]))
	}
	info.Playing = info.State == "playing"
	if info.Title == "" {
		info.Hint = "Çalan parça yok."
	}
	return info
}

func parseWindowsMedia(text string) (controlMediaInfo, bool) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return controlMediaInfo{}, false
	}
	parts := strings.Split(text, "\x1f")
	info := controlMediaInfo{Available: true}
	if len(parts) > 0 {
		info.Title = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		info.Artist = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		info.State = strings.ToLower(strings.TrimSpace(parts[2]))
	}
	if len(parts) > 3 {
		info.Source = strings.TrimSpace(parts[3])
	}
	if info.Source == "" {
		info.Source = "Spotify"
	}
	info.Playing = info.State == "playing"
	if info.Title == "" {
		info.Hint = "Çalan parça yok."
	}
	return info, true
}

func controlMediaReadWindows(ctx context.Context) controlMediaInfo {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := wincompat.MediaReadCmd(cctx).Output()
	if err == nil {
		if info, ok := parseWindowsMedia(string(out)); ok {
			return info
		}
	}
	app := controlMediaApp(ctx)
	if app == "" {
		return controlMediaInfo{Hint: "Spotify veya Music açık değil."}
	}
	return controlMediaInfo{Available: true, Source: app, Hint: "Parça bilgisi okunamadı."}
}

func controlMediaActionWindows(ctx context.Context, action string) (controlMediaInfo, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "play_pause", "play", "pause", "next", "previous":
	default:
		return controlMediaInfo{}, fmt.Errorf("geçersiz medya işlemi")
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	out, err := wincompat.MediaActionCmd(cctx, action).Output()
	cancel()
	if err == nil {
		if info, ok := parseWindowsMedia(string(out)); ok {
			return info, nil
		}
	}
	app := controlMediaApp(ctx)
	if app == "" {
		return controlMediaInfo{}, fmt.Errorf("Spotify veya Music açık değil")
	}
	if keyErr := wincompat.MediaKey(action); keyErr != nil {
		return controlMediaInfo{}, keyErr
	}
	time.Sleep(180 * time.Millisecond)
	info := controlMediaReadWindows(ctx)
	if info.Available {
		return info, nil
	}
	return controlMediaInfo{Available: true, Source: app, Hint: "Medya komutu gönderildi."}, nil
}

func controlMediaAction(ctx context.Context, action string) (controlMediaInfo, error) {
	if runtime.GOOS == "windows" {
		return controlMediaActionWindows(ctx, action)
	}
	if runtime.GOOS != "darwin" {
		return controlMediaInfo{}, fmt.Errorf("medya kontrolü bu sistemde desteklenmiyor")
	}
	app := controlMediaApp(ctx)
	if app == "" {
		return controlMediaInfo{}, fmt.Errorf("Spotify veya Music açık değil")
	}
	commands := map[string]string{
		"play_pause": "playpause",
		"play":       "play",
		"pause":      "pause",
		"next":       "next track",
		"previous":   "previous track",
	}
	command, ok := commands[strings.ToLower(strings.TrimSpace(action))]
	if !ok {
		return controlMediaInfo{}, fmt.Errorf("geçersiz medya işlemi")
	}
	script := fmt.Sprintf("tell application %q to %s", app, command)
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		return controlMediaInfo{}, fmt.Errorf("medya komutu başarısız: %s", truncateRunes(strings.TrimSpace(string(out)), 200))
	}
	return controlMediaRead(ctx), nil
}

func controlPower(ctx context.Context, action string, confirm bool) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "restart" || action == "shutdown" {
		if !confirm {
			return "", fmt.Errorf("yeniden başlatma ve kapatma için onay gerekli")
		}
	}
	switch action {
	case "lock":
		if _, err := LockScreen(ctx); err != nil {
			return "", err
		}
		return "Ekran kilitlendi.", nil
	case "sleep":
		switch runtime.GOOS {
		case "darwin":
			return controlAppleScriptPower(ctx, `tell application "System Events" to sleep`, "Bilgisayar uyku moduna geçirilemedi")
		case "windows":
			if err := wincompat.Sleep(); err != nil {
				return "", err
			}
			return "Bilgisayar uyku moduna geçiriliyor.", nil
		default:
			return "", fmt.Errorf("uyku modu bu sistemde desteklenmiyor")
		}
	case "restart":
		switch runtime.GOOS {
		case "darwin":
			return controlAppleScriptPower(ctx, `tell application "System Events" to restart`, "Yeniden başlatma isteği gönderilemedi")
		case "windows":
			if err := wincompat.Restart(); err != nil {
				return "", err
			}
			return "Bilgisayar yeniden başlatılıyor.", nil
		default:
			return "", fmt.Errorf("yeniden başlatma bu sistemde desteklenmiyor")
		}
	case "shutdown":
		switch runtime.GOOS {
		case "darwin":
			return controlAppleScriptPower(ctx, `tell application "System Events" to shut down`, "Kapatma isteği gönderilemedi")
		case "windows":
			if err := wincompat.Shutdown(); err != nil {
				return "", err
			}
			return "Bilgisayar kapatılıyor.", nil
		default:
			return "", fmt.Errorf("kapatma bu sistemde desteklenmiyor")
		}
	default:
		return "", fmt.Errorf("geçersiz güç işlemi")
	}
}

func controlAppleScriptPower(ctx context.Context, script, message string) (string, error) {
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("%s: %s", message, truncateRunes(detail, 200))
	}
	return "İstek gönderildi.", nil
}

func controlMouse(ctx context.Context, req controlMouseRequest) (string, error) {
	if runtime.GOOS == "windows" {
		return wincompat.Mouse(req.Action, req.X, req.Y, req.DX, req.DY, req.Delta)
	}
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("fare kontrolü bu sistemde desteklenmiyor")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "move"
	}
	if action != "move" && action != "move_rel" {
		if ready, known := controlAccessibilityReady(ctx); known && !ready {
			return "", fmt.Errorf("fare kontrolü için Erişilebilirlik izni gerekli: Sistem Ayarları > Gizlilik ve Güvenlik > Erişilebilirlik")
		}
	}
	if action == "scroll" {
		delta := req.Delta
		if delta == 0 {
			delta = -3
		}
		if delta < -30 {
			delta = -30
		}
		if delta > 30 {
			delta = 30
		}
		script := `ObjC.import("CoreGraphics"); var e=$.CGEventCreateScrollWheelEvent(null,$.kCGScrollEventUnitLine,1,` + strconv.Itoa(delta) + `); $.CGEventPost($.kCGHIDEventTap,e); "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "Kaydırıldı.", nil
	}
	if action == "move_rel" {
		dx := req.DX
		dy := req.DY
		if math.IsNaN(dx) || math.IsNaN(dy) {
			return "", fmt.Errorf("geçersiz fare hareketi")
		}
		if dx < -400 {
			dx = -400
		}
		if dx > 400 {
			dx = 400
		}
		if dy < -400 {
			dy = -400
		}
		if dy > 400 {
			dy = 400
		}
		script := `ObjC.import("CoreGraphics"); var b=$.CGDisplayBounds($.CGMainDisplayID()); var e=$.CGEventCreate(null); var p=$.CGEventGetLocation(e); var nx=Math.max(b.origin.x,Math.min(b.origin.x+b.size.width-1,p.x+` + strconv.FormatFloat(dx, 'f', 2, 64) + `)); var ny=Math.max(b.origin.y,Math.min(b.origin.y+b.size.height-1,p.y+` + strconv.FormatFloat(dy, 'f', 2, 64) + `)); $.CGWarpMouseCursorPosition($.CGPointMake(nx,ny)); "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "İmleç taşındı.", nil
	}
	if action == "click_current" || action == "right_current" {
		button := "$.kCGMouseButtonLeft"
		down := "$.kCGEventLeftMouseDown"
		up := "$.kCGEventLeftMouseUp"
		if action == "right_current" {
			button = "$.kCGMouseButtonRight"
			down = "$.kCGEventRightMouseDown"
			up = "$.kCGEventRightMouseUp"
		}
		script := `ObjC.import("CoreGraphics"); var e=$.CGEventCreate(null); var p=$.CGEventGetLocation(e); var d=$.CGEventCreateMouseEvent(null,` + down + `,p,` + button + `); $.CGEventPost($.kCGHIDEventTap,d); var u=$.CGEventCreateMouseEvent(null,` + up + `,p,` + button + `); $.CGEventPost($.kCGHIDEventTap,u); "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "Tıklandı.", nil
	}
	if math.IsNaN(req.X) || math.IsNaN(req.Y) || req.X < 0 || req.X > 1 || req.Y < 0 || req.Y > 1 {
		return "", fmt.Errorf("geçersiz ekran koordinatı")
	}
	x := strconv.FormatFloat(req.X, 'f', 5, 64)
	y := strconv.FormatFloat(req.Y, 'f', 5, 64)
	base := `ObjC.import("CoreGraphics"); var b=$.CGDisplayBounds($.CGMainDisplayID()); var p=$.CGPointMake(b.origin.x+b.size.width*` + x + `,b.origin.y+b.size.height*` + y + `); $.CGWarpMouseCursorPosition(p); `
	switch action {
	case "move":
		if _, err := runJXA(ctx, base+`"ok"`); err != nil {
			return "", err
		}
		return "İmleç taşındı.", nil
	case "click":
		script := base + `var d=$.CGEventCreateMouseEvent(null,$.kCGEventLeftMouseDown,p,$.kCGMouseButtonLeft); $.CGEventPost($.kCGHIDEventTap,d); var u=$.CGEventCreateMouseEvent(null,$.kCGEventLeftMouseUp,p,$.kCGMouseButtonLeft); $.CGEventPost($.kCGHIDEventTap,u); "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "Tıklandı.", nil
	case "right":
		script := base + `var d=$.CGEventCreateMouseEvent(null,$.kCGEventRightMouseDown,p,$.kCGMouseButtonRight); $.CGEventPost($.kCGHIDEventTap,d); var u=$.CGEventCreateMouseEvent(null,$.kCGEventRightMouseUp,p,$.kCGMouseButtonRight); $.CGEventPost($.kCGHIDEventTap,u); "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "Sağ tıklandı.", nil
	case "double":
		script := base + `for (var i=1;i<=2;i++){var d=$.CGEventCreateMouseEvent(null,$.kCGEventLeftMouseDown,p,$.kCGMouseButtonLeft); $.CGEventSetIntegerValueField(d,$.kCGMouseEventClickState,i); $.CGEventPost($.kCGHIDEventTap,d); var u=$.CGEventCreateMouseEvent(null,$.kCGEventLeftMouseUp,p,$.kCGMouseButtonLeft); $.CGEventSetIntegerValueField(u,$.kCGMouseEventClickState,i); $.CGEventPost($.kCGHIDEventTap,u); delay(0.04);} "ok"`
		if _, err := runJXA(ctx, script); err != nil {
			return "", err
		}
		return "Çift tıklandı.", nil
	default:
		return "", fmt.Errorf("geçersiz fare işlemi")
	}
}

func controlClipboardRead(ctx context.Context) (string, error) {
	if runtime.GOOS != "darwin" {
		text, err := GetClipboard()
		if err != nil {
			return "", err
		}
		if text == "clipboard empty" {
			return "", nil
		}
		return text, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "pbpaste").Output()
	if err == nil {
		return truncateRunes(string(out), 100000), nil
	}
	fallback, ferr := exec.CommandContext(cctx, "osascript", "-e", "the clipboard as text").Output()
	if ferr != nil {
		return "", fmt.Errorf("pano okunamadı: %s", truncateRunes(strings.TrimSpace(err.Error()), 200))
	}
	return truncateRunes(string(fallback), 100000), nil
}

func controlClipboardWrite(ctx context.Context, text string) error {
	text = truncateRunes(text, 100000)
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("pano metni boş olamaz")
	}
	if runtime.GOOS != "darwin" {
		_, err := SetClipboard(ctx, text)
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		script := `set the clipboard to "` + appleScriptEscape(text) + `"`
		if fout, ferr := exec.CommandContext(cctx, "osascript", "-e", script).CombinedOutput(); ferr != nil {
			detail := strings.TrimSpace(string(out))
			if detail == "" {
				detail = strings.TrimSpace(string(fout))
			}
			if detail == "" {
				detail = err.Error()
			}
			return fmt.Errorf("panoya yazılamadı: %s", truncateRunes(detail, 200))
		}
	}
	return nil
}

var controlKeyCodes = map[string]int{
	"enter": 36, "return": 36, "tab": 48, "escape": 53, "esc": 53, "backspace": 51,
	"delete": 117, "forwarddelete": 117, "space": 49,
	"up": 126, "down": 125, "left": 123, "right": 124,
	"pageup": 116, "pagedown": 121, "home": 115, "end": 119,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97, "f7": 98, "f8": 100,
	"f9": 101, "f10": 109, "f11": 103, "f12": 111,
}

var controlCharCodes = map[rune]int{
	'a': 0, 's': 1, 'd': 2, 'f': 3, 'h': 4, 'g': 5, 'z': 6, 'x': 7, 'c': 8, 'v': 9,
	'b': 11, 'q': 12, 'w': 13, 'e': 14, 'r': 15, 'y': 16, 't': 17,
	'1': 18, '2': 19, '3': 20, '4': 21, '6': 22, '5': 23, '=': 24, '9': 25, '7': 26,
	'-': 27, '8': 28, '0': 29, ']': 30, 'o': 31, 'u': 32, '[': 33, 'i': 34, 'p': 35,
	'l': 37, 'j': 38, '\'': 39, 'k': 40, ';': 41, '\\': 42, ',': 43, '/': 44, 'n': 45,
	'm': 46, '.': 47, '`': 50,
}

func controlKeyModifiers(list []string) ([]string, error) {
	var out []string
	for _, m := range list {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "cmd", "command", "meta":
			out = append(out, "command down")
		case "ctrl", "control":
			out = append(out, "control down")
		case "alt", "option", "opt":
			out = append(out, "option down")
		case "shift":
			out = append(out, "shift down")
		case "":
		default:
			return nil, fmt.Errorf("geçersiz tuş birleşimi")
		}
	}
	return out, nil
}

func controlEventFlags(modifiers []string) string {
	var flags []string
	for _, m := range modifiers {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "cmd", "command", "meta":
			flags = append(flags, "$.kCGEventFlagMaskCommand")
		case "ctrl", "control":
			flags = append(flags, "$.kCGEventFlagMaskControl")
		case "alt", "option", "opt":
			flags = append(flags, "$.kCGEventFlagMaskAlternate")
		case "shift":
			flags = append(flags, "$.kCGEventFlagMaskShift")
		}
	}
	if len(flags) == 0 {
		return "0"
	}
	return strings.Join(flags, "|")
}

func controlSendKeyCode(ctx context.Context, code int, modifiers []string) (string, error) {
	flags := controlEventFlags(modifiers)
	script := fmt.Sprintf(`ObjC.import("CoreGraphics"); var f=%s; var d=$.CGEventCreateKeyboardEvent(null,%d,true); $.CGEventSetFlags(d,f); $.CGEventPost($.kCGHIDEventTap,d); var u=$.CGEventCreateKeyboardEvent(null,%d,false); $.CGEventSetFlags(u,f); $.CGEventPost($.kCGHIDEventTap,u); "ok"`, flags, code, code)
	if _, err := runJXA(ctx, script); err != nil {
		return "", fmt.Errorf("tuş gönderilemedi: %s", err.Error())
	}
	return "Tuş gönderildi.", nil
}

func controlPressKey(ctx context.Context, key string, modifiers []string) (string, error) {
	if runtime.GOOS == "windows" {
		return wincompat.KeyPress(key, modifiers)
	}
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("klavye kontrolü bu sistemde desteklenmiyor")
	}
	if ready, known := controlAccessibilityReady(ctx); known && !ready {
		return "", fmt.Errorf("klavye kontrolü için Erişilebilirlik izni gerekli: Sistem Ayarları > Gizlilik ve Güvenlik > Erişilebilirlik")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("tuş gerekli")
	}
	mods, err := controlKeyModifiers(modifiers)
	if err != nil {
		return "", err
	}
	if code, ok := controlKeyCodes[strings.ToLower(key)]; ok {
		return controlSendKeyCode(ctx, code, modifiers)
	}
	if len([]rune(key)) == 1 {
		r := []rune(key)[0]
		upper := r >= 'A' && r <= 'Z'
		lookup := r
		if upper {
			lookup = r + ('a' - 'A')
		}
		if code, ok := controlCharCodes[lookup]; ok {
			next := append([]string{}, modifiers...)
			if upper {
				next = append(next, "shift")
			}
			return controlSendKeyCode(ctx, code, next)
		}
		ch := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(key)
		suffix := ""
		if len(mods) > 0 {
			suffix = " using {" + strings.Join(mods, ", ") + "}"
		}
		script := fmt.Sprintf(`tell application "System Events" to keystroke "%s"%s`, ch, suffix)
		out, execErr := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
		if execErr != nil {
			return "", fmt.Errorf("tuş gönderilemedi: %s", truncateRunes(strings.TrimSpace(string(out)), 200))
		}
		return "Tuş gönderildi.", nil
	}
	return "", fmt.Errorf("bilinmeyen tuş")
}

func controlTypeText(ctx context.Context, text string) (string, error) {
	if runtime.GOOS == "windows" {
		return wincompat.TypeText(text)
	}
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("metin yazma bu sistemde desteklenmiyor")
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("metin gerekli")
	}
	if ready, known := controlAccessibilityReady(ctx); known && !ready {
		return "", fmt.Errorf("metin yazmak için Erişilebilirlik izni gerekli: Sistem Ayarları > Gizlilik ve Güvenlik > Erişilebilirlik")
	}
	if err := controlClipboardWrite(ctx, text); err != nil {
		return "", err
	}
	if _, err := controlSendKeyCode(ctx, 9, []string{"cmd"}); err != nil {
		return "", fmt.Errorf("metin yazılamadı: %s", err.Error())
	}
	return "Metin etkin uygulamaya yazıldı.", nil
}

func controlFrameCapture(ctx context.Context, width, quality int, fresh bool) (controlFrame, error) {
	if width <= 0 {
		width = 960
	}
	if width < 240 {
		width = 240
	}
	if width > 1920 {
		width = 1920
	}
	if quality <= 0 {
		quality = 65
	}
	if quality < 30 {
		quality = 30
	}
	if quality > 90 {
		quality = 90
	}
	key := fmt.Sprintf("%d:%d", width, quality)
	if !fresh {
		controlFrameCache.Lock()
		if controlFrameCache.key == key && time.Since(controlFrameCache.at) < 700*time.Millisecond {
			frame := controlFrameCache.frame
			controlFrameCache.Unlock()
			return frame, nil
		}
		controlFrameCache.Unlock()
	}
	controlCaptureMu.Lock()
	defer controlCaptureMu.Unlock()
	if !fresh {
		controlFrameCache.Lock()
		if controlFrameCache.key == key && time.Since(controlFrameCache.at) < 700*time.Millisecond {
			frame := controlFrameCache.frame
			controlFrameCache.Unlock()
			return frame, nil
		}
		controlFrameCache.Unlock()
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	info, _ := macScreenInfo(cctx)
	var frame controlFrame
	if _, _, bridge := controlBridgeConfig(); bridge {
		captured, captureErr := controlBridgeFrame(cctx, width, quality)
		if captureErr != nil {
			return controlFrame{}, captureErr
		}
		frame = captured
	} else if runtime.GOOS == "darwin" {
		raw, err := os.CreateTemp("", "athena-frame-*.jpg")
		if err != nil {
			return controlFrame{}, err
		}
		rawPath := raw.Name()
		_ = raw.Close()
		_ = os.Remove(rawPath)
		defer os.Remove(rawPath)
		out, capErr := exec.CommandContext(cctx, "screencapture", "-x", "-t", "jpg", rawPath).CombinedOutput()
		if capErr != nil {
			return controlFrame{}, controlCaptureError(string(out), capErr)
		}
		st, statErr := os.Stat(rawPath)
		if statErr != nil || st.Size() == 0 {
			return controlFrame{}, controlCaptureError("", fmt.Errorf("empty capture"))
		}
		resized, err := os.CreateTemp("", "athena-frame-out-*.jpg")
		if err != nil {
			return controlFrame{}, err
		}
		resizedPath := resized.Name()
		_ = resized.Close()
		_ = os.Remove(resizedPath)
		defer os.Remove(resizedPath)
		args := []string{"-Z", strconv.Itoa(width), "-s", "format", "jpeg", "-s", "formatOptions", strconv.Itoa(quality), rawPath, "--out", resizedPath}
		out, resizeErr := exec.CommandContext(cctx, "sips", args...).CombinedOutput()
		if resizeErr != nil {
			data, readErr := os.ReadFile(rawPath)
			if readErr != nil {
				return controlFrame{}, controlCaptureError(string(out), readErr)
			}
			frame = controlFrame{Data: data, MIME: "image/jpeg"}
		} else {
			data, readErr := os.ReadFile(resizedPath)
			if readErr != nil {
				return controlFrame{}, readErr
			}
			frame = controlFrame{Data: data, MIME: "image/jpeg"}
		}
	} else if runtime.GOOS == "windows" {
		shot, err := wincompat.CaptureScreen(width, quality, "jpeg")
		if err != nil {
			return controlFrame{}, err
		}
		frame = controlFrame{Data: shot.Data, MIME: shot.MIME, ScreenW: shot.ScreenW, ScreenH: shot.ScreenH, FrameW: shot.FrameW, FrameH: shot.FrameH}
	} else {
		shot, err := TakeScreenshot(cctx)
		if err != nil {
			return controlFrame{}, err
		}
		defer os.Remove(shot)
		data, err := os.ReadFile(shot)
		if err != nil {
			return controlFrame{}, err
		}
		frame = controlFrame{Data: data, MIME: "image/png"}
	}
	if info.Width > 0 && info.Height > 0 {
		frame.ScreenW = info.Width
		frame.ScreenH = info.Height
		frame.ScreenScale = info.Scale
	}
	if frame.FrameW == 0 || frame.FrameH == 0 {
		frame.FrameW, frame.FrameH = controlImageSize(frame.Data)
	}
	frame.At = time.Now().Unix()
	controlFrameCache.Lock()
	controlFrameCache.key = key
	controlFrameCache.frame = frame
	controlFrameCache.at = time.Now()
	controlFrameCache.Unlock()
	return frame, nil
}

func controlImageSize(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func controlBridgeFrame(ctx context.Context, width, quality int) (controlFrame, error) {
	path := fmt.Sprintf("/capture?width=%d&quality=%d&format=jpeg", width, quality)
	code, header, data, err := controlBridgeFetch(ctx, path, 24<<20)
	if err != nil {
		return controlFrame{}, controlCaptureError("", err)
	}
	if code != http.StatusOK {
		return controlFrame{}, controlCaptureError(string(data), fmt.Errorf("capture failed"))
	}
	if len(data) == 0 {
		return controlFrame{}, controlCaptureError("", fmt.Errorf("empty capture"))
	}
	frame := controlFrame{Data: data, MIME: header.Get("Content-Type"), At: time.Now().Unix()}
	if frame.MIME == "" {
		frame.MIME = "image/jpeg"
	}
	frame.ScreenW, _ = strconv.Atoi(header.Get("X-Screen-Width"))
	frame.ScreenH, _ = strconv.Atoi(header.Get("X-Screen-Height"))
	frame.ScreenScale, _ = strconv.ParseFloat(header.Get("X-Screen-Scale"), 64)
	frame.FrameW, _ = strconv.Atoi(header.Get("X-Frame-Width"))
	frame.FrameH, _ = strconv.Atoi(header.Get("X-Frame-Height"))
	return frame, nil
}

func controlBridgeScreenshot(ctx context.Context) ([]byte, error) {
	code, _, data, err := controlBridgeFetch(ctx, "/capture?width=4096&quality=95&format=png", 96<<20)
	if err != nil {
		return nil, controlCaptureError("", err)
	}
	if code != http.StatusOK {
		return nil, controlCaptureError(string(data), fmt.Errorf("capture failed"))
	}
	if len(data) == 0 {
		return nil, controlCaptureError("", fmt.Errorf("empty capture"))
	}
	return data, nil
}

func controlCaptureError(out string, err error) error {
	detail := strings.TrimSpace(out)
	if detail == "" && err != nil {
		detail = err.Error()
	}
	low := strings.ToLower(detail)
	if strings.Contains(low, "could not create image") || strings.Contains(low, "failed to get sources") || strings.Contains(low, "screen recording") || strings.Contains(low, "not authorized") || strings.Contains(low, "empty capture") {
		return fmt.Errorf("Ekran kaydı izni gerekiyor: Sistem Ayarları > Gizlilik ve Güvenlik > Ekran Kaydı bölümünde Athena'ya izin ver")
	}
	if detail != "" {
		return fmt.Errorf("ekran görüntüsü alınamadı: %s", truncateRunes(detail, 200))
	}
	return fmt.Errorf("ekran görüntüsü alınamadı")
}

func controlCopyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

func controlScreenshot(ctx context.Context) (string, string, error) {
	pictures := filepath.Join(sandboxRoot(), "Pictures", "Athena")
	if err := os.MkdirAll(pictures, 0755); err != nil {
		return "", "", err
	}
	name := "athena-" + time.Now().Format("20060102-150405-000") + ".png"
	target := filepath.Join(pictures, name)
	if _, _, bridge := controlBridgeConfig(); bridge {
		data, err := controlBridgeScreenshot(ctx)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return "", "", err
		}
		return target, pictures, nil
	}
	if runtime.GOOS == "darwin" {
		out, err := exec.CommandContext(ctx, "screencapture", "-x", "-t", "png", target).CombinedOutput()
		if err != nil {
			return "", "", controlCaptureError(string(out), err)
		}
		if st, statErr := os.Stat(target); statErr != nil || st.Size() == 0 {
			return "", "", controlCaptureError(string(out), fmt.Errorf("empty capture"))
		}
		return target, pictures, nil
	}
	src, err := TakeScreenshot(ctx)
	if err != nil {
		return "", "", err
	}
	defer os.Remove(src)
	if err := controlCopyFile(src, target, 0644); err != nil {
		return "", "", err
	}
	return target, pictures, nil
}

func controlInbox() string {
	return filepath.Join(sandboxRoot(), "AthenaAktarim")
}

var controlProtectedSegments = map[string]bool{
	".ssh": true, ".gnupg": true, ".aws": true, ".azure": true, ".kube": true,
	".docker": true, ".password-store": true, ".local/share/keyrings": true,
	"library/keychains": true, "appdata/roaming/microsoft/credentials": true,
	"appdata/local/microsoft/credentials": true, "appdata/roaming/microsoft/protect": true,
	".config/gcloud": true, ".config/gh": true, ".config/op": true, ".config/sops": true,
	"ntuser.dat": true, "system32": true, "windows": true, "program files": true,
	"program files (x86)": true, "programdata": true,
}

func controlPathBlocked(full string) bool {
	root := sandboxRoot()
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return true
	}
	rel = filepath.ToSlash(strings.ToLower(rel))
	if rel == "." {
		return false
	}
	if controlProtectedSegments[rel] {
		return true
	}
	for segment := range controlProtectedSegments {
		if strings.HasPrefix(rel, segment+"/") {
			return true
		}
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		if controlProtectedSegments[strings.Join(parts[:i+1], "/")] {
			return true
		}
	}
	return false
}

func controlDeletePath(path string, recursive, confirm bool) (string, error) {
	if !confirm {
		return "", fmt.Errorf("silmek için onay gerekli")
	}
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	root := sandboxRoot()
	if full == root || full == controlInbox() {
		return "", fmt.Errorf("bu klasör silinemez")
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			return "", err
		}
		if len(entries) > 0 && !recursive {
			return "", fmt.Errorf("klasör dolu; silmek için onayı ve klasör seçeneğini işaretle")
		}
		if recursive {
			if err := os.RemoveAll(full); err != nil {
				return "", err
			}
			return filepath.Base(full) + " klasörü silindi.", nil
		}
		if err := os.Remove(full); err != nil {
			return "", err
		}
		return filepath.Base(full) + " klasörü silindi.", nil
	}
	if err := os.Remove(full); err != nil {
		return "", err
	}
	return filepath.Base(full) + " silindi.", nil
}

func controlDefaultDir() string {
	inbox := controlInbox()
	if err := os.MkdirAll(inbox, 0755); err == nil {
		return inbox
	}
	return ""
}

func controlFilesList(path string) (controlFileList, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = controlDefaultDir()
	}
	full, err := resolveSandbox(path)
	if err != nil {
		return controlFileList{}, err
	}
	st, err := os.Stat(full)
	if err != nil {
		return controlFileList{}, err
	}
	if !st.IsDir() {
		return controlFileList{}, fmt.Errorf("klasör değil")
	}
	home := sandboxRoot()
	inbox := controlInbox()
	_ = os.MkdirAll(inbox, 0755)
	parent := ""
	if full != home {
		parent = filepath.Dir(full)
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return controlFileList{}, err
	}
	out := make([]controlFileEntry, 0, len(entries))
	for _, e := range entries {
		if len(out) >= 400 {
			break
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		child := filepath.Join(full, name)
		if controlPathBlocked(child) {
			continue
		}
		entry := controlFileEntry{Name: name, Path: child, Dir: e.IsDir()}
		if info, ierr := e.Info(); ierr == nil {
			if !entry.Dir {
				entry.Size = info.Size()
			}
			entry.Modified = info.ModTime().Unix()
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return controlFileList{Path: full, Parent: parent, Home: home, Inbox: inbox, Entries: out}, nil
}

func controlSafeFileName(raw string) string {
	name := strings.ReplaceAll(raw, "\\", "/")
	name = filepath.Base(name)
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == ':' {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, ".")
	if name == "" {
		name = "athena-dosya"
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	runes := []rune(base)
	if len(runes) > 120 {
		base = string(runes[:120])
	}
	extRunes := []rune(ext)
	if len(extRunes) > 20 {
		ext = string(extRunes[:20])
	}
	return base + ext
}

func controlUniquePath(dir, name string) string {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext))
}

func controlSendFile(ctx context.Context, path string) (string, int64, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", 0, err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", 0, err
	}
	if st.IsDir() {
		return "", 0, fmt.Errorf("klasör gönderilemez")
	}
	inbox := controlInbox()
	if err := os.MkdirAll(inbox, 0755); err != nil {
		return "", 0, err
	}
	if filepath.Dir(full) == inbox {
		return full, st.Size(), nil
	}
	src, err := os.Open(full)
	if err != nil {
		return "", 0, err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(inbox, ".athena-send-*")
	if err != nil {
		return "", 0, err
	}
	tmpPath := tmp.Name()
	copied, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return "", 0, copyErr
		}
		return "", 0, closeErr
	}
	dst := controlUniquePath(inbox, controlSafeFileName(filepath.Base(full)))
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return "", 0, err
	}
	return dst, copied, nil
}

func controlOpenPath(ctx context.Context, path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return OpenFilePath(ctx, full)
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(cctx, "open", full)
	case "linux":
		cmd = exec.CommandContext(cctx, "xdg-open", full)
	case "windows":
		cmd = exec.CommandContext(cctx, "explorer", full)
	default:
		return "", fmt.Errorf("desteklenmeyen sistem")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("klasör açılamadı: %s", truncateRunes(detail, 200))
	}
	return "açıldı " + full, nil
}

func controlRevealPath(ctx context.Context, path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(full); err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(cctx, "open", "-R", full)
	case "windows":
		cmd = exec.CommandContext(cctx, "explorer", "/select,"+full)
	case "linux":
		cmd = exec.CommandContext(cctx, "xdg-open", filepath.Dir(full))
	default:
		return "", fmt.Errorf("desteklenmeyen sistem")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("konum gösterilemedi: %s", truncateRunes(detail, 200))
	}
	return "gösteriliyor " + full, nil
}

func (s *Server) controlYouTube(ctx context.Context, query, mode string) (string, error) {
	query = strings.TrimSpace(truncateRunes(query, 200))
	mode = strings.ToLower(strings.TrimSpace(mode))
	var target string
	if mode == "music" {
		target = "https://music.youtube.com"
		if query != "" {
			target += "/search?q=" + url.QueryEscape(query)
		}
	} else {
		target = "https://www.youtube.com"
		if query != "" {
			target += "/results?search_query=" + url.QueryEscape(query)
		}
	}
	return s.agent.browser.OpenURL(ctx, target, "")
}

func controlPlatformURL(platform, query string) (string, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))
	platform = strings.NewReplacer("_", "", "-", "", " ", "").Replace(platform)
	query = strings.TrimSpace(truncateRunes(query, 200))
	q := url.QueryEscape(query)
	switch platform {
	case "", "youtube", "yt":
		if query == "" {
			return "https://www.youtube.com", nil
		}
		return "https://www.youtube.com/results?search_query=" + q, nil
	case "youtubemusic", "ytmusic", "music":
		if query == "" {
			return "https://music.youtube.com", nil
		}
		return "https://music.youtube.com/search?q=" + q, nil
	case "google":
		if query == "" {
			return "https://www.google.com", nil
		}
		return "https://www.google.com/search?q=" + q, nil
	case "spotify":
		if query == "" {
			return "https://open.spotify.com", nil
		}
		return "https://open.spotify.com/search/" + q, nil
	case "github":
		if query == "" {
			return "https://github.com", nil
		}
		return "https://github.com/search?q=" + q + "&type=repositories", nil
	case "reddit":
		if query == "" {
			return "https://www.reddit.com", nil
		}
		return "https://www.reddit.com/search/?q=" + q, nil
	case "x", "twitter":
		if query == "" {
			return "https://x.com", nil
		}
		return "https://x.com/search?q=" + q, nil
	case "instagram":
		if query == "" {
			return "https://www.instagram.com", nil
		}
		return "https://www.instagram.com/explore/search/keyword/?q=" + q, nil
	case "tiktok":
		if query == "" {
			return "https://www.tiktok.com", nil
		}
		return "https://www.tiktok.com/search?q=" + q, nil
	case "netflix":
		if query == "" {
			return "https://www.netflix.com", nil
		}
		return "https://www.netflix.com/search?q=" + q, nil
	case "twitch":
		if query == "" {
			return "https://www.twitch.tv", nil
		}
		return "https://www.twitch.tv/search?term=" + q, nil
	case "amazon":
		if query == "" {
			return "https://www.amazon.com.tr", nil
		}
		return "https://www.amazon.com.tr/s?k=" + q, nil
	case "trendyol":
		if query == "" {
			return "https://www.trendyol.com", nil
		}
		return "https://www.trendyol.com/sr?q=" + q, nil
	case "hepsiburada":
		if query == "" {
			return "https://www.hepsiburada.com", nil
		}
		return "https://www.hepsiburada.com/ara?q=" + q, nil
	case "linkedin":
		if query == "" {
			return "https://www.linkedin.com", nil
		}
		return "https://www.linkedin.com/search/results/all/?keywords=" + q, nil
	case "discord":
		return "https://discord.com/app", nil
	case "whatsapp":
		return "https://web.whatsapp.com", nil
	default:
		if query == "" {
			return "", fmt.Errorf("bilinmeyen platform")
		}
		return "https://duckduckgo.com/?q=" + q, nil
	}
}

func controlOpenPlatform(ctx context.Context, platform, query string) (string, error) {
	target, err := controlPlatformURL(platform, query)
	if err != nil {
		return "", err
	}
	browser, err := NewBrowser()
	if err != nil {
		return "", err
	}
	return browser.OpenURL(ctx, target, "")
}

func controlOpenSettings(ctx context.Context, section string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("sistem ayarları kısayolu bu sistemde desteklenmiyor")
	}
	target := "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
	switch strings.ToLower(strings.TrimSpace(section)) {
	case "screen", "screen_recording", "ekran":
		target = "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"
	case "automation", "otomasyon":
		target = "x-apple.systempreferences:com.apple.preference.security?Privacy_Automation"
	case "microphone", "mikrofon":
		target = "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"
	}
	cmd := exec.CommandContext(ctx, "open", target)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sistem ayarları açılamadı: %s", truncateRunes(err.Error(), 200))
	}
	return nil
}

func controlOpenApp(ctx context.Context, name string) (string, error) {
	resolved, err := OpenApp(ctx, name)
	if err != nil {
		return "", err
	}
	return resolved + " açıldı.", nil
}

func controlFrontmost(ctx context.Context) (string, error) {
	if runtime.GOOS != "darwin" {
		return FrontmostApp(ctx)
	}
	out, err := runJXA(ctx, `ObjC.import("AppKit"); var a=$.NSWorkspace.sharedWorkspace.frontmostApplication; a ? ObjC.unwrap(a.localizedName) : ""`)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(out)
	if name == "" {
		return "", fmt.Errorf("unknown app")
	}
	return name, nil
}

func controlApps(ctx context.Context) ([]string, string, error) {
	apps, err := ListApps()
	if err != nil {
		return nil, "", err
	}
	front := ""
	if name, ferr := controlFrontmost(ctx); ferr == nil {
		front = name
	}
	return apps, front, nil
}

type controlVolumeRequest struct {
	Level int   `json:"level"`
	Muted *bool `json:"muted"`
}

type controlMediaRequest struct {
	Action string `json:"action"`
}

type controlPowerRequest struct {
	Action  string `json:"action"`
	Confirm bool   `json:"confirm"`
}

type controlAppRequest struct {
	Name string `json:"name"`
}

type controlPathRequest struct {
	Path string `json:"path"`
	Open bool   `json:"open"`
}

type controlYouTubeRequest struct {
	Query string `json:"query"`
	Mode  string `json:"mode"`
}

type controlSearchRequest struct {
	Platform string `json:"platform"`
	Query    string `json:"query"`
}

type controlSettingsRequest struct {
	Section string `json:"section"`
}

type controlClipboardRequest struct {
	Text string `json:"text"`
}

type controlTypeRequest struct {
	Text string `json:"text"`
}

type controlKeyRequest struct {
	Key       string   `json:"key"`
	Modifiers []string `json:"modifiers"`
}

type controlMouseRequest struct {
	Action string  `json:"action"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	DX     float64 `json:"dx"`
	DY     float64 `json:"dy"`
	Delta  int     `json:"delta"`
}

func (s *Server) handleControlStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	refresh := strings.TrimSpace(r.URL.Query().Get("refresh")) == "1"
	ctx := r.Context()
	resp := controlStatusResponse{
		OS:    runtime.GOOS,
		Home:  sandboxRoot(),
		Inbox: controlInbox(),
		At:    time.Now().Unix(),
	}
	volumeCtx, cancelVolume := context.WithTimeout(ctx, 1200*time.Millisecond)
	resp.Volume = controlVolumeRead(volumeCtx)
	cancelVolume()
	mediaTimeout := 1200 * time.Millisecond
	if runtime.GOOS == "windows" {
		mediaTimeout = 5 * time.Second
	}
	mediaCtx, cancelMedia := context.WithTimeout(ctx, mediaTimeout)
	if refresh {
		resp.Media = controlMediaRead(mediaCtx)
	} else {
		resp.Media = controlMediaPlaceholder(mediaCtx)
	}
	cancelMedia()
	screenCtx, cancelScreen := context.WithTimeout(ctx, 1200*time.Millisecond)
	if info, err := macScreenInfo(screenCtx); err == nil {
		resp.Screen = info
	} else if runtime.GOOS == "windows" {
		if sw, sh, winErr := wincompat.ScreenInfo(); winErr == nil {
			resp.Screen = controlScreenInfo{Width: sw, Height: sh, Scale: 1}
		}
	}
	cancelScreen()
	permCtx, cancelPerm := context.WithTimeout(ctx, 6*time.Second)
	resp.Permissions = controlPermissionsRead(permCtx, refresh)
	cancelPerm()
	frontCtx, cancelFront := context.WithTimeout(ctx, 800*time.Millisecond)
	if name, err := controlFrontmost(frontCtx); err == nil {
		resp.Frontmost = name
	}
	cancelFront()
	writeJSON(w, 200, resp)
}

func (s *Server) handleControlScreen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	width, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("width")))
	quality, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("quality")))
	frame, err := controlFrameCapture(r.Context(), width, quality, false)
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	w.Header().Set("Content-Type", frame.MIME)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Screen-Width", strconv.Itoa(frame.ScreenW))
	w.Header().Set("X-Screen-Height", strconv.Itoa(frame.ScreenH))
	w.Header().Set("X-Frame-Width", strconv.Itoa(frame.FrameW))
	w.Header().Set("X-Frame-Height", strconv.Itoa(frame.FrameH))
	w.Header().Set("X-Frame-At", strconv.FormatInt(frame.At, 10))
	_, _ = w.Write(frame.Data)
}

func (s *Server) handleControlScreenshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	path, dir, err := controlScreenshot(ctx)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": path, "dir": dir, "name": filepath.Base(path)})
}

func (s *Server) handleControlVolume(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, controlVolumeRead(r.Context()))
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req controlVolumeRequest
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		if err := controlVolumeSet(r.Context(), req.Level, req.Muted); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "volume": controlVolumeRead(r.Context())})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleControlMedia(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, controlMediaRead(r.Context()))
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req controlMediaRequest
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		media, err := controlMediaAction(r.Context(), req.Action)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "media": media})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleControlPower(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlPowerRequest
	if !decodeJSON(w, r, 4<<10, &req) {
		return
	}
	message, err := controlPower(r.Context(), req.Action, req.Confirm)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlApps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	apps, front, err := controlApps(ctx)
	if err != nil {
		writeErr(w, 500, "uygulama listesi okunamadı")
		return
	}
	writeJSON(w, 200, map[string]any{"apps": apps, "frontmost": front})
}

func (s *Server) handleControlApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlAppRequest
	if !decodeJSON(w, r, 4<<10, &req) {
		return
	}
	message, err := controlOpenApp(r.Context(), req.Name)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message, "name": strings.TrimSpace(req.Name)})
}

func (s *Server) handleControlOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlPathRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	message, err := controlOpenPath(r.Context(), req.Path)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlReveal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlPathRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	message, err := controlRevealPath(r.Context(), req.Path)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlYouTube(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlYouTubeRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	target, err := s.controlYouTube(r.Context(), req.Query, req.Mode)
	if err != nil {
		writeErr(w, 400, "YouTube açılamadı")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "url": target})
}

func (s *Server) handleControlSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlSearchRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	target, err := controlPlatformURL(req.Platform, req.Query)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	opened, err := s.agent.browser.OpenURL(r.Context(), target, "")
	if err != nil {
		writeErr(w, 400, "arama açılamadı")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "url": opened})
}

func (s *Server) handleControlSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlSettingsRequest
	if !decodeJSON(w, r, 4<<10, &req) {
		return
	}
	if err := controlOpenSettings(r.Context(), req.Section); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleControlClipboard(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		text, err := controlClipboardRead(r.Context())
		if err != nil {
			writeErr(w, 500, "pano okunamadı")
			return
		}
		writeJSON(w, 200, map[string]any{"text": text})
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req controlClipboardRequest
		if !decodeJSON(w, r, 256<<10, &req) {
			return
		}
		if err := controlClipboardWrite(r.Context(), req.Text); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		text, _ := controlClipboardRead(r.Context())
		writeJSON(w, 200, map[string]any{"ok": true, "text": text})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleControlType(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlTypeRequest
	if !decodeJSON(w, r, 256<<10, &req) {
		return
	}
	message, err := controlTypeText(r.Context(), req.Text)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlKeyRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	message, err := controlPressKey(r.Context(), req.Key, req.Modifiers)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlMouse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	var req controlMouseRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	continuous := action == "move" || action == "move_rel" || action == "scroll"
	var allowed bool
	if continuous {
		allowed = s.checkRateFast(w, r)
	} else {
		allowed = s.checkRate(w, r, true)
	}
	if !allowed {
		return
	}
	message, err := controlMouse(r.Context(), req)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleControlFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	list, err := controlFilesList(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, "klasör okunamadı: "+truncateRunes(err.Error(), 200))
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleControlUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	reader, err := r.MultipartReader()
	if err != nil {
		writeErr(w, 400, "yükleme formu geçersiz")
		return
	}
	inbox := controlInbox()
	if err := os.MkdirAll(inbox, 0755); err != nil {
		writeErr(w, 500, "aktarım klasörü oluşturulamadı")
		return
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if strings.Contains(err.Error(), "request body too large") {
				writeErr(w, 413, "dosya çok büyük")
				return
			}
			writeErr(w, 400, "yükleme okunamadı")
			return
		}
		if part.FileName() == "" {
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			continue
		}
		name := controlSafeFileName(part.FileName())
		tmp, err := os.CreateTemp(inbox, ".athena-upload-*")
		if err != nil {
			_ = part.Close()
			writeErr(w, 500, "dosya oluşturulamadı")
			return
		}
		tmpPath := tmp.Name()
		copied, copyErr := io.Copy(tmp, part)
		closeErr := tmp.Close()
		_ = part.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(tmpPath)
			if copyErr != nil && strings.Contains(copyErr.Error(), "request body too large") {
				writeErr(w, 413, "dosya çok büyük")
				return
			}
			writeErr(w, 500, "dosya yazılamadı")
			return
		}
		dst := controlUniquePath(inbox, name)
		if err := os.Rename(tmpPath, dst); err != nil {
			_ = os.Remove(tmpPath)
			writeErr(w, 500, "dosya kaydedilemedi")
			return
		}
		opened := false
		openError := ""
		if r.URL.Query().Get("open") != "0" {
			if _, err := controlOpenPath(r.Context(), dst); err != nil {
				openError = err.Error()
			} else {
				opened = true
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": filepath.Base(dst), "path": dst, "size": copied, "inbox": inbox, "opened": opened, "open_error": openError})
		return
	}
	writeErr(w, 400, "dosya bulunamadı")
}

func (s *Server) handleControlDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, false) {
		return
	}
	full, err := resolveSandbox(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, "geçersiz dosya yolu")
		return
	}
	f, err := os.Open(full)
	if err != nil {
		writeErr(w, 404, "dosya bulunamadı")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writeErr(w, 400, "dosya değil")
		return
	}
	name := filepath.Base(full)
	safeName := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(name)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+safeName+"\"; filename*=UTF-8''"+url.PathEscape(name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, st.ModTime(), f)
}

func (s *Server) handleControlSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method not allowed")
		return
	}
	if !s.checkRate(w, r, true) {
		return
	}
	var req controlPathRequest
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	dst, size, err := controlSendFile(r.Context(), req.Path)
	if err != nil {
		writeErr(w, 400, "dosya gönderilemedi: "+truncateRunes(err.Error(), 200))
		return
	}
	opened := false
	openError := ""
	if req.Open {
		if _, err := controlOpenPath(r.Context(), dst); err != nil {
			openError = err.Error()
		} else {
			opened = true
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": dst, "name": filepath.Base(dst), "size": size, "inbox": controlInbox(), "opened": opened, "open_error": openError})
}
