package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var stdinReader = bufio.NewReader(os.Stdin)

type cfCreds struct {
	Token     string
	AccountID string
	ZoneID    string
}

type cfError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cfResp struct {
	Success bool            `json:"success"`
	Result  json.RawMessage `json:"result"`
	Errors  []cfError       `json:"errors"`
}

type cfTunnel struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Connections []json.RawMessage `json:"connections"`
}

type cfAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type cfIngress struct {
	Hostname string `json:"hostname,omitempty"`
	Service  string `json:"service"`
}

type cfConfig struct {
	Config struct {
		Ingress []cfIngress `json:"ingress"`
	} `json:"config"`
}

type cfZone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type cfDNSRecord struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

func askLine(prompt string) string {
	fmt.Print(prompt)
	line, _ := stdinReader.ReadString('\n')
	return strings.TrimSpace(line)
}

func cfRequest(method, path, token string, body any) (int, []byte) {
	var rdr io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		rdr = strings.NewReader(string(data))
	}
	req, err := http.NewRequest(method, "https://api.cloudflare.com/client/v4"+path, rdr)
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func cfDecode(data []byte) cfResp {
	var r cfResp
	_ = json.Unmarshal(data, &r)
	return r
}

func printCFErrors(data []byte) {
	r := cfDecode(data)
	for _, e := range r.Errors {
		fmt.Printf("  Cloudflare hatası %d: %s\n", e.Code, e.Message)
	}
}

