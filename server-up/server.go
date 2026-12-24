package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	Key        string
	Name       string
	Dir        string
	Binary     string
	Port       int
	Host       string
	HealthPath string
	LogFile    string
}

type Config struct {
	CaracasHost    string `json:"caracas_host"`
	MainserverHost string `json:"mainserver_host"`
	TunnelID       string `json:"tunnel_id,omitempty"`
	AccountID      string `json:"account_id,omitempty"`
}

type unit struct {
	Key  string
	Dir  string
	Argv []string
	Log  string
}

func (u unit) label() string {
	return "tr.yigitkabak." + u.Key
}

func (u unit) linuxUnit() string {
	return "server-up-" + u.Key + ".service"
}

func (u unit) taskName() string {
	return "server-up-" + u.Key
}

func defaultConfig() Config {
	return Config{CaracasHost: "caracas.yigitkabak.tr", MainserverHost: "athenaproxy.yigitkabak.tr"}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "server-up", "config.json")
}

func loadConfig() Config {
	cfg := defaultConfig()
	p := configPath()
	if p == "" {
		return cfg
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	var saved Config
	if err := json.Unmarshal(data, &saved); err != nil {
		return cfg
	}
	if saved.CaracasHost != "" {
		cfg.CaracasHost = saved.CaracasHost
	}
	if saved.MainserverHost != "" {
		cfg.MainserverHost = saved.MainserverHost
	}
	cfg.TunnelID = saved.TunnelID
	cfg.AccountID = saved.AccountID
	return cfg
}

func saveConfig(cfg Config) {
	p := configPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0644)
}

func projectRoot() string {
	var candidates []string
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Dir(filepath.Dir(file)))
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd, filepath.Dir(cwd))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe), filepath.Dir(filepath.Dir(exe)))
	}
	for _, c := range candidates {
		if isProjectRoot(c) {
			return c
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "."
}

func isProjectRoot(p string) bool {
	if _, err := os.Stat(filepath.Join(p, "caracas", "main.go")); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(p, "mainserver", "main.go"))
	return err == nil
}

func services(root string) []Service {
	cfg := loadConfig()
	return []Service{
		{
			Key:        "caracas",
			Name:       "Caracas",
			Dir:        filepath.Join(root, "caracas"),
			Binary:     "backend",
			Port:       6060,
			Host:       cfg.CaracasHost,
			HealthPath: "/healthz",
			LogFile:    filepath.Join(root, "caracas", "caracas.log"),
		},
		{
			Key:        "mainserver",
			Name:       "Mainserver",
			Dir:        filepath.Join(root, "mainserver"),
			Binary:     "mainserver",
			Port:       7090,
			Host:       cfg.MainserverHost,
			HealthPath: "/health",
			LogFile:    filepath.Join(root, "mainserver", "mainserver.log"),
		},
	}
}

func binaryFileName(base string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(base, ".exe") {
		return base + ".exe"
	}
	return base
}

func (s Service) binPath() string {
	return filepath.Join(s.Dir, binaryFileName(s.Binary))
}

func (s Service) PublicURL() string {
	return "https://" + s.Host
}

func (s Service) localHealthURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", s.Port, s.HealthPath)
}

func (s Service) publicHealthURL() string {
	return s.PublicURL() + s.HealthPath
}

func (s Service) unit() unit {
	return unit{Key: s.Key, Dir: s.Dir, Argv: []string{s.binPath()}, Log: s.LogFile}
}

func mark(ok bool) string {
	if ok {
		return "✓ açık"
	}
	return "✗ kapalı"
}

func checkURL(url string) bool {
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func waitURL(url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if checkURL(url) {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return checkURL(url)
}

func launchdPID(label string) (int, bool) {
	out, err := exec.Command("launchctl", "list").Output()
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[2] == label && fields[0] != "-" {
			if pid, err := strconv.Atoi(fields[0]); err == nil && pid > 0 {
				return pid, true
			}
		}
	}
	return 0, false
}

func plistPath(label string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

func plistExists(label string) bool {
	p := plistPath(label)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func launchctlBootstrap(label string) error {
	return exec.Command("launchctl", "bootstrap", fmt.Sprintf("gui/%d", os.Getuid()), plistPath(label)).Run()
}

func launchctlBootout(label string) error {
	return exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), label)).Run()
}

func linuxUnitPath(u unit) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "systemd", "user", u.linuxUnit())
}

func taskExists(u unit) bool {
	return exec.Command("schtasks", "/Query", "/TN", u.taskName()).Run() == nil
}

