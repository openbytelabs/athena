package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	linuxcompat "athena/backend/linux"
	wincompat "athena/backend/windows"
	"github.com/gorilla/websocket"
	"github.com/robfig/cron/v3"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

type Browser struct{}

func NewBrowser() (*Browser, error) {
	return &Browser{}, nil
}

var urlAliases = map[string]string{
	"youtube":                "https://www.youtube.com",
	"youtube.com":            "https://www.youtube.com",
	"youtu.be":               "https://www.youtube.com",
	"discord":                "https://discord.com/app",
	"discord.com":            "https://discord.com/app",
	"discordapp.com":         "https://discord.com/app",
	"instagram":              "https://www.instagram.com",
	"instagram.com":          "https://www.instagram.com",
	"spotify":                "https://open.spotify.com",
	"open.spotify.com":       "https://open.spotify.com",
	"netflix":                "https://www.netflix.com",
	"netflix.com":            "https://www.netflix.com",
	"github":                 "https://github.com",
	"github.com":             "https://github.com",
	"x":                      "https://x.com",
	"x.com":                  "https://x.com",
	"twitter":                "https://x.com",
	"twitter.com":            "https://x.com",
	"whatsapp":               "https://web.whatsapp.com",
	"web.whatsapp.com":       "https://web.whatsapp.com",
	"gmail":                  "https://mail.google.com",
	"mail.google.com":        "https://mail.google.com",
	"google":                 "https://www.google.com",
	"google.com":             "https://www.google.com",
	"chatgpt":                "https://chatgpt.com",
	"chatgpt.com":            "https://chatgpt.com",
	"twitch":                 "https://www.twitch.tv",
	"twitch.tv":              "https://www.twitch.tv",
	"reddit":                 "https://www.reddit.com",
	"reddit.com":             "https://www.reddit.com",
	"linkedin":               "https://www.linkedin.com",
	"linkedin.com":           "https://www.linkedin.com",
	"facebook":               "https://www.facebook.com",
	"facebook.com":           "https://www.facebook.com",
	"tiktok":                 "https://www.tiktok.com",
	"tiktok.com":             "https://www.tiktok.com",
	"steam":                  "https://store.steampowered.com",
	"store.steampowered.com": "https://store.steampowered.com",
	"medium":                 "https://medium.com",
	"medium.com":             "https://medium.com",
	"figma":                  "https://www.figma.com",
	"figma.com":              "https://www.figma.com",
	"notion":                 "https://www.notion.so",
	"notion.so":              "https://www.notion.so",
	"amazon":                 "https://www.amazon.com.tr",
	"amazon.com":             "https://www.amazon.com",
	"amazon.com.tr":          "https://www.amazon.com.tr",
	"trendyol":               "https://www.trendyol.com",
	"trendyol.com":           "https://www.trendyol.com",
	"hepsiburada":            "https://www.hepsiburada.com",
	"hepsiburada.com":        "https://www.hepsiburada.com",
	"sahibinden":             "https://www.sahibinden.com",
	"sahibinden.com":         "https://www.sahibinden.com",
	"eksisozluk":             "https://eksisozluk.com",
	"eksisozluk.com":         "https://eksisozluk.com",
	"yandex":                 "https://yandex.com.tr",
	"yandex.com.tr":          "https://yandex.com.tr",
	"bing":                   "https://www.bing.com",
	"bing.com":               "https://www.bing.com",
	"duckduckgo":             "https://duckduckgo.com",
	"duckduckgo.com":         "https://duckduckgo.com",
}

var openIntentRe = regexp.MustCompile(`(?i)(?:^|[^a-zçğıöşü0-9])(aç|ac|açar|acar|açsana|acsana|git|gir|başlat|baslat|open|launch|start)(?:[^a-zçğıöşü0-9]|$)`)

var knownTLDs = map[string]bool{
	"com": true, "net": true, "org": true, "io": true, "co": true, "app": true,
	"dev": true, "edu": true, "gov": true, "tv": true, "me": true, "xyz": true,
	"site": true, "online": true, "shop": true, "blog": true, "ai": true,
	"tr": true, "de": true, "fr": true, "uk": true, "us": true, "jp": true,
}

func hostHasKnownTLD(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return false
	}
	if knownTLDs[parts[len(parts)-1]] {
		return true
	}
	if len(parts) >= 3 && parts[len(parts)-1] == "tr" && knownTLDs[parts[len(parts)-2]] {
		return true
	}
	return false
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func DetectOpenIntent(userMsg string) (string, string, bool) {
	lower := strings.ToLower(userMsg)
	if !openIntentRe.MatchString(lower) {
		return "", "", false
	}
	best := ""
	for k := range urlAliases {
		if !siteMatches(lower, k) {
			continue
		}
		if len(k) > len(best) {
			best = k
		}
	}
	if best == "" {
		for _, tok := range strings.Fields(lower) {
			t := strings.Trim(tok, " \"'“”‘’()[]{}.,;:!?…")
			if !strings.Contains(t, ".") || strings.Contains(t, "@") {
				continue
			}
			target, ok := validateURL(canonicalURL(t))
			if !ok || !hostHasKnownTLD(hostOf(target)) {
				continue
			}
			return target, t, true
		}
		return "", "", false
	}
	return urlAliases[best], best, true
}

func siteMatches(lower, key string) bool {
	if len(key) > 3 {
		return strings.Contains(lower, key)
	}
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(key) + `\b`)
	return re.MatchString(lower)
}

func canonicalURL(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	s = strings.TrimSuffix(s, "/")
	if v, ok := urlAliases[s]; ok {
		return v
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "https://" + raw
	}
	return raw
}

func (b *Browser) OpenURL(ctx context.Context, rawURL, waitFor string) (string, error) {
	clean, ok := validateURL(canonicalURL(rawURL))
	if !ok {
		return "", fmt.Errorf("invalid url")
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(cctx, "open", clean)
	case "linux":
		cmd = exec.CommandContext(cctx, "xdg-open", clean)
	case "windows":
		cmd = exec.CommandContext(cctx, "rundll32", "url.dll,FileProtocolHandler", clean)
	default:
		return "", fmt.Errorf("unsupported os %s", runtime.GOOS)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("url açılamadı: %s", truncateRunes(detail, 200))
	}
	return clean, nil
}

func validateURL(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 2048 {
		return "", false
	}
	for _, c := range s {
		if c < 0x21 || c == 0x7f {
			return "", false
		}
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "://") {
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return "", false
		}
	} else {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	if u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := u.Hostname()
	if host == "" || len(host) > 253 {
		return "", false
	}
	return u.String(), true
}

func cleanHost(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > 253 {
		return "", false
	}
	if strings.ContainsAny(s, " \t\r\n/:@#?&=+%") {
		return "", false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return "", false
		}
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, ".") || strings.HasSuffix(s, "-") {
		return "", false
	}
	if strings.Contains(s, "..") {
		return "", false
	}
	return s, true
}

var sharedHTTPClient = &http.Client{Timeout: 30 * time.Second}

var downloadHTTPClient = &http.Client{Timeout: 15 * time.Minute}

func truncatedUpstream(b []byte) string {
	s := strings.Map(func(c rune) rune {
		if c == '\n' || c == '\r' {
			return ' '
		}
		return c
	}, strings.TrimSpace(string(b)))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func (b *Browser) Close() {}

func PingHost(ctx context.Context, host string) (float64, error) {
	clean, valid := cleanHost(host)
	if !valid {
		return 0, fmt.Errorf("invalid host")
	}
	host = clean
	ports := []string{"443", "80"}
	var total time.Duration
	var ok int
	d := net.Dialer{Timeout: 3 * time.Second}
	for _, p := range ports {
		start := time.Now()
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, p))
		if err == nil {
			_ = conn.Close()
			total += time.Since(start)
			ok++
		}
	}
	if ok == 0 {
		return 0, fmt.Errorf("no reachable port for %s", host)
	}
	return float64(total.Microseconds()) / float64(ok) / 1000.0, nil
}

var cpuUsageSample struct {
	mu     sync.Mutex
	total  float64
	idle   float64
	at     time.Time
	value  float64
	seeded bool
}

func sampleCPUPercent() float64 {
	times, err := cpu.Times(false)
	cpuUsageSample.mu.Lock()
	defer cpuUsageSample.mu.Unlock()
	if err != nil || len(times) == 0 {
		return cpuUsageSample.value
	}
	t := times[0]
	total := t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal
	idle := t.Idle + t.Iowait
	now := time.Now()
	if cpuUsageSample.seeded && now.Sub(cpuUsageSample.at) < 250*time.Millisecond {
		return cpuUsageSample.value
	}
	if cpuUsageSample.seeded {
		deltaTotal := total - cpuUsageSample.total
		deltaIdle := idle - cpuUsageSample.idle
		if deltaTotal > 0 {
			value := (deltaTotal - deltaIdle) / deltaTotal * 100
			if value < 0 {
				value = 0
			} else if value > 100 {
				value = 100
			}
			cpuUsageSample.value = value
		}
	}
	cpuUsageSample.total = total
	cpuUsageSample.idle = idle
	cpuUsageSample.at = now
	cpuUsageSample.seeded = true
	return cpuUsageSample.value
}