func parseArgoToken(text string) *cfCreds {
	var b64 strings.Builder
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		b64.WriteString(line)
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(b64.String())
		if err != nil {
			return nil
		}
	}
	var parsed struct {
		APIToken  string `json:"apiToken"`
		AccountID string `json:"accountID"`
		ZoneID    string `json:"zoneID"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.APIToken == "" {
		return nil
	}
	return &cfCreds{Token: parsed.APIToken, AccountID: parsed.AccountID, ZoneID: parsed.ZoneID}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func loadCredentials() *cfCreds {
	if home, err := os.UserHomeDir(); err == nil {
		if data, err := os.ReadFile(filepath.Join(home, ".cloudflared", "cert.pem")); err == nil {
			if creds := parseArgoToken(string(data)); creds != nil {
				return creds
			}
		}
	}
	envToken := firstEnv("CLOUDFLARE_API_TOKEN", "CF_API_TOKEN")
	envAccount := firstEnv("CLOUDFLARE_ACCOUNT_ID", "CF_ACCOUNT_ID")
	if envToken != "" {
		return &cfCreds{Token: envToken, AccountID: envAccount}
	}
	token := askLine("Cloudflare API token (otomatik yapılandırma için, yoksa boş): ")
	if token == "" {
		return nil
	}
	account := envAccount
	if account == "" {
		account = askLine("Cloudflare Account ID: ")
	}
	return &cfCreds{Token: token, AccountID: account}
}

func resolveAccountID(creds *cfCreds) bool {
	if creds.AccountID != "" {
		return true
	}
	_, data := cfRequest("GET", "/accounts?per_page=50", creds.Token, nil)
	var accounts []cfAccount
	r := cfDecode(data)
	if err := json.Unmarshal(r.Result, &accounts); err != nil || len(accounts) == 0 {
		printCFErrors(data)
		return false
	}
	if len(accounts) == 1 {
		creds.AccountID = accounts[0].ID
		return true
	}
	fmt.Println("Birden fazla hesap bulundu:")
	for i, a := range accounts {
		fmt.Printf("  %d) %s (%s)\n", i+1, a.Name, a.ID)
	}
	choice := askLine("Hesap numarası seçin: ")
	var idx int
	_, _ = fmt.Sscanf(choice, "%d", &idx)
	if idx < 1 || idx > len(accounts) {
		return false
	}
	creds.AccountID = accounts[idx-1].ID
	return true
}

func normalizeHost(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}

func baseOf(host string) string {
	parts := strings.Split(host, ".")
	if len(parts) > 2 {
		return strings.Join(parts[1:], ".")
	}
	return host
}

func askHost(label, def, baseHint string) string {
	input := askLine(fmt.Sprintf("%s domain/subdomain (boş: %s): ", label, def))
	if input == "" {
		return def
	}
	host := normalizeHost(input)
	if strings.Contains(host, ".") {
		return host
	}
	base := askLine(fmt.Sprintf("Ana domain (boş: %s): ", baseHint))
	if base == "" {
		base = baseHint
	}
	return host + "." + normalizeHost(base)
}

func cloudflaredBinary() string {
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p
	}
	if _, err := os.Stat("/opt/homebrew/bin/cloudflared"); err == nil {
		return "/opt/homebrew/bin/cloudflared"
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidate := filepath.Join(pf, "cloudflared", "cloudflared.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func tunnelUnit(root string) unit {
	return unit{Key: "cloudflared", Dir: root, Log: filepath.Join(root, "cloudflared.log")}
}

func tunnelRunning() bool {
	return managerRunning(unit{Key: "cloudflared"})
}

func printManualTunnel(caracasHost, mainHost, tunnelID string) {
	target := "<TUNNEL_ID>.cfargotunnel.com"
	if tunnelID != "" {
		target = tunnelID + ".cfargotunnel.com"
	}
	fmt.Println("Otomatik güncelleme yapılamadı. Panelden şu eşlemeleri girin:")
	fmt.Printf("  Public Hostname: %s -> http://localhost:6060\n", caracasHost)
	fmt.Printf("  Public Hostname: %s -> http://localhost:7090\n", mainHost)
	fmt.Printf("  DNS CNAME: %s -> %s (Proxied)\n", caracasHost, target)
	fmt.Printf("  DNS CNAME: %s -> %s (Proxied)\n", mainHost, target)
	if tunnelID != "" {
		fmt.Printf("  veya komut: cloudflared tunnel route dns %s %s\n", tunnelID, caracasHost)
		fmt.Printf("  veya komut: cloudflared tunnel route dns %s %s\n", tunnelID, mainHost)
	}
}

func findZone(creds *cfCreds, host string) string {
	parts := strings.Split(host, ".")
	for i := 1; i+2 <= len(parts); i++ {
		candidate := strings.Join(parts[i:], ".")
		_, data := cfRequest("GET", "/zones?name="+candidate+"&per_page=5", creds.Token, nil)
		var zones []cfZone
		r := cfDecode(data)
		if err := json.Unmarshal(r.Result, &zones); err == nil && len(zones) > 0 {
			return zones[0].ID
		}
	}
	return ""
}

func ensureDNS(creds *cfCreds, host, tunnelID string) {
	target := tunnelID + ".cfargotunnel.com"
	zoneID := findZone(creds, host)
	if zoneID == "" {
		fmt.Printf("  DNS kaydı eklenemedi (zone bulunamadı/yetki yok): CNAME %s -> %s (Proxied)\n", host, target)
		return
	}
	_, data := cfRequest("GET", fmt.Sprintf("/zones/%s/dns_records?name=%s&type=CNAME", zoneID, host), creds.Token, nil)
	var records []cfDNSRecord
	r := cfDecode(data)
	_ = json.Unmarshal(r.Result, &records)
	body := map[string]any{"type": "CNAME", "name": host, "content": target, "proxied": true, "ttl": 1}
	if len(records) > 0 {
		if records[0].Content == target {
			fmt.Printf("  ✓ DNS zaten doğru: %s -> %s\n", host, target)
			return
		}
		status, data := cfRequest("PUT", fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, records[0].ID), creds.Token, body)
		if status >= 200 && status < 300 {
			fmt.Printf("  ✓ DNS güncellendi: %s -> %s\n", host, target)
		} else {
			fmt.Printf("  DNS güncellenemedi: %s (panelden CNAME ekleyin: %s)\n", host, target)
			printCFErrors(data)
		}
		return
	}
	status, data := cfRequest("POST", fmt.Sprintf("/zones/%s/dns_records", zoneID), creds.Token, body)
	if status >= 200 && status < 300 {
		fmt.Printf("  ✓ DNS eklendi: %s -> %s\n", host, target)
	} else {
		fmt.Printf("  DNS eklenemedi: %s (panelden CNAME ekleyin: %s)\n", host, target)
		printCFErrors(data)
	}
}

func updateTunnelConfig(cfg Config, caracasHost, mainHost string) string {
	fmt.Println("Cloudflare yapılandırması güncelleniyor...")
	creds := loadCredentials()
	if creds == nil {
		printManualTunnel(caracasHost, mainHost, cfg.TunnelID)
		return cfg.TunnelID
	}
	if !resolveAccountID(creds) {
		printManualTunnel(caracasHost, mainHost, cfg.TunnelID)
		return cfg.TunnelID
	}
	_, data := cfRequest("GET", fmt.Sprintf("/accounts/%s/cfd_tunnel?per_page=50", creds.AccountID), creds.Token, nil)
	var tunnels []cfTunnel
	r := cfDecode(data)
	if err := json.Unmarshal(r.Result, &tunnels); err != nil || len(tunnels) == 0 {
		fmt.Println("Tunnel listesi alınamadı:")
		printCFErrors(data)
		printManualTunnel(caracasHost, mainHost, cfg.TunnelID)
		return cfg.TunnelID
	}
	selected := tunnels[0]
	wantID := firstEnv("CF_TUNNEL_ID", "CLOUDFLARE_TUNNEL_ID")
	if wantID == "" {
		wantID = cfg.TunnelID
	}
	found := false
	if wantID != "" {
		for _, t := range tunnels {
			if t.ID == wantID {
				selected = t
				found = true
				break
			}
		}
	}
	if !found {
		for _, t := range tunnels {
			if len(t.Connections) > 0 {
				selected = t
				found = true
				break
			}
		}
	}
	if !found {
		for _, t := range tunnels {
			if t.Name == "yigitkabak" {
				selected = t
				break
			}
		}
	}
	fmt.Printf("Kullanılan tunnel: %s (%s)\n", selected.Name, selected.ID)
	_, data = cfRequest("GET", fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", creds.AccountID, selected.ID), creds.Token, nil)
	var current cfConfig
	r = cfDecode(data)
	_ = json.Unmarshal(r.Result, &current)
	ingress := make([]cfIngress, 0, len(current.Config.Ingress)+3)
	for _, rule := range current.Config.Ingress {
		if rule.Service == "http://localhost:6060" || rule.Service == "http://localhost:7090" {
			continue
		}
		if rule.Hostname == "" {
			continue
		}
		ingress = append(ingress, rule)
	}
	ingress = append(ingress, cfIngress{Hostname: caracasHost, Service: "http://localhost:6060"})
	ingress = append(ingress, cfIngress{Hostname: mainHost, Service: "http://localhost:7090"})
	ingress = append(ingress, cfIngress{Service: "http_status:404"})
	body := map[string]any{"config": map[string]any{"ingress": ingress, "warp-routing": map[string]bool{"enabled": false}}}
	status, data := cfRequest("PUT", fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", creds.AccountID, selected.ID), creds.Token, body)
	if status < 200 || status >= 300 {
		fmt.Println("Tunnel yapılandırması güncellenemedi:")
		printCFErrors(data)
		printManualTunnel(caracasHost, mainHost, selected.ID)
		return selected.ID
	}
	fmt.Printf("✓ Tunnel yapılandırması güncellendi: %s -> 6060, %s -> 7090\n", caracasHost, mainHost)
	ensureDNS(creds, caracasHost, selected.ID)
	ensureDNS(creds, mainHost, selected.ID)
	cfg.AccountID = creds.AccountID
	saveConfig(cfg)
	return selected.ID
}

func tunnelCommand(root string) {
	cfg := loadConfig()
	fmt.Println("Tunnel için domain/subdomain bilgisi:")
	fmt.Println("(örn: caracas.yigitkabak.tr yazabilir veya sadece caracas yazıp ana domaini belirtebilirsiniz)")
	caracasHost := askHost("Caracas", cfg.CaracasHost, "yigitkabak.tr")
	mainHost := askHost("Mainserver", cfg.MainserverHost, baseOf(caracasHost))
	tunnelID := updateTunnelConfig(cfg, caracasHost, mainHost)
	cfg.CaracasHost = caracasHost
	cfg.MainserverHost = mainHost
	if tunnelID != "" {
		cfg.TunnelID = tunnelID
	}
	saveConfig(cfg)
	fmt.Println()
	printTunnelGuide(cfg.CaracasHost, cfg.MainserverHost, cfg.TunnelID)
	fmt.Println()
	answer := strings.ToLower(askLine("Tunnel şimdi başlatılsın mı? [E/h]: "))
	if answer == "h" || answer == "hayır" || answer == "hayir" || answer == "no" {
		fmt.Println("Tunnel başlatılmadı. Başlatmak için: go run ./server-up tunnel")
		return
	}
	startTunnel(root, cfg)
	fmt.Println()
	printPorts(root)
}

func startTunnel(root string, cfg Config) {
	if tunnelRunning() {
		fmt.Println("✓ Cloudflare Tunnel zaten çalışıyor")
		return
	}
	u := tunnelUnit(root)
	if managerFileExists(u) {
		fmt.Println("Cloudflare Tunnel başlatılıyor...")
		if err := managerStart(u); err == nil {
			waitURL("https://"+cfg.CaracasHost+"/healthz", 30*time.Second)
			fmt.Println("✓ Cloudflare Tunnel başlatıldı")
			return
		} else {
			fmt.Printf("Servis yöneticisiyle başlatılamadı (%v), manuel moda geçiliyor...\n", err)
		}
	}
	bin := cloudflaredBinary()
	if bin == "" {
		fmt.Println("✗ cloudflared kurulu değil. Kurulum: brew install cloudflared (macOS/Linux) veya windows için cloudflared indirin")
		return
	}
	token := askLine("Cloudflare Tunnel token girin (boş bırakırsanız sadece bilgi gösterilir): ")
	if token == "" {
		fmt.Println("Token girilmedi, tunnel başlatılmadı.")
		return
	}
	u.Argv = []string{bin, "tunnel", "run", "--token", token}
	if err := managerStart(u); err == nil {
		fmt.Println("Cloudflare Tunnel başlatıldı, bağlantı kuruluyor...")
		if waitURL("https://"+cfg.CaracasHost+"/healthz", 30*time.Second) {
			fmt.Println("✓ Cloudflare Tunnel webden erişilebilir durumda")
		} else {
			fmt.Printf("✗ Tunnel doğrulanamadı, log dosyasına bakın: %s\n", u.Log)
		}
		return
	}
	if err := startDetached(root, bin, []string{"tunnel", "run", "--token", token}, u.Log); err != nil {
		fmt.Printf("✗ Cloudflare Tunnel başlatılamadı: %v\n", err)
		return
	}
	fmt.Println("Cloudflare Tunnel başlatıldı, bağlantı kuruluyor...")
	if waitURL("https://"+cfg.CaracasHost+"/healthz", 30*time.Second) {
		fmt.Println("✓ Cloudflare Tunnel webden erişilebilir durumda")
	} else {
		fmt.Printf("✗ Tunnel kurulamadı, log dosyasına bakın: %s\n", u.Log)
	}
}

func stopTunnel() {
	u := unit{Key: "cloudflared"}
	if managerRunning(u) {
		if err := managerStop(u); err == nil {
			fmt.Println("✓ Cloudflare Tunnel durduruldu")
			return
		}
	}
	var err error
	if runtime.GOOS == "windows" {
		err = exec.Command("taskkill", "/IM", "cloudflared.exe", "/F").Run()
	} else {
		err = exec.Command("pkill", "-f", "cloudflared tunnel run").Run()
	}
	if err == nil {
		fmt.Println("✓ Cloudflare Tunnel durduruldu")
		return
	}
	fmt.Println("Cloudflare Tunnel zaten kapalı")
}

func printTunnelGuide(caracasHost, mainHost, tunnelID string) {
	target := "<TUNNEL_ID>.cfargotunnel.com"
	if tunnelID != "" {
		target = tunnelID + ".cfargotunnel.com"
	}
	fmt.Printf(`Cloudflare Tunnel bağlantısı nasıl yapılır?
==========================================

Bu araç iki servisi internete açar:
  https://%s -> http://localhost:6060  (Caracas)
  https://%s -> http://localhost:7090  (Mainserver)

Adımlar:
1. İlk kurulumda bir kez: cloudflared tunnel login
2. Tarayıcıda one.dash.cloudflare.com adresini aç ve hesabına giriş yap.
3. Networks > Tunnels bölümünden tunnel'ını seç.
4. Public Hostnames sekmesinde şu kayıtları ekle:
     %s       http://localhost:6060
     %s   http://localhost:7090
5. DNS bölümünde aynı adlar için CNAME kaydı oluştur (Proxied açık olmalı):
     %s -> %s
     %s -> %s
6. Tunnel token'ını kopyala ve şu komutu çalıştır:
     cloudflared tunnel run --token TOKEN
   Ya da bu araca bırak:
     go run ./server-up tunnel
   Domain sorulur, yapılandırma güncellenir, tunnel otomatik başlar.
`, caracasHost, mainHost, caracasHost, mainHost, caracasHost, target, mainHost, target)
}