func managerFileExists(u unit) bool {
	switch runtime.GOOS {
	case "darwin":
		return plistExists(u.label())
	case "linux":
		p := linuxUnitPath(u)
		if p == "" {
			return false
		}
		_, err := os.Stat(p)
		return err == nil
	case "windows":
		return taskExists(u)
	}
	return false
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func quoteArg(a string) string {
	if strings.ContainsAny(a, " \t\"") {
		return `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
	}
	return a
}

func ensureUnitFile(u unit) error {
	switch runtime.GOOS {
	case "darwin":
		if plistExists(u.label()) {
			return nil
		}
		if len(u.Argv) == 0 {
			return fmt.Errorf("unit tanımı yok: %s", u.Key)
		}
		p := plistPath(u.label())
		if p == "" {
			return fmt.Errorf("kullanıcı klasörü bulunamadı")
		}
		var args strings.Builder
		for _, a := range u.Argv {
			fmt.Fprintf(&args, "<string>%s</string>", xmlEscape(a))
		}
		content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
<key>Label</key>
<string>%s</string>
<key>ProgramArguments</key>
<array>%s</array>
<key>WorkingDirectory</key>
<string>%s</string>
<key>StandardOutPath</key>
<string>%s</string>
<key>StandardErrorPath</key>
<string>%s</string>
<key>RunAtLoad</key>
<true/>
<key>KeepAlive</key>
<true/>
</dict>
</plist>
`, xmlEscape(u.label()), args.String(), xmlEscape(u.Dir), xmlEscape(u.Log), xmlEscape(u.Log))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(content), 0644)
	case "linux":
		if len(u.Argv) == 0 {
			if managerFileExists(u) {
				return nil
			}
			return fmt.Errorf("unit tanımı yok: %s", u.Key)
		}
		p := linuxUnitPath(u)
		if p == "" {
			return fmt.Errorf("kullanıcı config klasörü bulunamadı")
		}
		quoted := make([]string, len(u.Argv))
		for i, a := range u.Argv {
			quoted[i] = quoteArg(a)
		}
		content := fmt.Sprintf(`[Unit]
Description=server-up %s
After=network.target

[Service]
WorkingDirectory=%s
ExecStart=%s
Restart=always
StandardOutput=append:%s
StandardError=append:%s

[Install]
WantedBy=default.target
`, u.Key, u.Dir, strings.Join(quoted, " "), u.Log, u.Log)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(content), 0644)
	case "windows":
		if len(u.Argv) == 0 {
			if managerFileExists(u) {
				return nil
			}
			return fmt.Errorf("unit tanımı yok: %s", u.Key)
		}
		p := windowsLauncherPath(u)
		if p == "" {
			return fmt.Errorf("kullanıcı config klasörü bulunamadı")
		}
		parts := make([]string, 0, len(u.Argv))
		for _, a := range u.Argv {
			parts = append(parts, quoteArg(a))
		}
		content := "@echo off\r\n" + fmt.Sprintf("cd /d \"%s\"\r\n", u.Dir) + fmt.Sprintf("%s >> \"%s\" 2>&1\r\n", strings.Join(parts, " "), u.Log)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(content), 0644)
	}
	return nil
}

func windowsLauncherPath(u unit) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "server-up", u.Key+".cmd")
}

func windowsTaskCommand(u unit) string {
	return fmt.Sprintf(`cmd.exe /c "%s"`, windowsLauncherPath(u))
}

func managerRunning(u unit) bool {
	switch runtime.GOOS {
	case "darwin":
		_, ok := launchdPID(u.label())
		return ok
	case "linux":
		return exec.Command("systemctl", "--user", "is-active", "--quiet", u.linuxUnit()).Run() == nil
	case "windows":
		return taskExists(u)
	}
	return false
}

func managerStart(u unit) error {
	switch runtime.GOOS {
	case "darwin":
		if err := ensureUnitFile(u); err != nil {
			return err
		}
		if managerRunning(u) {
			return nil
		}
		if err := launchctlBootstrap(u.label()); err == nil {
			return nil
		}
		_ = launchctlBootout(u.label())
		return launchctlBootstrap(u.label())
	case "linux":
		if err := ensureUnitFile(u); err != nil {
			return err
		}
		if err := exec.Command("systemctl", "--user", "daemon-reload").Run(); err != nil {
			return err
		}
		return exec.Command("systemctl", "--user", "enable", "--now", u.linuxUnit()).Run()
	case "windows":
		if len(u.Argv) == 0 {
			if taskExists(u) {
				return exec.Command("schtasks", "/Run", "/TN", u.taskName()).Run()
			}
			return fmt.Errorf("görev tanımı yok: %s", u.Key)
		}
		if err := ensureUnitFile(u); err != nil {
			return err
		}
		if err := exec.Command("schtasks", "/Create", "/TN", u.taskName(), "/TR", windowsTaskCommand(u), "/SC", "ONLOGON", "/F").Run(); err != nil {
			return err
		}
		return exec.Command("schtasks", "/Run", "/TN", u.taskName()).Run()
	}
	return fmt.Errorf("desteklenmeyen işletim sistemi: %s", runtime.GOOS)
}

func managerStop(u unit) error {
	switch runtime.GOOS {
	case "darwin":
		return launchctlBootout(u.label())
	case "linux":
		return exec.Command("systemctl", "--user", "disable", "--now", u.linuxUnit()).Run()
	case "windows":
		_ = exec.Command("schtasks", "/End", "/TN", u.taskName()).Run()
		if u.Key == "cloudflared" {
			_ = exec.Command("taskkill", "/IM", "cloudflared.exe", "/F").Run()
		}
		return nil
	}
	return fmt.Errorf("desteklenmeyen işletim sistemi: %s", runtime.GOOS)
}