func SystemSnapshotNow() SystemSnapshot {
	snap := SystemSnapshot{
		Timestamp: now(),
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	if info, err := cpu.Info(); err == nil && len(info) > 0 {
		snap.CPUModel = info[0].ModelName
	}
	if cores, err := cpu.Counts(true); err == nil {
		snap.CPUCores = cores
	}
	snap.CPUUsage = sampleCPUPercent()
	if v, err := mem.VirtualMemory(); err == nil {
		snap.RAMTotalGB = float64(v.Total) / (1024 * 1024 * 1024)
		snap.RAMUsedGB = float64(v.Used) / (1024 * 1024 * 1024)
		snap.RAMPercent = v.UsedPercent
	}
	if v, err := disk.Usage("/"); err == nil {
		snap.DiskTotalGB = float64(v.Total) / (1024 * 1024 * 1024)
		snap.DiskFreeGB = float64(v.Free) / (1024 * 1024 * 1024)
		snap.DiskPercent = v.UsedPercent
	}
	if b, err := batteryShell(); err == nil {
		snap.BatteryPct = b.pct
		snap.Charging = b.charging
	}
	return snap
}

func batteryShell() (struct {
	pct      float64
	charging bool
}, error) {
	var out struct {
		pct      float64
		charging bool
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return out, fmt.Errorf("battery unsupported on %s", runtime.GOOS)
	}
	if runtime.GOOS == "windows" {
		return batteryWindows()
	}
	cmd := exec.Command("pmset", "-g", "batt")
	if runtime.GOOS == "linux" {
		cmd = linuxcompat.BatteryCmd()
	}
	b, err := cmd.Output()
	if err != nil {
		return out, err
	}
	str := string(b)
	num := strings.IndexFunc(str, func(r rune) bool { return r >= '0' && r <= '9' })
	if num < 0 {
		return out, fmt.Errorf("no battery reading")
	}
	end := num
	for end < len(str) && str[end] >= '0' && str[end] <= '9' {
		end++
	}
	pct, _ := strconv.Atoi(str[num:end])
	out.pct = float64(pct)
	out.charging = strings.Contains(strings.ToLower(str), "charging") && !strings.Contains(strings.ToLower(str), "discharging")
	return out, nil
}

var batteryCache struct {
	sync.Mutex
	valid    bool
	at       time.Time
	pct      float64
	charging bool
}

func batteryWindows() (struct {
	pct      float64
	charging bool
}, error) {
	var out struct {
		pct      float64
		charging bool
	}
	batteryCache.Lock()
	defer batteryCache.Unlock()
	if batteryCache.valid && time.Since(batteryCache.at) < time.Minute {
		out.pct = batteryCache.pct
		out.charging = batteryCache.charging
		return out, nil
	}
	b, err := wincompat.BatteryCmd().Output()
	if err != nil {
		return out, err
	}
	str := strings.TrimSpace(string(b))
	if str == "" || strings.Contains(str, "nobattery") {
		return out, fmt.Errorf("no battery")
	}
	for _, part := range strings.Split(str, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "pct":
			if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil {
				out.pct = float64(n)
			}
		case "charging":
			out.charging = strings.EqualFold(strings.TrimSpace(kv[1]), "true")
		}
	}
	batteryCache.pct = out.pct
	batteryCache.charging = out.charging
	batteryCache.at = time.Now()
	batteryCache.valid = true
	return out, nil
}

type Monitor struct {
	mu   sync.RWMutex
	snap SystemSnapshot
	subs map[chan SystemSnapshot]struct{}
	sMu  sync.Mutex
}

func NewMonitor() *Monitor {
	m := &Monitor{subs: make(map[chan SystemSnapshot]struct{})}
	m.snap = SystemSnapshotNow()
	go m.loop()
	return m
}

func (m *Monitor) Latest() SystemSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.snap
}

func (m *Monitor) Subscribe() chan SystemSnapshot {
	ch := make(chan SystemSnapshot, 4)
	m.sMu.Lock()
	m.subs[ch] = struct{}{}
	m.sMu.Unlock()
	return ch
}

func (m *Monitor) Unsubscribe(ch chan SystemSnapshot) {
	m.sMu.Lock()
	delete(m.subs, ch)
	m.sMu.Unlock()
	close(ch)
}

func (m *Monitor) loop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		s := SystemSnapshotNow()
		m.mu.Lock()
		m.snap = s
		m.mu.Unlock()
		m.sMu.Lock()
		for ch := range m.subs {
			select {
			case ch <- s:
			default:
			}
		}
		m.sMu.Unlock()
	}
}

func TranscribeAudio(ctx context.Context, apiKey, model, language string, audio []byte, filename string) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(audio); err != nil {
		return "", err
	}
	_ = w.WriteField("model", model)
	if language != "" {
		_ = w.WriteField("language", language)
	}
	_ = w.WriteField("response_format", "json")
	_ = w.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.groq.com/openai/v1/audio/transcriptions", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("whisper %d: %s", resp.StatusCode, truncatedUpstream(b))
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	return out.Text, nil
}

func StripThink(s string) string {
	for {
		i := strings.Index(s, "<think>")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "</think>")
		if j < 0 {
			s = s[:i]
			break
		}
		s = s[:i] + s[i+j+len("</think>"):]
	}
	return strings.TrimSpace(s)
}

func DescribeSystemSnapshot(s SystemSnapshot) string {
	battery := fmt.Sprintf("Batarya yüzde %d", int(math.Round(s.BatteryPct)))
	if s.Charging {
		battery += " ve şarjda"
	} else {
		battery += " ve şarjda değil"
	}
	return fmt.Sprintf(
		"İşlemci %s, %d çekirdek, kullanım yüzde %d. RAM %d GB, yüzde %d dolu. Disk yüzde %d dolu, %d GB boş alan var. %s.",
		s.CPUModel, s.CPUCores, int(math.Round(s.CPUUsage)), int(math.Round(s.RAMTotalGB)),
		int(math.Round(s.RAMPercent)), int(math.Round(s.DiskPercent)), int(math.Round(s.DiskFreeGB)), battery,
	)
}

func SanitizeForSpeech(s string) string {
	s = StripThink(s)
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '[' && i+1 < len(runes) && runes[i+1] == '[' {
			end := i + 2
			for end+1 < len(runes) && !(runes[end] == ']' && runes[end+1] == ']') {
				end++
			}
			if end+1 < len(runes) {
				b.WriteString(string(runes[i : end+2]))
				i = end + 1
				continue
			}
		}
		if r == '*' || r == '_' || r == '`' || r == '~' {
			continue
		}
		if isEmojiRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF:
		return true
	case r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r >= 0xFE00 && r <= 0xFE0F:
		return true
	case r == 0x200D || r == 0x20E3:
		return true
	}
	return false
}

type sayVoice struct {
	name   string
	locale string
}

var (
	sayVoicesOnce sync.Once
	sayVoices     []sayVoice
)

func listSayVoices() []sayVoice {
	sayVoicesOnce.Do(func() {
		out, err := exec.Command("say", "-v", "?").CombinedOutput()
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(out), "\n") {
			i := strings.Index(line, "#")
			if i < 0 {
				continue
			}
			fields := strings.Fields(strings.TrimSpace(line[:i]))
			if len(fields) < 2 {
				continue
			}
			locale := fields[len(fields)-1]
			if len(locale) != 5 || locale[2] != '_' {
				continue
			}
			sayVoices = append(sayVoices, sayVoice{name: strings.Join(fields[:len(fields)-1], " "), locale: locale})
		}
	})
	return sayVoices
}

func resolveSayVoice(preferred string) string {
	preferred = strings.TrimSpace(preferred)
	if preferred == "" || len(preferred) > 64 {
		return ""
	}
	for _, c := range preferred {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == ' ' || c == '_' || c == '-') {
			return ""
		}
	}
	for _, v := range listSayVoices() {
		if strings.EqualFold(v.name, preferred) {
			return v.name
		}
	}
	return ""
}

var edgeVoiceRe = regexp.MustCompile(`^[a-z]{2}-[A-Z]{2}-[A-Za-z]+Neural$`)

func edgeVoice(name string) string {
	name = strings.TrimSpace(name)
	if edgeVoiceRe.MatchString(name) {
		return name
	}
	return "tr-TR-AhmetNeural"
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (uint(i) * 8))
		}
	}
	return fmt.Sprintf("%x", b)
}

func synthesizeEdge(ctx context.Context, voice, text string) ([]byte, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	hdr := http.Header{}
	hdr.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	hdr.Set("Origin", "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfoldn")
	conn, _, err := dialer.DialContext(ctx, "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1?TrustedClientToken=6A5AA1D4-DF61-4D9B-AE2B-4F525B72A7C4", hdr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ts := time.Now().UTC().Format("Mon Jan 02 2006 15:04:05 GMT-0700 (MST)")
	reqID := randHex(16)
	config := "X-Timestamp:" + ts + "\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n" + `{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"false","wordBoundaryEnabled":"true"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`
	ssml := "X-RequestId:" + reqID + "\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:" + ts + "\r\nPath:ssml\r\n\r\n" + `<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='tr-TR'><voice name='` + voice + `'><prosody rate='+0%' pitch='+0Hz'>` + xmlEscape(text) + `</prosody></voice></speak>`
	if err := conn.WriteMessage(websocket.TextMessage, []byte(config)); err != nil {
		return nil, err
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssml)); err != nil {
		return nil, err
	}
	var audio bytes.Buffer
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
			return nil, err
		}
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		if mt == websocket.BinaryMessage {
			if i := bytes.Index(data, []byte("\r\n\r\n")); i >= 0 {
				audio.Write(data[i+4:])
				if audio.Len() > 4<<20 {
					return nil, fmt.Errorf("audio too large")
				}
			}
			continue
		}
		if bytes.Contains(data, []byte("Path:turn.end")) {
			break
		}
	}
	if audio.Len() == 0 {
		return nil, fmt.Errorf("empty audio")
	}
	return audio.Bytes(), nil
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;").Replace(s)
}

func SynthesizeSpeech(ctx context.Context, log *slog.Logger, voice, text string) ([]byte, string, error) {
	text = strings.Map(func(c rune) rune {
		if c == 0 {
			return -1
		}
		return c
	}, strings.TrimSpace(truncateRunes(text, 1000)))
	if text == "" {
		return nil, "", fmt.Errorf("empty text")
	}
	if wav, err := synthesizeSherpa(ctx, text); err == nil && len(wav) > 0 {
		log.Info("tts engine", "engine", "sherpa", "bytes", len(wav))
		return wav, "audio/wav", nil
	} else if err != nil {
		log.Warn("sherpa tts failed, trying piper", "err", err)
	}
	if wav, err := synthesizePiper(ctx, text); err == nil && len(wav) > 0 {
		log.Info("tts engine", "engine", "piper", "bytes", len(wav))
		return wav, "audio/wav", nil
	} else if err != nil {
		log.Warn("piper tts failed, trying edge", "err", err)
	}
	if mp3, err := synthesizeEdge(ctx, edgeVoice(voice), text); err == nil && len(mp3) > 0 {
		log.Info("tts engine", "engine", "edge", "bytes", len(mp3))
		return mp3, "audio/mpeg", nil
	} else if err != nil {
		log.Warn("edge tts failed, using system voice", "err", err)
	}
	if runtime.GOOS != "darwin" {
		return nil, "", fmt.Errorf("tts unsupported on %s", runtime.GOOS)
	}
	f, err := os.CreateTemp("", "athena-tts-*.wav")
	if err != nil {
		return nil, "", err
	}
	path := f.Name()
	_ = f.Close()
	defer os.Remove(path)
	v := resolveSayVoice(voice)
	if v == "" {
		return nil, "", fmt.Errorf("no turkish system voice found")
	}
	log.Info("tts voice", "voice", v)
	b, err := sayToFile(ctx, v, path, text)
	if err != nil {
		return nil, "", err
	}
	return b, "audio/wav", nil
}

