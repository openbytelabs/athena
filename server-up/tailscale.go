package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type tailscaleState struct {
	IP string `json:"ip"`
}

func tailscaleConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "server-up", "tailscale.json")
}

func loadTailscaleIP() string {
	p := tailscaleConfigPath()
	if p == "" {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	var st tailscaleState
	if err := json.Unmarshal(data, &st); err != nil {
		return ""
	}
	return st.IP
}

func saveTailscaleIP(ip string) {
	p := tailscaleConfigPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return
	}
	data, err := json.MarshalIndent(tailscaleState{IP: ip}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0644)
}

func tailscaleBinary() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	candidates := []string{
		"/usr/local/bin/tailscale",
		"/opt/homebrew/bin/tailscale",
		"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		"/usr/bin/tailscale",
		"/bin/tailscale",
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "Tailscale", "tailscale.exe"))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func runTailscale(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	return string(out), err
}

func runAttached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func askYes(prompt string) bool {
	ans := strings.ToLower(askLine(prompt))
	return ans != "h" && ans != "hayır" && ans != "hayir" && ans != "no"
}

func firstLine(s string) string {
	return strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
}

func tailscaleIPv4(bin string) string {
	out, err := runTailscale(bin, "ip", "-4")
	if err != nil {
		return ""
	}
	for _, tok := range strings.Fields(out) {
		if ip := net.ParseIP(tok); ip != nil && ip.To4() != nil {
			return tok
		}
	}
	return ""
}