func startDetached(dir, bin string, args []string, logFile string) error {
	logf, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdout = logf
	cmd.Stderr = logf
	cmd.Stdin = nil
	return cmd.Start()
}

func ensureBuilt(s Service) error {
	if _, err := os.Stat(s.binPath()); err == nil {
		return nil
	}
	fmt.Printf("%s binary bulunamadı, derleniyor...\n", s.Name)
	cmd := exec.Command("go", "build", "-o", binaryFileName(s.Binary), ".")
	cmd.Dir = s.Dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if _, err := os.Stat(s.binPath()); err == nil {
		return nil
	}
	alt := filepath.Join(s.Dir, s.Binary)
	if alt != s.binPath() {
		if _, err := os.Stat(alt); err == nil {
			return os.Rename(alt, s.binPath())
		}
	}
	return fmt.Errorf("derleme sonrası binary bulunamadı: %s", s.binPath())
}

func startService(s Service) {
	if checkURL(s.localHealthURL()) {
		fmt.Printf("✓ %s zaten çalışıyor (port %d)\n", s.Name, s.Port)
		return
	}
	fmt.Printf("%s başlatılıyor...\n", s.Name)
	if err := ensureBuilt(s); err != nil {
		fmt.Printf("✗ %s derlenemedi: %v\n", s.Name, err)
		return
	}
	u := s.unit()
	if err := managerStart(u); err == nil {
		if waitURL(s.localHealthURL(), 20*time.Second) {
			fmt.Printf("✓ %s başlatıldı (port %d)\n", s.Name, s.Port)
		} else {
			fmt.Printf("✗ %s başlamadı, log dosyasına bakın: %s\n", s.Name, s.LogFile)
		}
		return
	} else {
		fmt.Printf("  Servis yöneticisi kullanılamadı (%v), doğrudan başlatılıyor...\n", err)
	}
	if err := startDetached(s.Dir, s.binPath(), nil, s.LogFile); err != nil {
		fmt.Printf("✗ %s başlatılamadı: %v\n", s.Name, err)
		return
	}
	if waitURL(s.localHealthURL(), 20*time.Second) {
		fmt.Printf("✓ %s başlatıldı (port %d)\n", s.Name, s.Port)
	} else {
		fmt.Printf("✗ %s başlamadı, log dosyasına bakın: %s\n", s.Name, s.LogFile)
	}
}

func pidOnPortLsof(port int) int {
	out, err := exec.Command("lsof", fmt.Sprintf("-tiTCP:%d", port), "-sTCP:LISTEN").Output()
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

func pidOnPortSS(port int) int {
	out, err := exec.Command("ss", "-tlnp").Output()
	if err != nil {
		return 0
	}
	needles := []string{":" + strconv.Itoa(port) + " ", ":" + strconv.Itoa(port) + "\t"}
	for _, line := range strings.Split(string(out), "\n") {
		matched := false
		for _, n := range needles {
			if strings.Contains(line, n) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		idx := strings.Index(line, "pid=")
		if idx < 0 {
			continue
		}
		rest := line[idx+4:]
		end := 0
		for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
			end++
		}
		if pid, err := strconv.Atoi(rest[:end]); err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

func pidOnPortWindows(port int) int {
	out, err := exec.Command("netstat", "-ano", "-p", "TCP").Output()
	if err != nil {
		return 0
	}
	suffix := ":" + strconv.Itoa(port)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 5 && fields[3] == "LISTENING" && strings.HasSuffix(fields[1], suffix) {
			if pid, err := strconv.Atoi(fields[4]); err == nil && pid > 0 {
				return pid
			}
		}
	}
	return 0
}

func pidOnPort(port int) int {
	switch runtime.GOOS {
	case "windows":
		return pidOnPortWindows(port)
	case "linux":
		if pid := pidOnPortLsof(port); pid > 0 {
			return pid
		}
		return pidOnPortSS(port)
	default:
		return pidOnPortLsof(port)
	}
}

func killPID(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Kill() == nil
}

func stopService(s Service) {
	u := s.unit()
	if managerRunning(u) {
		if err := managerStop(u); err == nil {
			if runtime.GOOS == "windows" {
				if pid := pidOnPort(s.Port); pid > 0 {
					killPID(pid)
				}
			}
			fmt.Printf("✓ %s durduruldu (port %d)\n", s.Name, s.Port)
			return
		}
	}
	if pid := pidOnPort(s.Port); pid > 0 && killPID(pid) {
		fmt.Printf("✓ %s durduruldu (port %d)\n", s.Name, s.Port)
		return
	}
	fmt.Printf("%s zaten kapalı (port %d)\n", s.Name, s.Port)
}

func printServiceStatus(s Service) {
	fmt.Printf("%s:\n", s.Name)
	fmt.Printf("  Port: %d\n", s.Port)
	fmt.Printf("  Lokal: %s (%s)\n", mark(checkURL(s.localHealthURL())), s.localHealthURL())
	fmt.Printf("  Web: %s (%s)\n", mark(checkURL(s.publicHealthURL())), s.publicHealthURL())
}