func sayToFile(ctx context.Context, voice, path, text string) ([]byte, error) {
	args := []string{"-o", path, "--data-format=LEI16@22050"}
	if voice != "" {
		args = append(args, "-v", voice)
	}
	args = append(args, " "+text)
	out, err := exec.CommandContext(ctx, "say", args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("say: %s: %w", string(out), err)
	}
	return os.ReadFile(path)
}

func SendTelegramMessage(ctx context.Context, token, chatID, text string) error {
	body, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if resp.StatusCode == 401 {
		return fmt.Errorf("telegram: token gecersiz — TELEGRAM_BOT_TOKEN degerini kontrol edin")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("telegram %d: %s", resp.StatusCode, truncatedUpstream(b))
	}
	var out struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(b, &out)
	if !out.Ok {
		d := strings.ToLower(out.Description)
		switch {
		case strings.Contains(d, "chat not found"):
			return fmt.Errorf("telegram: chat bulunamadi — once botunuza Telegram'dan bir mesaj atin, sonra TELEGRAM_CHAT_ID degerini kontrol edin")
		case strings.Contains(d, "bot was blocked"):
			return fmt.Errorf("telegram: bot engellenmis — botun engelini kaldirin")
		case strings.Contains(d, "unauthorized"):
			return fmt.Errorf("telegram: token gecersiz — TELEGRAM_BOT_TOKEN degerini kontrol edin")
		}
		return fmt.Errorf("telegram: %s", out.Description)
	}
	return nil
}

func SendSlackMessage(ctx context.Context, token, channel, text string) error {
	body, _ := json.Marshal(map[string]string{"channel": channel, "text": text})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://slack.com/api/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return fmt.Errorf("slack: token gecersiz veya yetkisi yok — SLACK_BOT_TOKEN degerini ve chat:write yetkisini kontrol edin")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("slack %d: %s", resp.StatusCode, truncatedUpstream(b))
	}
	var out struct {
		Ok    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(b, &out)
	if !out.Ok {
		switch out.Error {
		case "not_in_channel":
			return fmt.Errorf("slack: bot kanala davet edilmemis — Slack'te kanala /invite @botadiniz yazin")
		case "invalid_auth", "not_authed":
			return fmt.Errorf("slack: token gecersiz — SLACK_BOT_TOKEN degerini kontrol edin")
		case "channel_not_found":
			return fmt.Errorf("slack: kanal bulunamadi — SLACK_CHANNEL_ID degerini kontrol edin")
		}
		return fmt.Errorf("slack: %s", out.Error)
	}
	return nil
}