func tailscaleDNSName(bin string) string {
	out, err := runTailscale(bin, "status", "--json")
	if err != nil {
		return ""
	}
	var st struct {
		Self struct {
			DNSName string `json:"DNSName"`
		} `json:"Self"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		return ""
	}
	return strings.TrimSuffix(st.Self.DNSName, ".")
}

func inTailscaleRange(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

func installTailscale() bool {
	switch runtime.GOOS {
	case "darwin":
		if brew, err := exec.LookPath("brew"); err == nil {
			if askYes("Tailscale Homebrew ile kurulsun mu? [E/h]: ") {
				return runAttached(brew, "install", "--cask", "tailscale") == nil
			}
			return false
		}
		fmt.Println("macOS için indirin: https://tailscale.com/download/macos")
		fmt.Println("İndirilen paketi kurup Tailscale uygulamasından giriş yapın.")
		return false
	case "linux":
		if askYes("Tailscale şimdi kurulsun mu? [E/h]: ") {
			return runAttached("sh", "-c", "curl -fsSL https://tailscale.com/install.sh | sh") == nil
		}
		return false
	case "windows":
		if winget, err := exec.LookPath("winget"); err == nil {
			if askYes("Tailscale winget ile kurulsun mu? [E/h]: ") {
				return runAttached(winget, "install", "-e", "--id", "Tailscale.Tailscale", "--accept-package-agreements", "--accept-source-agreements") == nil
			}
			return false
		}
		fmt.Println("Windows için indirin: https://tailscale.com/download/windows")
		return false
	default:
		fmt.Println("İndirme sayfası: https://tailscale.com/download")
		return false
	}
}

func printTailscaleGuide() {
	fmt.Println(`Tailscale bağlantı rehberi
==========================

Tailscale, cihazlarınız arasında şifreli özel ağ kurar.
Aynı tailnet'e bağlı cihazlar bu Mac'teki servislere
Tailscale IP adresi üzerinden erişebilir.

Kurulum:
  macOS:   brew install --cask tailscale
           veya https://tailscale.com/download/macos
  Linux:   curl -fsSL https://tailscale.com/install.sh | sh
  Windows: winget install -e --id Tailscale.Tailscale
           veya https://tailscale.com/download/windows

Bağlanma:
  tailscale up
  Tarayıcı açılır, Tailscale hesabınızla giriş yapın ve onaylayın.

IP adresini bulma:
  tailscale ip -4

Servislere erişim (aynı tailnet'teki cihazlardan):
  http://<TAILSCALE-IP>:6060   Caracas
  http://<TAILSCALE-IP>:7090   Mainserver

Yönetim paneli: https://login.tailscale.com/admin/machines`)
}

func tailscaleCommand(root string) {
	fmt.Println("Tailscale kurulum ve bağlantı asistanı")
	fmt.Println("======================================")
	fmt.Println()
	printTailscaleGuide()
	fmt.Println()
	bin := tailscaleBinary()
	if bin == "" {
		fmt.Println("Tailscale kurulu değil.")
		if askYes("Tailscale şimdi kurulsun mu? [E/h]: ") {
			installTailscale()
			bin = tailscaleBinary()
		}
		if bin == "" {
			fmt.Println("Kurulum tamamlanınca tekrar deneyin: go run ./server-up tailscale")
			return
		}
	}
	if out, err := runTailscale(bin, "version"); err == nil && firstLine(out) != "" {
		fmt.Printf("Tailscale sürümü: %s\n", firstLine(out))
	}
	status, statusErr := runTailscale(bin, "status")
	fmt.Println("Durum:")
	fmt.Print(status)
	if !strings.HasSuffix(status, "\n") {
		fmt.Println()
	}
	if statusErr != nil {
		fmt.Println("Tailscale bağlı görünmüyor.")
		if askYes("tailscale up çalıştırılsın mı? [E/h]: ") {
			_ = runAttached(bin, "up")
			status, statusErr = runTailscale(bin, "status")
			fmt.Println("Güncel durum:")
			fmt.Print(status)
			if !strings.HasSuffix(status, "\n") {
				fmt.Println()
			}
			if statusErr != nil {
				fmt.Println("Bağlantı kurulamadı. Girişi tamamlayıp tekrar deneyin: go run ./server-up tailscale")
				return
			}
		}
	}
	detected := tailscaleIPv4(bin)
	def := detected
	if def == "" {
		def = loadTailscaleIP()
	}
	prompt := "Tailscale IP adresi"
	if def != "" {
		prompt += fmt.Sprintf(" (boş: %s)", def)
	}
	prompt += ": "
	ip := strings.TrimSpace(askLine(prompt))
	if ip == "" {
		ip = def
	}
	if ip == "" {
		fmt.Println("IP adresi girilmedi. Bulmak için: tailscale ip -4")
		return
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		fmt.Printf("Geçersiz IP adresi: %s\n", ip)
		return
	}
	if !inTailscaleRange(parsed) {
		fmt.Println("Not: Tailscale IP adresleri genellikle 100.x.x.x aralığındadır.")
	}
	saveTailscaleIP(ip)
	dnsName := tailscaleDNSName(bin)
	fmt.Println()
	fmt.Printf("Tailscale IP: %s\n", ip)
	if dnsName != "" {
		fmt.Printf("MagicDNS adı: %s\n", dnsName)
	}
	fmt.Println("Erişim adresleri:")
	for _, s := range services(root) {
		fmt.Printf("  %s: http://%s:%d%s\n", s.Name, ip, s.Port, s.HealthPath)
		if dnsName != "" {
			fmt.Printf("  %s (MagicDNS): http://%s:%d%s\n", s.Name, dnsName, s.Port, s.HealthPath)
		}
	}
	fmt.Println()
	allOK := true
	for _, s := range services(root) {
		url := fmt.Sprintf("http://%s:%d%s", ip, s.Port, s.HealthPath)
		ok := checkURL(url)
		fmt.Printf("%s %s (%s)\n", mark(ok), s.Name, url)
		if !ok {
			allOK = false
		}
	}
	if !allOK {
		fmt.Println("Bazı servisler Tailscale IP üzerinden cevap vermiyor.")
		if askYes("Servisler şimdi başlatılsın mı? [E/h]: ") {
			for _, s := range services(root) {
				startService(s)
			}
			fmt.Println("Tekrar kontrol:")
			for _, s := range services(root) {
				url := fmt.Sprintf("http://%s:%d%s", ip, s.Port, s.HealthPath)
				fmt.Printf("%s %s\n", mark(checkURL(url)), s.Name)
			}
		}
	}
	fmt.Println()
	fmt.Println("Telefonunuzda/cihazınızda Tailscale uygulamasını açıp aynı hesapla giriş yapın, sonra yukarıdaki adresleri kullanın.")
}