type ScheduledTask struct {
	ID      string `json:"id"`
	Cron    string `json:"cron"`
	Prompt  string `json:"prompt"`
	Name    string `json:"name"`
	Channel string `json:"channel,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Once    bool   `json:"once,omitempty"`
	At      int64  `json:"at,omitempty"`
}

type Scheduler struct {
	mu     sync.Mutex
	db     *sql.DB
	tasks  map[string]cron.EntryID
	timers map[string]*time.Timer
	detail map[string]ScheduledTask
	cron   *cron.Cron
	run    func(ctx context.Context, task ScheduledTask) (string, error)
}

func NewScheduler(db *sql.DB, run func(ctx context.Context, task ScheduledTask) (string, error)) *Scheduler {
	s := &Scheduler{
		db:     db,
		cron:   cron.New(),
		tasks:  make(map[string]cron.EntryID),
		timers: make(map[string]*time.Timer),
		detail: make(map[string]ScheduledTask),
		run:    run,
	}
	s.load()
	s.cron.Start()
	return s
}

func (s *Scheduler) Add(t ScheduledTask) (string, error) {
	t.Cron = strings.TrimSpace(truncateRunes(t.Cron, 64))
	t.Prompt = strings.TrimSpace(truncateRunes(t.Prompt, 2000))
	t.Name = truncateRunes(strings.TrimSpace(t.Name), 100)
	t.Kind = strings.TrimSpace(truncateRunes(t.Kind, 24))
	if strings.TrimSpace(t.Channel) != "" {
		t.Channel = normalizeChannel(t.Channel)
	}
	if t.Cron == "" || t.Prompt == "" {
		return "", fmt.Errorf("cron and prompt required")
	}
	if t.Once {
		if t.At <= time.Now().Unix() {
			return "", fmt.Errorf("at must be in the future")
		}
		t.Cron = cronForOnce(t.At)
	}
	s.mu.Lock()
	if len(s.detail) >= 100 {
		s.mu.Unlock()
		return "", fmt.Errorf("task limit reached")
	}
	s.mu.Unlock()
	id := fmt.Sprintf("task_%d", time.Now().UnixNano())
	t.ID = id
	if t.Once {
		s.scheduleOnce(t)
		s.persist()
		return id, nil
	}
	entry, err := s.cron.AddFunc(t.Cron, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			_, _ = s.run(ctx, t)
		}()
	})
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.tasks[id] = entry
	s.detail[id] = t
	s.mu.Unlock()
	s.persist()
	return id, nil
}

func (s *Scheduler) scheduleOnce(t ScheduledTask) {
	delay := time.Until(time.Unix(t.At, 0))
	if delay < 0 {
		delay = 0
	}
	timer := time.AfterFunc(delay, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			_, _ = s.run(ctx, t)
			s.Cancel(t.ID)
		}()
	})
	s.mu.Lock()
	s.timers[t.ID] = timer
	s.detail[t.ID] = t
	s.mu.Unlock()
}

func cronForOnce(at int64) string {
	tm := time.Unix(at, 0)
	return fmt.Sprintf("%d %d %d %d *", tm.Minute(), tm.Hour(), tm.Day(), int(tm.Month()))
}

func (s *Scheduler) List() []ScheduledTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ScheduledTask, 0, len(s.detail))
	for _, t := range s.detail {
		out = append(out, t)
	}
	return out
}

func (s *Scheduler) Cancel(id string) bool {
	s.mu.Lock()
	entry, ok := s.tasks[id]
	if ok {
		s.cron.Remove(entry)
		delete(s.tasks, id)
		delete(s.detail, id)
	}
	timer, tok := s.timers[id]
	if tok {
		timer.Stop()
		delete(s.timers, id)
		delete(s.detail, id)
	}
	s.mu.Unlock()
	if ok || tok {
		s.persist()
	}
	return ok || tok
}

func (s *Scheduler) persist() {
	s.mu.Lock()
	tasks := make([]ScheduledTask, 0, len(s.detail))
	for _, t := range s.detail {
		tasks = append(tasks, t)
	}
	s.mu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM tasks`); err != nil {
		return
	}
	for _, t := range tasks {
		once := 0
		if t.Once {
			once = 1
		}
		_, _ = s.db.Exec(`INSERT INTO tasks (id, cron, prompt, name, channel, kind, once, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, t.ID, t.Cron, t.Prompt, t.Name, t.Channel, t.Kind, once, t.At)
	}
}

func (s *Scheduler) load() {
	rows, err := s.db.Query(`SELECT id, cron, prompt, name, channel, kind, once, at FROM tasks`)
	if err != nil {
		return
	}
	defer rows.Close()
	var list []ScheduledTask
	for rows.Next() {
		var t ScheduledTask
		var once int
		if err := rows.Scan(&t.ID, &t.Cron, &t.Prompt, &t.Name, &t.Channel, &t.Kind, &once, &t.At); err != nil {
			continue
		}
		t.Once = once != 0
		list = append(list, t)
	}
	if len(list) == 0 {
		list = s.importLegacy()
	}
	for _, t := range list {
		t := t
		if t.ID == "" || t.Cron == "" || t.Prompt == "" {
			continue
		}
		if !validID(t.ID) || len(s.detail) >= 100 {
			continue
		}
		if t.Once {
			if t.At <= 0 || t.At+120 < time.Now().Unix() {
				continue
			}
			s.scheduleOnce(t)
			continue
		}
		entry, err := s.cron.AddFunc(t.Cron, func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				_, _ = s.run(ctx, t)
			}()
		})
		if err != nil {
			continue
		}
		s.tasks[t.ID] = entry
		s.detail[t.ID] = t
	}
}

func (s *Scheduler) importLegacy() []ScheduledTask {
	var list []ScheduledTask
	names := []string{"data/cron.json", "cron.json"}
	if exe, err := os.Executable(); err == nil {
		names = append(names, filepath.Join(filepath.Dir(exe), "data", "cron.json"))
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		if err := json.Unmarshal(b, &list); err != nil {
			list = nil
			continue
		}
		break
	}
	s.mu.Lock()
	for _, t := range list {
		if t.ID != "" {
			s.detail[t.ID] = t
		}
	}
	s.mu.Unlock()
	s.persist()
	out := make([]ScheduledTask, 0, len(list))
	s.mu.Lock()
	for _, t := range s.detail {
		out = append(out, t)
	}
	s.mu.Unlock()
	return out
}

type Approval struct {
	ID        string            `json:"id"`
	Session   string            `json:"session"`
	Tool      string            `json:"tool"`
	Summary   string            `json:"summary"`
	CreatedAt int64             `json:"created_at"`
	ExpiresAt int64             `json:"expires_at"`
	Args      map[string]string `json:"-"`
}

type ApprovalManager struct {
	mu    sync.Mutex
	items map[string]*Approval
	done  []DoneApproval
}

type DoneApproval struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Summary string `json:"summary"`
	Result  string `json:"result"`
	Denied  bool   `json:"denied"`
	At      int64  `json:"at"`
}

func NewApprovalManager() *ApprovalManager {
	return &ApprovalManager{items: make(map[string]*Approval)}
}

var sherpaSetupMu sync.Mutex
var sherpaSetupBusy bool

func (m *ApprovalManager) pruneLocked() {
	now := time.Now().Unix()
	for id, ap := range m.items {
		if ap.ExpiresAt <= now {
			delete(m.items, id)
		}
	}
}

func (m *ApprovalManager) Create(session, tool string, args map[string]string, summary string) string {
	now := time.Now().Unix()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	if len(m.items) >= 50 {
		oldest := ""
		var oldestTs int64
		first := true
		for id, ap := range m.items {
			if first || ap.CreatedAt < oldestTs {
				oldest = id
				oldestTs = ap.CreatedAt
				first = false
			}
		}
		if oldest != "" {
			delete(m.items, oldest)
		}
	}
	id := ""
	for i := 0; i < 10; i++ {
		cand := fmt.Sprintf("%06d", time.Now().UnixNano()%900000+100000)
		if _, exists := m.items[cand]; !exists {
			id = cand
			break
		}
	}
	if id == "" {
		id = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	cp := make(map[string]string, len(args))
	for k, v := range args {
		cp[k] = v
	}
	m.items[id] = &Approval{
		ID:        id,
		Session:   cleanSession(session),
		Tool:      tool,
		Args:      cp,
		Summary:   truncateRunes(summary, 500),
		CreatedAt: now,
		ExpiresAt: now + 300,
	}
	return id
}

func (m *ApprovalManager) List() []Approval {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	out := make([]Approval, 0, len(m.items))
	for _, ap := range m.items {
		out = append(out, *ap)
	}
	return out
}

func (m *ApprovalManager) Take(id string) (*Approval, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ap, ok := m.items[id]
	if !ok {
		return nil, false
	}
	delete(m.items, id)
	if ap.ExpiresAt <= time.Now().Unix() {
		return nil, false
	}
	return ap, true
}

func (m *ApprovalManager) Remove(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.items[id]; !ok {
		return false
	}
	delete(m.items, id)
	return true
}

func (m *ApprovalManager) Complete(ap *Approval, result string, denied bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.done = append([]DoneApproval{{
		ID:      ap.ID,
		Tool:    ap.Tool,
		Summary: ap.Summary,
		Result:  truncateRunes(result, 500),
		Denied:  denied,
		At:      time.Now().Unix(),
	}}, m.done...)
	if len(m.done) > 20 {
		m.done = m.done[:20]
	}
}

func (m *ApprovalManager) Recent(since int64) []DoneApproval {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []DoneApproval{}
	for _, d := range m.done {
		if d.At > since {
			out = append(out, d)
		}
	}
	return out
}

func SendDiscordMessage(ctx context.Context, webhookURL, text string) error {
	text = strings.TrimSpace(truncateRunes(text, 2000))
	if text == "" {
		return fmt.Errorf("text required")
	}
	webhookURL = strings.TrimSpace(webhookURL)
	u, err := url.Parse(webhookURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("discord not configured: DISCORD_WEBHOOK_URL .env dosyasinda tanimli degil")
	}
	host := strings.ToLower(u.Hostname())
	if !(host == "discord.com" || strings.HasSuffix(host, ".discord.com") || host == "discordapp.com" || strings.HasSuffix(host, ".discordapp.com")) {
		return fmt.Errorf("invalid discord webhook")
	}
	if !strings.HasPrefix(u.Path, "/api/webhooks/") {
		return fmt.Errorf("invalid discord webhook")
	}
	body, _ := json.Marshal(map[string]string{"content": text})
	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != 200 && resp.StatusCode != 204 {
		return fmt.Errorf("discord %d", resp.StatusCode)
	}
	return nil
}

var appAliases = map[string]string{
	"safari":      "Safari",
	"chrome":      "Google Chrome",
	"firefox":     "Firefox",
	"terminal":    "Terminal",
	"iterm":       "iTerm",
	"finder":      "Finder",
	"mail":        "Mail",
	"takvim":      "Calendar",
	"calendar":    "Calendar",
	"notlar":      "Notes",
	"notes":       "Notes",
	"hesap":       "Calculator",
	"calculator":  "Calculator",
	"vscode":      "Visual Studio Code",
	"code":        "Visual Studio Code",
	"spotifyapp":  "Spotify",
	"slackapp":    "Slack",
	"discordapp":  "Discord",
	"telegramapp": "Telegram",
	"whatsappapp": "WhatsApp",
	"zoom":        "zoom.us",
	"teams":       "Microsoft Teams",
	"word":        "Microsoft Word",
	"excel":       "Microsoft Excel",
	"tuta":        "Tuta Mail",
	"tutamail":    "Tuta Mail",
	"tutanota":    "Tutanota",
	"mailapp":     "Mail",
	"posta":       "Mail",
	"muzik":       "Music",
	"music":       "Music",
	"fotograflar": "Photos",
	"photos":      "Photos",
	"mesajlar":    "Messages",
	"messages":    "Messages",
	"facetime":    "FaceTime",
	"haritalar":   "Maps",
	"maps":        "Maps",
	"appstore":    "App Store",
	"sistem":      "System Settings",
	"ayarlar":     "System Settings",
}

var appAliasesWindows = map[string]string{
	"terminal": "Windows Terminal", "cmd": "Command Prompt", "komut": "Command Prompt",
	"powershell": "Windows PowerShell", "notepad": "Notepad", "notdefteri": "Notepad",
	"hesap": "Calculator", "calculator": "Calculator", "hesapmakinesi": "Calculator",
	"takvim": "Calendar", "calendar": "Calendar", "mail": "Mail", "posta": "Mail",
	"notlar": "Notepad", "ayarlar": "Settings", "sistem": "Settings", "settings": "Settings",
	"fotograflar": "Photos", "photos": "Photos", "muzik": "Media Player", "music": "Media Player",
	"magaza": "Microsoft Store", "store": "Microsoft Store",
	"edge": "Microsoft Edge", "chrome": "Google Chrome", "firefox": "Firefox",
	"vscode": "Visual Studio Code", "code": "Visual Studio Code",
	"word": "Word", "excel": "Excel",
}

var appAliasesLinux = map[string]string{
	"terminal": "Terminal", "ucbirim": "Terminal", "firefox": "Firefox", "chrome": "Chrome",
	"hesap": "Calculator", "calculator": "Calculator", "hesapmakinesi": "Calculator",
	"takvim": "Calendar", "calendar": "Calendar", "mail": "Thunderbird", "posta": "Thunderbird",
	"notlar": "Text Editor", "ayarlar": "Settings", "sistem": "Settings",
	"dosyalar": "Files", "dosya": "Files", "fotograflar": "Photos",
	"vscode": "Visual Studio Code", "code": "Visual Studio Code",
}

func normApp(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func macAppDirs() []string {
	dirs := []string{"/Applications", "/System/Applications", "/System/Applications/Utilities"}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		dirs = append(dirs, filepath.Join(h, "Applications"))
	}
	return dirs
}

func macAppInstalled(name string) bool {
	want := strings.ToLower(strings.TrimSpace(name)) + ".app"
	for _, dir := range macAppDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.EqualFold(e.Name(), want) {
				return true
			}
		}
	}
	return false
}

func resolveAppName(input string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(input))
	if v, ok := appAliases[key]; ok {
		if runtime.GOOS == "darwin" && macAppInstalled(v) {
			return v, true
		}
	}
	switch runtime.GOOS {
	case "windows":
		if v, ok := appAliasesWindows[key]; ok {
			if resolved, found := wincompat.FindApp(v); found {
				return resolved, true
			}
			return v, true
		}
		return wincompat.FindApp(input)
	case "linux":
		if v, ok := appAliasesLinux[key]; ok {
			if app, found := linuxcompat.FindAppExec(v); found {
				return app.Name, true
			}
			return v, true
		}
		if app, ok := linuxcompat.FindAppExec(input); ok {
			return app.Name, true
		}
		return "", false
	}
	want := normApp(input)
	if want == "" {
		return "", false
	}
	dirs := macAppDirs()
	best := ""
	bestScore := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".app") {
				continue
			}
			plain := strings.TrimSuffix(name, ".app")
			norm := normApp(plain)
			score := 0
			switch {
			case norm == want:
				score = 4
			case strings.HasPrefix(norm, want):
				score = 3
			case strings.Contains(norm, want):
				score = 2
			case strings.Contains(want, norm) && len(norm) >= 4:
				score = 1
			}
			if score > bestScore {
				bestScore = score
				best = plain
			}
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

func OpenApp(ctx context.Context, name string) (string, error) {
	input := strings.TrimSpace(name)
	if input == "" || len(input) > 64 {
		return "", fmt.Errorf("invalid app name")
	}
	for _, c := range input {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != ' ' && c != '_' && c != '-' && c != '.' {
			return "", fmt.Errorf("invalid app name")
		}
	}
	switch runtime.GOOS {
	case "windows":
		return openAppWindows(ctx, input)
	case "linux":
		return openAppLinux(ctx, input)
	}
	resolved, ok := resolveAppName(input)
	if !ok {
		return "", fmt.Errorf("application not found: %s", truncateRunes(input, 40))
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "open", "-a", resolved).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("%s uygulaması açılamadı: %s", resolved, truncateRunes(detail, 200))
	}
	return resolved, nil
}

func openAppWindows(ctx context.Context, input string) (string, error) {
	if resolved, ok := wincompat.FindApp(input); ok {
		out, err := wincompat.StartCmd(resolved).CombinedOutput()
		if err != nil {
			detail := strings.TrimSpace(string(out))
			if detail == "" {
				detail = err.Error()
			}
			return "", fmt.Errorf("%s uygulaması açılamadı: %s", resolved, truncateRunes(detail, 200))
		}
		return resolved, nil
	}
	return "", fmt.Errorf("application not found: %s", truncateRunes(input, 40))
}

func openAppLinux(ctx context.Context, input string) (string, error) {
	if app, ok := linuxcompat.FindAppExec(input); ok {
		prog := linuxcompat.CleanExec(app.Exec)
		if prog == "" {
			return "", fmt.Errorf("application not runnable: %s", truncateRunes(input, 40))
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := exec.CommandContext(cctx, "sh", "-c", prog+" >/dev/null 2>&1 &").Run(); err != nil {
			return "", fmt.Errorf("%s uygulaması açılamadı: %s", app.Name, truncateRunes(err.Error(), 200))
		}
		return app.Name, nil
	}
	if _, err := exec.LookPath(strings.ToLower(input)); err == nil {
		cmd := exec.Command(strings.ToLower(input))
		if err := cmd.Start(); err != nil {
			return "", err
		}
		if err := cmd.Process.Release(); err != nil {
			return "", err
		}
		return input, nil
	}
	return "", fmt.Errorf("application not found: %s", truncateRunes(input, 40))
}

func RunCommand(ctx context.Context, cmdStr string) (string, error) {
	cmdStr = strings.TrimSpace(cmdStr)
	if cmdStr == "" {
		return "", fmt.Errorf("command required")
	}
	if len(cmdStr) > 2000 {
		return "", fmt.Errorf("command too long")
	}
	for _, f := range strings.Fields(cmdStr) {
		if f == "sudo" {
			return "", fmt.Errorf("sudo not allowed")
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := ShellExec(cctx, cmdStr)
	var env []string
	for _, kv := range os.Environ() {
		k := kv
		if i := strings.Index(kv, "="); i > 0 {
			k = kv[:i]
		}
		up := strings.ToUpper(k)
		if strings.Contains(up, "TOKEN") || strings.Contains(up, "SECRET") || strings.Contains(up, "PASS") || strings.Contains(up, "AUTH") || strings.HasSuffix(up, "_KEY") || strings.HasPrefix(up, "KEY_") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if len(out) > 8000 {
		out = out[:8000]
	}
	outStr := strings.TrimSpace(string(out))
	if err != nil {
		if outStr == "" {
			return "", err
		}
		return "", fmt.Errorf("%v: %s", err, truncateRunes(outStr, 500))
	}
	if outStr == "" {
		return "ok", nil
	}
	return outStr, nil
}

func TurkishTimeNow() string {
	t := time.Now()
	days := []string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
	months := []string{"", "Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
	return fmt.Sprintf("%d %s %d %s %02d:%02d", t.Day(), months[int(t.Month())], t.Year(), days[int(t.Weekday())], t.Hour(), t.Minute())
}

func ListApps() ([]string, error) {
	switch runtime.GOOS {
	case "windows":
		return wincompat.ListApps(), nil
	case "linux":
		apps := linuxcompat.ListApps()
		out := make([]string, 0, len(apps))
		for _, a := range apps {
			out = append(out, a.Name)
			if len(out) >= 200 {
				break
			}
		}
		return out, nil
	}
	dirs := []string{"/Applications", "/System/Applications", "/System/Applications/Utilities"}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		dirs = append(dirs, filepath.Join(h, "Applications"))
	}
	seen := make(map[string]bool)
	var out []string
	var lastErr error
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			lastErr = err
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".app") {
				continue
			}
			plain := strings.TrimSuffix(name, ".app")
			if seen[plain] {
				continue
			}
			seen[plain] = true
			out = append(out, plain)
		}
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	sort.Strings(out)
	if len(out) > 300 {
		out = out[:300]
	}
	return out, nil
}

func sandboxRoot() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return "/tmp"
}

func insideRoot(real, root string) bool {
	if real == root {
		return true
	}
	return strings.HasPrefix(real, root+string(os.PathSeparator))
}

func resolveSandbox(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return sandboxRoot(), nil
	}
	if len(p) > 1024 || strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("invalid path")
	}
	var abs string
	if filepath.IsAbs(p) {
		abs = filepath.Clean(p)
	} else {
		abs = filepath.Join(sandboxRoot(), p)
	}
	root := sandboxRoot()
	rroot, err := filepath.EvalSymlinks(root)
	if err != nil || rroot == "" {
		rroot = root
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(abs)
		rparent, perr := filepath.EvalSymlinks(parent)
		if perr != nil {
			return "", perr
		}
		if !insideRoot(rparent, rroot) {
			return "", fmt.Errorf("path outside allowed area")
		}
		if !insideRoot(abs, root) {
			return "", fmt.Errorf("path outside allowed area")
		}
		if controlPathBlocked(abs) {
			return "", fmt.Errorf("path is protected")
		}
		return abs, nil
	}
	if !insideRoot(real, rroot) {
		return "", fmt.Errorf("path outside allowed area")
	}
	if controlPathBlocked(real) {
		return "", fmt.Errorf("path is protected")
	}
	return real, nil
}

func ListDir(path string) (string, error) {
	dir, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(dir + "\n")
	n := 0
	for _, e := range entries {
		if n >= 200 {
			break
		}
		name := e.Name()
		if e.IsDir() {
			b.WriteString("D " + name + "/\n")
		} else {
			size := int64(-1)
			if fi, ferr := e.Info(); ferr == nil {
				size = fi.Size()
			}
			b.WriteString(fmt.Sprintf("F %s (%d bytes)\n", name, size))
		}
		n++
	}
	out := b.String()
	if len(out) > 8000 {
		out = out[:8000]
	}
	return out, nil
}

func ReadFileContent(path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", fmt.Errorf("not a file")
	}
	if st.Size() > 65536 {
		return "", fmt.Errorf("file too large")
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("binary file not supported")
	}
	return truncateRunes(string(b), 16000), nil
}

func WriteFileContent(path, content string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(full, string(os.PathSeparator)) {
		return "", fmt.Errorf("not a file")
	}
	base := filepath.Base(full)
	if base == "" || base == "." || base == "/" || strings.HasPrefix(base, "-") {
		return "", fmt.Errorf("invalid file name")
	}
	content = truncateRunes(content, 100000)
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		return "", err
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), full), nil
}

func AppendFileContent(path, content string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(full, string(os.PathSeparator)) {
		return "", fmt.Errorf("not a file")
	}
	content = truncateRunes(content, 100000)
	f, err := os.OpenFile(full, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	n, err := f.WriteString(content)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("appended %d bytes to %s", n, full), nil
}

func CopyFileContent(src, dst string) (string, error) {
	fullSrc, err := resolveSandbox(src)
	if err != nil {
		return "", err
	}
	fullDst, err := resolveSandbox(dst)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(fullSrc)
	if err != nil || st.IsDir() {
		return "", fmt.Errorf("source not a file")
	}
	if st.Size() > 10<<20 {
		return "", fmt.Errorf("file too large")
	}
	b, err := os.ReadFile(fullSrc)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(fullDst, b, 0644); err != nil {
		return "", err
	}
	return fmt.Sprintf("copied %d bytes to %s", len(b), fullDst), nil
}

func MoveFileContent(src, dst string) (string, error) {
	fullSrc, err := resolveSandbox(src)
	if err != nil {
		return "", err
	}
	fullDst, err := resolveSandbox(dst)
	if err != nil {
		return "", err
	}
	if fullSrc == fullDst {
		return "", fmt.Errorf("same path")
	}
	if err := os.Rename(fullSrc, fullDst); err != nil {
		return "", err
	}
	return fmt.Sprintf("moved to %s", fullDst), nil
}

func DeleteFileContent(path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", fmt.Errorf("not a file, use run_command for directories")
	}
	if err := os.Remove(full); err != nil {
		return "", err
	}
	return fmt.Sprintf("deleted %s", full), nil
}

func FileInfoOf(path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	kind := "file"
	if st.IsDir() {
		kind = "dir"
	}
	return fmt.Sprintf("%s (%s, %d bytes, modified %s)", full, kind, st.Size(), st.ModTime().Format("2006-01-02 15:04")), nil
}

func DNSLookup(hostname string) (string, error) {
	hostname = strings.TrimSpace(hostname)
	if hostname == "" || len(hostname) > 253 {
		return "", fmt.Errorf("invalid host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, hostname)
	if err != nil {
		return "", err
	}
	if len(addrs) == 0 {
		return "no records", nil
	}
	if len(addrs) > 10 {
		addrs = addrs[:10]
	}
	return strings.Join(addrs, "\n"), nil
}

func CheckWebsite(rawURL string) (string, error) {
	target, ok := validateURL(canonicalURL(rawURL))
	if !ok {
		return "", fmt.Errorf("invalid url")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	start := time.Now()
	resp, err := client.Get(target)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return fmt.Sprintf("status %d in %dms (%d bytes)", resp.StatusCode, time.Since(start).Milliseconds(), n), nil
}

func SystemUptime() (string, error) {
	secs, err := host.Uptime()
	if err != nil {
		return "", err
	}
	d := secs / 86400
	h := (secs % 86400) / 3600
	m := (secs % 3600) / 60
	if d > 0 {
		return fmt.Sprintf("%d gün %d saat %d dakika", d, h, m), nil
	}
	if h > 0 {
		return fmt.Sprintf("%d saat %d dakika", h, m), nil
	}
	return fmt.Sprintf("%d dakika", m), nil
}

func TakeScreenshot(ctx context.Context) (string, error) {
	path := filepath.Join(os.TempDir(), fmt.Sprintf("athena-shot-%d.png", time.Now().Unix()))
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "screencapture", "-x", path)
	} else if runtime.GOOS == "linux" {
		c := linuxcompat.ScreenshotCmd(path)
		cmd = exec.CommandContext(ctx, c.Path, c.Args[1:]...)
	} else if runtime.GOOS == "windows" {
		frame, err := wincompat.CaptureScreen(0, 0, "png")
		if err != nil {
			return "", fmt.Errorf("screenshot: %w", err)
		}
		if err := os.WriteFile(path, frame.Data, 0o600); err != nil {
			return "", fmt.Errorf("screenshot: %w", err)
		}
		return path, nil
	} else {
		return "", fmt.Errorf("screenshot unsupported on %s", runtime.GOOS)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("screenshot: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return path, nil
}

func SetDarkMode(ctx context.Context, mode string) (string, error) {
	which := ""
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dark", "koyu":
		which = "dark"
	case "light", "açık", "acik":
		which = "light"
	default:
		return "", fmt.Errorf("mode must be dark or light")
	}
	switch runtime.GOOS {
	case "windows":
		if err := wincompat.DarkModeCmd(which).Run(); err != nil {
			return "", err
		}
		return "appearance set to " + mode, nil
	case "linux":
		if err := linuxcompat.DarkModeCmd(which).Run(); err != nil {
			return "", err
		}
		return "appearance set to " + mode, nil
	}
	val := "true"
	if which == "light" {
		val = "false"
	}
	out, err := exec.CommandContext(ctx, "osascript", "-e", `tell application "System Events" to tell appearance preferences to set dark mode to `+val).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("dark mode: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return "appearance set to " + mode, nil
}

func KillProcess(ctx context.Context, pid int) (string, error) {
	if pid <= 1 {
		return "", fmt.Errorf("invalid pid")
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/F")
		wincompat.HideWindow(cmd)
	} else {
		cmd = exec.CommandContext(ctx, "kill", "-9", strconv.Itoa(pid))
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("kill: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return fmt.Sprintf("killed %d", pid), nil
}

func FrontmostApp(ctx context.Context) (string, error) {
	var out []byte
	var err error
	switch runtime.GOOS {
	case "windows":
		cmd := exec.CommandContext(ctx, wincompat.PowerShell(), "-NoProfile", "-Command", wincompat.FrontmostScript())
		wincompat.HideWindow(cmd)
		out, err = cmd.CombinedOutput()
	case "linux":
		c := linuxcompat.FrontmostCmd()
		out, err = exec.CommandContext(ctx, c.Path, c.Args[1:]...).CombinedOutput()
	default:
		out, err = exec.CommandContext(ctx, "osascript", "-e", `tell application "System Events" to get name of first application process whose frontmost is true`).CombinedOutput()
	}
	if err != nil {
		return "", fmt.Errorf("frontmost: %s: %w", strings.TrimSpace(string(out)), err)
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		return "", fmt.Errorf("unknown app")
	}
	return name, nil
}

func SearchFiles(dir, pattern string) (string, error) {
	root, err := resolveSandbox(dir)
	if err != nil {
		return "", err
	}
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" || len(pattern) > 100 || strings.ContainsAny(pattern, `/\`) || pattern == "." || pattern == ".." {
		return "", fmt.Errorf("invalid pattern")
	}
	var out []string
	visited := 0
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		visited++
		if visited > 20000 || len(out) >= 50 {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.Contains(strings.ToLower(d.Name()), pattern) {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(out) == 0 {
		return "no matches", nil
	}
	return strings.Join(out, "\n"), nil
}

func OpenFilePath(ctx context.Context, path string) (string, error) {
	full, err := resolveSandbox(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return "", fmt.Errorf("not a file")
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(cctx, "open", full)
	case "linux":
		cmd = linuxcompat.OpenCmd(full)
	case "windows":
		cmd = wincompat.StartCmd(full)
	default:
		return "", fmt.Errorf("unsupported os %s", runtime.GOOS)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("dosya açılamadı: %s", truncateRunes(detail, 200))
	}
	return "opened " + full, nil
}

func GetClipboard() (string, error) {
	var b []byte
	var err error
	switch runtime.GOOS {
	case "windows":
		b, err = wincompat.ClipboardReadCmd().Output()
	case "linux":
		b, err = linuxcompat.ClipboardReadCmd().Output()
	default:
		b, err = exec.Command("pbpaste").Output()
	}
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(truncateRunes(string(b), 4000))
	if s == "" {
		return "clipboard empty", nil
	}
	return s, nil
}

func SetClipboard(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(truncateRunes(text, 10000))
	if text == "" {
		return "", fmt.Errorf("text required")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.CommandContext(ctx, wincompat.PowerShell(), "-NoProfile", "-Command", wincompat.ClipboardWriteScript())
		wincompat.HideWindow(cmd)
	case "linux":
		c := linuxcompat.ClipboardWriteCmd()
		cmd = exec.CommandContext(ctx, c.Path, c.Args[1:]...)
	default:
		cmd = exec.CommandContext(ctx, "pbcopy")
	}
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return "copied", nil
}

func appleScriptEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

func SendNotification(ctx context.Context, title, body string) (string, error) {
	title = strings.TrimSpace(truncateRunes(title, 100))
	body = strings.TrimSpace(truncateRunes(body, 500))
	if title == "" || body == "" {
		return "", fmt.Errorf("title and body required")
	}
	if runtime.GOOS == "darwin" {
		script := `display notification "` + appleScriptEscape(body) + `" with title "` + appleScriptEscape(title) + `"`
		if err := exec.CommandContext(ctx, "osascript", "-e", script).Run(); err != nil {
			return "", err
		}
		return "notified", nil
	}
	if runtime.GOOS == "linux" {
		if err := linuxcompat.NotifyCmd(title, body).Run(); err != nil {
			return "", err
		}
		return "notified", nil
	}
	if runtime.GOOS == "windows" {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cctx, wincompat.PowerShell(), "-NoProfile", "-Command", wincompat.NotifyScript(title, body))
		wincompat.HideWindow(cmd)
		if err := cmd.Run(); err != nil {
			return "", err
		}
		return "notified", nil
	}
	return "", fmt.Errorf("notifications unsupported on %s", runtime.GOOS)
}

func GetVolume() (string, error) {
	switch runtime.GOOS {
	case "windows":
		level, _, err := wincompat.VolumeState()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("volume %d", level), nil
	case "linux":
		b, err := linuxcompat.VolumeGetCmd().Output()
		if err != nil {
			return "", err
		}
		return "volume " + strings.TrimSpace(string(b)), nil
	}
	b, err := exec.Command("osascript", "-e", "output volume of (get volume settings)").Output()
	if err != nil {
		return "", err
	}
	return "volume " + strings.TrimSpace(string(b)), nil
}

func SetVolume(ctx context.Context, level int) (string, error) {
	if level < 0 || level > 100 {
		return "", fmt.Errorf("level must be 0-100")
	}
	switch runtime.GOOS {
	case "windows":
		if err := wincompat.SetVolumeState(level, nil); err != nil {
			return "", err
		}
		return fmt.Sprintf("volume %d", level), nil
	case "linux":
		c := linuxcompat.VolumeSetCmd(level)
		if err := exec.CommandContext(ctx, c.Path, c.Args[1:]...).Run(); err != nil {
			return "", err
		}
		return fmt.Sprintf("volume %d", level), nil
	}
	script := fmt.Sprintf("set volume output volume %d", level)
	if err := exec.CommandContext(ctx, "osascript", "-e", script).Run(); err != nil {
		return "", err
	}
	return fmt.Sprintf("volume %d", level), nil
}

func LockScreen(ctx context.Context) (string, error) {
	switch runtime.GOOS {
	case "windows":
		if err := wincompat.LockCmd().Run(); err != nil {
			return "", err
		}
		return "locked", nil
	case "linux":
		if err := exec.CommandContext(ctx, "sh", "-c", "loginctl lock-session 2>/dev/null || gnome-screensaver-command -l 2>/dev/null || dm-tool lock 2>/dev/null || xdg-screensaver lock 2>/dev/null || true").Run(); err != nil {
			return "", err
		}
		return "locked", nil
	}
	if err := exec.CommandContext(ctx, "pmset", "displaysleepnow").Run(); err != nil {
		return "", err
	}
	return "locked", nil
}

func TopProcesses() (string, error) {
	if runtime.GOOS == "windows" {
		return topProcessesWindows()
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		cmd = exec.Command("ps", "-ax", "-o", "pid=,pcpu=,comm=")
	} else {
		return "", fmt.Errorf("processes unsupported on %s", runtime.GOOS)
	}
	b, err := cmd.Output()
	if err != nil {
		return "", err
	}
	type proc struct {
		pid  string
		cpu  float64
		name string
	}
	var list []proc
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		cpu, cerr := strconv.ParseFloat(f[1], 64)
		if cerr != nil {
			continue
		}
		list = append(list, proc{pid: f[0], cpu: cpu, name: strings.Join(f[2:], " ")})
		if len(list) > 500 {
			break
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].cpu > list[j].cpu })
	var sb strings.Builder
	for i := 0; i < len(list) && i < 10; i++ {
		sb.WriteString(fmt.Sprintf("%s %.1f%% %s\n", list[i].pid, list[i].cpu, truncateRunes(list[i].name, 60)))
	}
	out := strings.TrimSpace(sb.String())
	if out == "" {
		return "no processes", nil
	}
	return out, nil
}

func topProcessesWindows() (string, error) {
	b, err := wincompat.ProcessesCmd().Output()
	if err != nil {
		return "", err
	}
	type proc struct {
		pid  string
		cpu  float64
		name string
	}
	var list []proc
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pid, cpuStr, name := "", "", ""
		for _, f := range strings.Fields(line) {
			if strings.HasPrefix(f, "pid=") {
				pid = strings.TrimPrefix(f, "pid=")
			} else if strings.HasPrefix(f, "cpu=") {
				cpuStr = strings.TrimPrefix(f, "cpu=")
			} else if strings.HasPrefix(f, "name=") {
				name = strings.TrimPrefix(f, "name=")
			} else if name != "" {
				name += " " + f
			}
		}
		if pid == "" || name == "" {
			continue
		}
		cpu, cerr := strconv.ParseFloat(cpuStr, 64)
		if cerr != nil {
			continue
		}
		list = append(list, proc{pid: pid, cpu: cpu, name: name})
		if len(list) > 500 {
			break
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].cpu > list[j].cpu })
	var sb strings.Builder
	for i := 0; i < len(list) && i < 10; i++ {
		sb.WriteString(fmt.Sprintf("%s %.0fs %s\n", list[i].pid, list[i].cpu, truncateRunes(list[i].name, 60)))
	}
	trimmed := strings.TrimSpace(sb.String())
	if trimmed == "" {
		return "no processes", nil
	}
	return trimmed, nil
}

func GetWeather(ctx context.Context, city string) (string, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		city = "Istanbul"
	}
	if len(city) > 64 {
		return "", fmt.Errorf("invalid city")
	}
	for _, c := range city {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == ' ' || c == '-' || c >= 0x80) {
			return "", fmt.Errorf("invalid city")
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://wttr.in/"+url.PathEscape(city)+"?format=j1", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "athena")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("weather %d", resp.StatusCode)
	}
	var out struct {
		Current []struct {
			TempC       string `json:"temp_C"`
			FeelsLikeC  string `json:"FeelsLikeC"`
			Humidity    string `json:"humidity"`
			WeatherDesc []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
		} `json:"current_condition"`
		Area []struct {
			AreaName []struct {
				Value string `json:"value"`
			} `json:"areaName"`
		} `json:"nearest_area"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Current) == 0 {
		return "", fmt.Errorf("no weather data")
	}
	c := out.Current[0]
	desc := ""
	if len(c.WeatherDesc) > 0 {
		desc = c.WeatherDesc[0].Value
	}
	area := city
	if len(out.Area) > 0 && len(out.Area[0].AreaName) > 0 {
		area = out.Area[0].AreaName[0].Value
	}
	return fmt.Sprintf("%s: %s, %sC (hissedilen %sC), nem %s%%", area, desc, c.TempC, c.FeelsLikeC, c.Humidity), nil
}

func GetWeatherCoords(ctx context.Context, lat, lon float64) (string, error) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return "", fmt.Errorf("invalid coordinates")
	}
	loc := strconv.FormatFloat(lat, 'f', 4, 64) + "," + strconv.FormatFloat(lon, 'f', 4, 64)
	req, err := http.NewRequestWithContext(ctx, "GET", "https://wttr.in/"+loc+"?format=j1", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "athena")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("weather %d", resp.StatusCode)
	}
	var out struct {
		Current []struct {
			TempC       string `json:"temp_C"`
			FeelsLikeC  string `json:"FeelsLikeC"`
			Humidity    string `json:"humidity"`
			WeatherDesc []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
		} `json:"current_condition"`
		Area []struct {
			AreaName []struct {
				Value string `json:"value"`
			} `json:"areaName"`
		} `json:"nearest_area"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Current) == 0 {
		return "", fmt.Errorf("no weather data")
	}
	c := out.Current[0]
	desc := ""
	if len(c.WeatherDesc) > 0 {
		desc = c.WeatherDesc[0].Value
	}
	area := loc
	if len(out.Area) > 0 && len(out.Area[0].AreaName) > 0 {
		area = out.Area[0].AreaName[0].Value
	}
	return fmt.Sprintf("%s: %s, %sC (hissedilen %sC), nem %s%%", area, desc, c.TempC, c.FeelsLikeC, c.Humidity), nil
}

func GetPublicIP(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.ipify.org?format=json", nil)
	if err != nil {
		return "", err
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("ipify %d", resp.StatusCode)
	}
	var out struct {
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return "", err
	}
	if net.ParseIP(strings.TrimSpace(out.IP)) == nil {
		return "", fmt.Errorf("invalid response")
	}
	return out.IP, nil
}

type calcParser struct {
	s string
	i int
}

func (p *calcParser) skip() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *calcParser) number() (float64, error) {
	p.skip()
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i] == '.') {
		p.i++
	}
	if start == p.i {
		return 0, fmt.Errorf("expected number")
	}
	return strconv.ParseFloat(p.s[start:p.i], 64)
}

func (p *calcParser) primary() (float64, error) {
	p.skip()
	if p.i < len(p.s) && p.s[p.i] == '(' {
		p.i++
		v, err := p.add()
		if err != nil {
			return 0, err
		}
		p.skip()
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			return 0, fmt.Errorf("missing )")
		}
		p.i++
		return v, nil
	}
	if p.i < len(p.s) && p.s[p.i] == '-' {
		p.i++
		v, err := p.primary()
		if err != nil {
			return 0, err
		}
		return -v, nil
	}
	return p.number()
}

func (p *calcParser) power() (float64, error) {
	base, err := p.primary()
	if err != nil {
		return 0, err
	}
	p.skip()
	if p.i < len(p.s) && p.s[p.i] == '^' {
		p.i++
		exp, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

func (p *calcParser) mul() (float64, error) {
	v, err := p.power()
	if err != nil {
		return 0, err
	}
	for {
		p.skip()
		if p.i >= len(p.s) {
			return v, nil
		}
		op := p.s[p.i]
		if op != '*' && op != '/' && op != '%' {
			return v, nil
		}
		p.i++
		r, err := p.power()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			v *= r
		case '/':
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= r
		case '%':
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v = math.Mod(v, r)
		}
	}
}

func (p *calcParser) add() (float64, error) {
	v, err := p.mul()
	if err != nil {
		return 0, err
	}
	for {
		p.skip()
		if p.i >= len(p.s) {
			return v, nil
		}
		op := p.s[p.i]
		if op != '+' && op != '-' {
			return v, nil
		}
		p.i++
		r, err := p.mul()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			v += r
		} else {
			v -= r
		}
	}
}

func Calculate(expr string) (string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" || len(expr) > 200 {
		return "", fmt.Errorf("invalid expression")
	}
	for _, c := range expr {
		if !(c >= '0' && c <= '9' || c == '+' || c == '-' || c == '*' || c == '/' || c == '%' || c == '^' || c == '(' || c == ')' || c == '.' || c == ' ' || c == '\t') {
			return "", fmt.Errorf("invalid character")
		}
	}
	p := &calcParser{s: expr}
	v, err := p.add()
	if err != nil {
		return "", err
	}
	p.skip()
	if p.i != len(p.s) {
		return "", fmt.Errorf("invalid expression")
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "", fmt.Errorf("invalid result")
	}
	return strconv.FormatFloat(v, 'f', -1, 64), nil
}

func WebSearch(ctx context.Context, apiKey, query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 300 {
		return "", fmt.Errorf("invalid query")
	}
	if strings.TrimSpace(apiKey) == "" {
		return "", fmt.Errorf("web search not configured: SYNAPIC_API_KEY .env dosyasinda tanimli degil")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.synapicsearch.com/api/search?q="+url.QueryEscape(query)+"&apikey="+url.QueryEscape(strings.TrimSpace(apiKey)), nil)
	if err != nil {
		return "", err
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return "", fmt.Errorf("web search: api anahtari gecersiz")
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("web search %d", resp.StatusCode)
	}
	var out struct {
		Results []struct {
			URL         string  `json:"url"`
			Title       string  `json:"title"`
			Description string  `json:"description"`
			Score       float64 `json:"score"`
		} `json:"results"`
		Total int `json:"total"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Results) == 0 {
		return "no results", nil
	}
	var b strings.Builder
	for i, r := range out.Results {
		if i >= 5 {
			break
		}
		title := truncateRunes(strings.TrimSpace(r.Title), 120)
		desc := truncateRunes(strings.TrimSpace(r.Description), 300)
		link := truncateRunes(strings.TrimSpace(r.URL), 200)
		if title == "" {
			title = link
		}
		b.WriteString(fmt.Sprintf("%d. %s - %s (%s)\n", i+1, title, desc, link))
	}
	return strings.TrimSpace(b.String()), nil
}

var tagStripRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)
var spaceCollapseRe = regexp.MustCompile(`[ \t\xa0]+`)
var blankLineRe = regexp.MustCompile(`\n{3,}`)

func FetchURL(ctx context.Context, rawURL string) (string, error) {
	target, ok := validateURL(canonicalURL(rawURL))
	if !ok {
		return "", fmt.Errorf("invalid url")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Athena/1.0")
	req.Header.Set("Accept", "text/html,text/plain")
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("fetch %d", resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "text") && !strings.Contains(ct, "html") && !strings.Contains(ct, "xml") && !strings.Contains(ct, "json") {
		return "", fmt.Errorf("unsupported content: %s", truncateRunes(ct, 60))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return "", err
	}
	text := tagStripRe.ReplaceAllString(string(b), " ")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(spaceCollapseRe.ReplaceAllString(ln, " "))
		if ln != "" {
			kept = append(kept, ln)
		}
	}
	text = blankLineRe.ReplaceAllString(strings.Join(kept, "\n"), "\n\n")
	text = strings.TrimSpace(truncateRunes(text, 6000))
	if text == "" {
		return "empty page", nil
	}
	return text, nil
}

var appCacheMu sync.Mutex
var appCacheNames []string
var appCacheAt time.Time

func cachedAppNames() []string {
	appCacheMu.Lock()
	defer appCacheMu.Unlock()
	if appCacheNames != nil && time.Since(appCacheAt) < 5*time.Minute {
		return appCacheNames
	}
	switch runtime.GOOS {
	case "windows":
		appCacheNames = wincompat.ListApps()
		appCacheAt = time.Now()
		return appCacheNames
	case "linux":
		apps := linuxcompat.ListApps()
		names := make([]string, 0, len(apps))
		for _, a := range apps {
			names = append(names, a.Name)
		}
		appCacheNames = names
		appCacheAt = time.Now()
		return appCacheNames
	}
	dirs := []string{"/Applications", "/System/Applications", "/System/Applications/Utilities"}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		dirs = append(dirs, filepath.Join(h, "Applications"))
	}
	seen := make(map[string]bool)
	var names []string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".app") {
				continue
			}
			plain := strings.TrimSuffix(e.Name(), ".app")
			if seen[plain] {
				continue
			}
			seen[plain] = true
			names = append(names, plain)
		}
		if len(names) >= 500 {
			break
		}
	}
	appCacheNames = names
	appCacheAt = time.Now()
	return names
}

func DetectAppIntent(userMsg string) (string, bool) {
	lower := strings.ToLower(userMsg)
	if !openIntentRe.MatchString(lower) {
		return "", false
	}
	norm := normApp(lower)
	if norm == "" {
		return "", false
	}
	best := ""
	bestScore := 0
	scoreName := func(n string) int {
		if n == "" || len(n) < 3 {
			return 0
		}
		switch {
		case norm == n:
			return 4
		case strings.HasPrefix(norm, n):
			return 3
		case strings.Contains(norm, n):
			return 2
		}
		return 0
	}
	for k, v := range appAliases {
		if s := scoreName(normApp(k)); s > bestScore {
			bestScore = s
			best = v
		}
	}
	for _, plain := range cachedAppNames() {
		if s := scoreName(normApp(plain)); s > bestScore {
			bestScore = s
			best = plain
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

func piperAssetName() (string, bool) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "piper_macos_aarch64.tar.gz", true
	case "darwin/amd64":
		return "piper_macos_x64.tar.gz", true
	case "linux/amd64":
		return "piper_linux_x86_64.tar.gz", true
	case "linux/arm64":
		return "piper_linux_aarch64.tar.gz", true
	case "windows/amd64", "windows/arm64":
		return "piper_windows_amd64.zip", true
	}
	return "", false
}

func downloadFile(ctx context.Context, rawURL, dest string, maxBytes int64) error {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download %d", resp.StatusCode)
	}
	tmp := dest + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	_ = f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if n > maxBytes {
		_ = os.Remove(tmp)
		return fmt.Errorf("download too large")
	}
	if n == 0 {
		_ = os.Remove(tmp)
		return fmt.Errorf("empty download")
	}
	return os.Rename(tmp, dest)
}

func extractTarGz(src, dir string) (string, error) {
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 2)
	if _, err := io.ReadFull(f, head); err != nil {
		return "", err
	}
	if head[0] != 0x1f || head[1] != 0x8b {
		return "", fmt.Errorf("not a gzip archive")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := ""
	var total int64
	for i := 0; i < 1000; i++ {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		name := filepath.Clean(hdr.Name)
		if filepath.IsAbs(name) || name == "." || strings.HasPrefix(name, "..") {
			return "", fmt.Errorf("unsafe archive entry")
		}
		target := filepath.Join(dir, name)
		if !insideRoot(target, dir) {
			return "", fmt.Errorf("unsafe archive entry")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return "", err
			}
		case tar.TypeReg, tar.TypeRegA:
			total += hdr.Size
			if total > 300<<20 {
				return "", fmt.Errorf("archive too large")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return "", err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
			if err != nil {
				return "", err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, 100<<20)); err != nil {
				_ = out.Close()
				return "", err
			}
			_ = out.Close()
			base := filepath.Base(name)
			if base == "piper" || base == "piper.exe" {
				found = target
			}
		}
	}
	if found == "" {
		return "", fmt.Errorf("piper binary not found in archive")
	}
	return found, nil
}

func extractZip(src, dir string) (string, error) {
	r, err := zip.OpenReader(src)
	if err != nil {
		return "", err
	}
	defer r.Close()
	found := ""
	var total int64
	for _, f := range r.File {
		name := filepath.Clean(f.Name)
		if filepath.IsAbs(name) || name == "." || strings.HasPrefix(name, "..") {
			return "", fmt.Errorf("unsafe archive entry")
		}
		target := filepath.Join(dir, name)
		if !insideRoot(target, dir) {
			return "", fmt.Errorf("unsafe archive entry")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return "", err
			}
			continue
		}
		total += int64(f.UncompressedSize64)
		if total > 300<<20 {
			return "", fmt.Errorf("archive too large")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return "", err
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			_ = rc.Close()
			return "", err
		}
		_, err = io.Copy(out, io.LimitReader(rc, 100<<20))
		_ = rc.Close()
		_ = out.Close()
		if err != nil {
			return "", err
		}
		base := filepath.Base(name)
		if base == "piper" || base == "piper.exe" {
			found = target
		}
	}
	if found == "" {
		return "", fmt.Errorf("piper binary not found in archive")
	}
	return found, nil
}

func ensurePiper(ctx context.Context) (string, string, error) {
	dir := filepath.Join(dataDir(), "piper")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", err
	}
	model := filepath.Join(dir, "tr_TR-fahrettin-medium.onnx")
	modelJSON := model + ".json"
	bin := filepath.Join(dir, "piper", "piper")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	ready := true
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		ready = false
	}
	if st, err := os.Stat(model); err != nil || st.IsDir() || st.Size() < 1000000 {
		ready = false
	}
	if st, err := os.Stat(modelJSON); err != nil || st.IsDir() || st.Size() == 0 {
		ready = false
	}
	if ready {
		return bin, model, nil
	}
	asset, ok := piperAssetName()
	if !ok {
		return "", "", fmt.Errorf("piper unsupported on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if _, err := os.Stat(bin); err != nil {
		archive := filepath.Join(dir, asset)
		if err := downloadFile(ctx, "https://github.com/rhasspy/piper/releases/download/2023.11.14-2/"+asset, archive, 120<<20); err != nil {
			return "", "", err
		}
		var found string
		var err error
		if strings.HasSuffix(asset, ".zip") {
			found, err = extractZip(archive, dir)
		} else {
			found, err = extractTarGz(archive, dir)
		}
		_ = os.Remove(archive)
		if err != nil {
			return "", "", err
		}
		bin = found
	}
	if err := os.Chmod(bin, 0755); err != nil {
		return "", "", err
	}
	base := "https://huggingface.co/csukuangfj/vits-piper-tr_TR-fahrettin-medium/resolve/main/tr_TR-fahrettin-medium"
	if st, err := os.Stat(model); err != nil || st.Size() < 1000000 {
		if err := downloadFile(ctx, base+".onnx", model, 200<<20); err != nil {
			return "", "", err
		}
	}
	if st, err := os.Stat(modelJSON); err != nil || st.Size() == 0 {
		if err := downloadFile(ctx, base+".onnx.json", modelJSON, 4<<20); err != nil {
			return "", "", err
		}
	}
	return bin, model, nil
}

func synthesizePiper(ctx context.Context, text string) ([]byte, error) {
	bin, model, err := ensurePiper(ctx)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "athena-piper-*.wav")
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(path)
	cmd := exec.CommandContext(ctx, bin, "--model", model, "--output_file", path)
	wincompat.HideWindow(cmd)
	cmd.Stdin = strings.NewReader(text)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if msg == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%v: %s", err, msg)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > 8<<20 {
		return nil, fmt.Errorf("invalid piper output")
	}
	return b, nil
}

var sherpaBaseURL = "https://huggingface.co/csukuangfj/vits-piper-tr_TR-fahrettin-medium/resolve/main/"

var sherpaVoiceName = "fahrettin"

type sherpaAsset struct {
	name string
	file string
	min  int64
	max  int64
}

func sherpaAssets() []sherpaAsset {
	return []sherpaAsset{
		{"tr_TR-fahrettin-medium.onnx", "model.onnx", 10 << 20, 200 << 20},
		{"tokens.txt", "tokens.txt", 10, 1 << 20},
		{"espeak-ng-data/tr_dict", "espeak-ng-data/tr_dict", 100, 5 << 20},
		{"espeak-ng-data/phondata", "espeak-ng-data/phondata", 100, 5 << 20},
		{"espeak-ng-data/phondata-manifest", "espeak-ng-data/phondata-manifest", 10, 1 << 20},
		{"espeak-ng-data/phonindex", "espeak-ng-data/phonindex", 10, 1 << 20},
		{"espeak-ng-data/phontab", "espeak-ng-data/phontab", 10, 1 << 20},
		{"espeak-ng-data/intonations", "espeak-ng-data/intonations", 10, 1 << 20},
		{"espeak-ng-data/lang/trk/tr", "espeak-ng-data/lang/trk/tr", 10, 1 << 20},
	}
}

func ensureSherpaPython(ctx context.Context) error {
	for _, py := range pythonBinaries() {
		cmd := exec.CommandContext(ctx, py, pythonArgs(py, "-c", "import sherpa_onnx")...)
		wincompat.HideWindow(cmd)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	var lastOut []byte
	var lastErr error
	for _, pip := range pipBinaries() {
		args := []string{"install", "--user", "sherpa-onnx", "numpy"}
		if pip == "py" {
			args = []string{"-3", "-m", "pip", "install", "--user", "sherpa-onnx", "numpy"}
		}
		var out []byte
		cmd := exec.CommandContext(ctx, pip, args...)
		wincompat.HideWindow(cmd)
		out, lastErr = cmd.CombinedOutput()
		lastOut = out
		if lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		msg := strings.TrimSpace(string(lastOut))
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		if msg == "" {
			return lastErr
		}
		return fmt.Errorf("%v: %s", lastErr, msg)
	}
	for _, py := range pythonBinaries() {
		cmd := exec.CommandContext(ctx, py, pythonArgs(py, "-c", "import sherpa_onnx")...)
		wincompat.HideWindow(cmd)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("sherpa_onnx import failed")
}

func firstPython(ctx context.Context) string {
	for _, py := range pythonBinaries() {
		cmd := exec.CommandContext(ctx, py, pythonArgs(py, "-c", "import sherpa_onnx")...)
		wincompat.HideWindow(cmd)
		if err := cmd.Run(); err == nil {
			return py
		}
	}
	return "python3"
}

func ensureSherpaFiles(ctx context.Context) (string, error) {
	dir := filepath.Join(dataDir(), "sherpa")
	if err := os.MkdirAll(filepath.Join(dir, "espeak-ng-data", "lang", "trk"), 0755); err != nil {
		return "", err
	}
	marker := filepath.Join(dir, "voice.txt")
	if b, err := os.ReadFile(marker); err != nil || strings.TrimSpace(string(b)) != sherpaVoiceName {
		_ = os.RemoveAll(dir)
		if err := os.MkdirAll(filepath.Join(dir, "espeak-ng-data", "lang", "trk"), 0755); err != nil {
			return "", err
		}
		if err := os.WriteFile(marker, []byte(sherpaVoiceName+"\n"), 0644); err != nil {
			return "", err
		}
	}
	for _, a := range sherpaAssets() {
		dest := filepath.Join(dir, a.file)
		if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() >= a.min {
			continue
		}
		if err := downloadFile(ctx, sherpaBaseURL+a.name, dest, a.max); err != nil {
			return "", err
		}
		if st, err := os.Stat(dest); err != nil || st.Size() < a.min {
			_ = os.Remove(dest)
			return "", fmt.Errorf("invalid download: %s", a.name)
		}
	}
	return dir, nil
}

var sherpaScript = strings.Join([]string{
	"import sys",
	"import wave",
	"import numpy as np",
	"import sherpa_onnx",
	"base = sys.argv[1]",
	"inp = sys.argv[2]",
	"outp = sys.argv[3]",
	"f = open(inp, 'r', encoding='utf-8')",
	"text = f.read()",
	"f.close()",
	"vits = sherpa_onnx.OfflineTtsVitsModelConfig(model=base + '/model.onnx', lexicon='', tokens=base + '/tokens.txt', data_dir=base + '/espeak-ng-data', dict_dir='')",
	"mc = sherpa_onnx.OfflineTtsModelConfig(vits=vits, num_threads=1, debug=False, provider='cpu')",
	"cfg = sherpa_onnx.OfflineTtsConfig(model=mc, rule_fsts='', max_num_sentences=1)",
	"tts = sherpa_onnx.OfflineTts(cfg)",
	"audio = tts.generate(text, sid=0, speed=1.0)",
	"samples = (np.array(audio.samples, dtype=np.float32) * 32768).astype(np.int16)",
	"w = wave.open(outp, 'wb')",
	"w.setnchannels(1)",
	"w.setsampwidth(2)",
	"w.setframerate(audio.sample_rate)",
	"w.writeframes(samples.tobytes())",
	"w.close()",
	"print('ok')",
}, "\n")

func synthesizeSherpa(ctx context.Context, text string) ([]byte, error) {
	sherpaSetupMu.Lock()
	if sherpaSetupBusy {
		sherpaSetupMu.Unlock()
		return nil, fmt.Errorf("tts warming up")
	}
	sherpaSetupBusy = true
	sherpaSetupMu.Unlock()
	defer func() {
		sherpaSetupMu.Lock()
		sherpaSetupBusy = false
		sherpaSetupMu.Unlock()
	}()
	bctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := ensureSherpaPython(bctx); err != nil {
		return nil, err
	}
	dir, err := ensureSherpaFiles(bctx)
	if err != nil {
		return nil, err
	}
	inTmp, err := os.CreateTemp("", "athena-sherpa-in-*.txt")
	if err != nil {
		return nil, err
	}
	inPath := inTmp.Name()
	if _, err := inTmp.WriteString(text); err != nil {
		_ = inTmp.Close()
		_ = os.Remove(inPath)
		return nil, err
	}
	_ = inTmp.Close()
	defer os.Remove(inPath)
	scriptTmp, err := os.CreateTemp("", "athena-sherpa-*.py")
	if err != nil {
		return nil, err
	}
	scriptPath := scriptTmp.Name()
	if _, err := scriptTmp.WriteString(sherpaScript); err != nil {
		_ = scriptTmp.Close()
		_ = os.Remove(scriptPath)
		return nil, err
	}
	_ = scriptTmp.Close()
	defer os.Remove(scriptPath)
	outTmp, err := os.CreateTemp("", "athena-sherpa-*.wav")
	if err != nil {
		return nil, err
	}
	outPath := outTmp.Name()
	_ = outTmp.Close()
	defer os.Remove(outPath)
	py := firstPython(ctx)
	cmd := exec.CommandContext(ctx, py, pythonArgs(py, scriptPath, dir, inPath, outPath)...)
	wincompat.HideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		if msg == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%v: %s", err, msg)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		return nil, err
	}
	if len(b) < 1024 || len(b) > 8<<20 {
		return nil, fmt.Errorf("invalid sherpa output")
	}
	return b, nil
}
