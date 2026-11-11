package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type phoneRuntime struct {
	mu        sync.Mutex
	srv       *http.Server
	ln        net.Listener
	url       string
	host      string
	port      string
	certUntil int64
	err       string
}

type PhoneStatus struct {
	Mode       string `json:"mode"`
	Protocol   string `json:"protocol"`
	Active     bool   `json:"active"`
	Host       string `json:"host"`
	Port       string `json:"port"`
	URL        string `json:"url"`
	ConnectURL string `json:"connect_url"`
	IP         string `json:"ip"`
	MagicDNS   string `json:"magic_dns"`
	Tailscale  bool   `json:"tailscale"`
	CertUntil  int64  `json:"cert_until"`
	Error      string `json:"error"`
	Hint       string `json:"hint"`
}

type tailscaleInfo struct {
	Bin         string
	DNSName     string
	IP          string
	Running     bool
	CertDomains []string
}

func parseHTTPSMode(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "otomatik":
		return "auto", true
	case "on", "https", "secure", "guvenli":
		return "on", true
	case "off", "http", "plain":
		return "off", true
	}
	return "", false
}

func normalizeHTTPSMode(v string) string {
	if mode, ok := parseHTTPSMode(v); ok {
		return mode
	}
	return "auto"
}

func normalizeHTTPSHost(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimPrefix(v, "https://")
	v = strings.TrimPrefix(v, "http://")
	if i := strings.IndexAny(v, "/:"); i >= 0 {
		v = v[:i]
	}
	v = strings.Trim(v, ".")
	if v == "" || len(v) > 253 || strings.Contains(v, "..") {
		return ""
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return ""
		}
	}
	return v
}

func phoneURL(host, port string) string {
	host = strings.Trim(strings.TrimSpace(host), ".")
	if host == "" {
		return ""
	}
	if port == "" || port == "443" {
		return "https://" + host
	}
	return "https://" + host + ":" + port
}

func phoneConnectURL(base, token string) string {
	base = strings.TrimSpace(base)
	token = strings.TrimSpace(token)
	if base == "" || token == "" {
		return base
	}
	return base + "#athena-token=" + url.QueryEscape(token)
}

func readTailscaleInfo() tailscaleInfo {
	bin := tailscaleBin()
	info := tailscaleInfo{Bin: bin, IP: tailscaleCLIIP()}
	info.Running = info.IP != ""
	if bin == "" {
		return info
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	out, err := exec.CommandContext(ctx, bin, "status", "--json").Output()
	cancel()
	if err != nil {
		return info
	}
	var raw struct {
		BackendState string   `json:"BackendState"`
		CertDomains  []string `json:"CertDomains"`
		Self         struct {
			DNSName      string   `json:"DNSName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
		} `json:"Self"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return info
	}
	info.DNSName = strings.Trim(strings.TrimSpace(raw.Self.DNSName), ".")
	info.CertDomains = raw.CertDomains
	info.Running = strings.EqualFold(strings.TrimSpace(raw.BackendState), "Running") && info.Running
	if info.IP == "" {
		for _, addr := range raw.Self.TailscaleIPs {
			ip := net.ParseIP(strings.TrimSpace(addr))
			if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
				info.IP = ip.String()
				info.Running = true
				break
			}
		}
	}
	return info
}

func phoneHint(msg string, info tailscaleInfo) string {
	e := strings.ToLower(msg)
	switch {
	case info.Bin == "":
		return "Tailscale kurulu değil ya da komut satırı bulunamadı."
	case strings.Contains(e, "does not support getting tls certs") || strings.Contains(e, "tls certs"):
		return "Tailscale yönetim panelinde DNS bölümünden HTTPS Certificates'i aç, sonra yeniden dene."
	case strings.Contains(e, "magicdns"):
		return "Tailscale'de MagicDNS açık olmalı."
	case strings.Contains(e, "address already in use") || strings.Contains(e, "kullanılamıyor"):
		return "Port dolu. HTTPS portunu değiştirip yeniden dene."
	case strings.Contains(e, "makine adı"):
		return "Tailscale'de bu makinenin MagicDNS adı görünmüyor. Tailscale'i aç ve tekrar dene."
	default:
		return "Tailscale açık, bu makine tailnet'e bağlı ve HTTPS sertifikası etkin olmalı."
	}
}

func (s *Server) phoneStatus() PhoneStatus {
	info := readTailscaleInfo()
	host := normalizeHTTPSHost(s.cfg.HTTPSHost)
	if host == "" {
		host = info.DNSName
	}
	status := PhoneStatus{
		Mode:      s.cfg.HTTPSMode,
		Protocol:  "http",
		Host:      host,
		Port:      s.cfg.HTTPSPort,
		IP:        info.IP,
		MagicDNS:  info.DNSName,
		Tailscale: info.Running,
	}
	s.phone.mu.Lock()
	if s.phone.ln != nil {
		status.Active = true
		status.Protocol = "https"
		status.URL = s.phone.url
		status.Host = s.phone.host
		status.Port = s.phone.port
		status.CertUntil = s.phone.certUntil
	} else {
		status.URL = phoneURL(host, s.cfg.HTTPSPort)
		status.Error = s.phone.err
		if status.Error != "" {
			status.Hint = phoneHint(status.Error, info)
		}
	}
	s.phone.mu.Unlock()
	if s.cfg.HTTPSMode == "off" {
		status.Active = false
		status.Protocol = "http"
		status.URL = ""
		status.CertUntil = 0
		status.Error = ""
		status.Hint = ""
	}
	status.ConnectURL = phoneConnectURL(status.URL, s.cfg.APIToken)
	return status
}

func (s *Server) failPhone(msg string) {
	msg = truncateRunes(logClean(strings.TrimSpace(msg)), 260)
	s.phone.mu.Lock()
	s.phone.err = msg
	s.phone.mu.Unlock()
}

func (s *Server) phoneBind(info tailscaleInfo) string {
	ip := strings.TrimSpace(info.IP)
	if ip == "" {
		ip = tailscaleCLIIP()
	}
	if ip != "" {
		return ip
	}
	bound := net.ParseIP(strings.TrimSpace(s.cfg.Bind))
	if bound != nil && !bound.IsLoopback() {
		return s.cfg.Bind
	}
	return "127.0.0.1"
}

func listenHTTPS(bind, base string) (net.Listener, string, error) {
	n, err := strconv.Atoi(strings.TrimSpace(base))
	if err != nil || n < 1 || n > 65535 {
		n = 8443
	}
	for p := n; p < n+20 && p <= 65535; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(p)))
		if err == nil {
			return ln, strconv.Itoa(p), nil
		}
	}
	return nil, "", fmt.Errorf("%s portu kullanılamıyor", base)
}

func phoneCertPaths(host string) (string, string, error) {
	dir := filepath.Join(dataDir(), "certs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", "", err
	}
	base := strings.Trim(strings.ToLower(host), ".")
	if base == "" || strings.Contains(base, "..") || strings.ContainsAny(base, `/\`) {
		return "", "", fmt.Errorf("geçersiz makine adı")
	}
	return filepath.Join(dir, base+".crt"), filepath.Join(dir, base+".key"), nil
}

func certExpiry(path string) (int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	for len(b) > 0 {
		var block *pem.Block
		block, b = pem.Decode(b)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err == nil {
			return cert.NotAfter.Unix(), nil
		}
	}
	return 0, fmt.Errorf("sertifika okunamadı")
}

func ensureTailscaleCert(ctx context.Context, bin, host string) (string, string, error) {
	if bin == "" {
		return "", "", fmt.Errorf("Tailscale sertifikası alınamadı: tailscale bulunamadı")
	}
	certFile, keyFile, err := phoneCertPaths(host)
	if err != nil {
		return "", "", err
	}
	if until, err := certExpiry(certFile); err == nil && until > time.Now().Add(7*24*time.Hour).Unix() {
		if _, err := os.Stat(keyFile); err == nil {
			return certFile, keyFile, nil
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, "cert", "--cert-file", certFile, "--key-file", keyFile, host)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return "", "", fmt.Errorf("Tailscale sertifikası alınamadı: %s", truncateRunes(logClean(msg), 220))
	}
	if _, err := certExpiry(certFile); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(keyFile); err != nil {
		return "", "", fmt.Errorf("sertifika anahtarı oluşmadı")
	}
	return certFile, keyFile, nil
}

func (s *Server) enablePhone(ctx context.Context) (PhoneStatus, error) {
	info := readTailscaleInfo()
	host := normalizeHTTPSHost(s.cfg.HTTPSHost)
	if host == "" {
		host = info.DNSName
	}
	if host == "" {
		err := fmt.Errorf("Tailscale makine adı bulunamadı")
		s.failPhone(err.Error())
		return s.phoneStatus(), err
	}
	certFile := strings.TrimSpace(s.cfg.HTTPSCert)
	keyFile := strings.TrimSpace(s.cfg.HTTPSKey)
	if certFile == "" || keyFile == "" {
		var err error
		certFile, keyFile, err = ensureTailscaleCert(ctx, info.Bin, host)
		if err != nil {
			s.failPhone(err.Error())
			return s.phoneStatus(), err
		}
	}
	until, err := certExpiry(certFile)
	if err != nil {
		s.failPhone(err.Error())
		return s.phoneStatus(), err
	}
	s.phone.mu.Lock()
	same := s.phone.ln != nil && s.phone.host == host && s.phone.port == s.cfg.HTTPSPort
	s.phone.mu.Unlock()
	if same {
		return s.phoneStatus(), nil
	}
	bind := s.phoneBind(info)
	ln, port, err := listenHTTPS(bind, s.cfg.HTTPSPort)
	if err != nil {
		s.failPhone(err.Error())
		return s.phoneStatus(), err
	}
	handler := s.routesHandler
	if handler == nil {
		handler = s.Routes()
	}
	secureHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		handler.ServeHTTP(w, r)
	})
	srv := &http.Server{
		Handler:           secureHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	u := phoneURL(host, port)
	s.phone.mu.Lock()
	oldSrv := s.phone.srv
	oldLn := s.phone.ln
	oldURL := s.phone.url
	s.phone.srv = srv
	s.phone.ln = ln
	s.phone.url = u
	s.phone.host = host
	s.phone.port = port
	s.phone.certUntil = until
	s.phone.err = ""
	s.phone.mu.Unlock()
	if oldSrv != nil {
		_ = oldSrv.Close()
	} else if oldLn != nil {
		_ = oldLn.Close()
	}
	if oldURL != "" && oldURL != u {
		s.RemoveAccessURL(oldURL + " (Tailscale HTTPS)")
	}
	s.AddAccessURL(u + " (Tailscale HTTPS)")
	go func() {
		if err := srv.ServeTLS(ln, certFile, keyFile); err != nil && err != http.ErrServerClosed {
			s.failPhone(err.Error())
		}
	}()
	s.log.Info("phone https listening", "url", u)
	return s.phoneStatus(), nil
}

func (s *Server) stopPhone() {
	s.phone.mu.Lock()
	srv := s.phone.srv
	ln := s.phone.ln
	oldURL := s.phone.url
	s.phone.srv = nil
	s.phone.ln = nil
	s.phone.url = ""
	s.phone.host = ""
	s.phone.port = ""
	s.phone.certUntil = 0
	s.phone.err = ""
	s.phone.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	} else if ln != nil {
		_ = ln.Close()
	}
	if oldURL != "" {
		s.RemoveAccessURL(oldURL + " (Tailscale HTTPS)")
	}
}

func (s *Server) bootstrapPhone(ctx context.Context) {
	if s.cfg.HTTPSMode == "off" {
		return
	}
	info := readTailscaleInfo()
	if info.IP == "" && s.cfg.HTTPSHost == "" && s.cfg.HTTPSCert == "" {
		return
	}
	if _, err := s.enablePhone(ctx); err != nil {
		s.log.Warn("phone https unavailable", "err", err)
	}
}

func (s *Server) handlePhone(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !s.checkRate(w, r, false) {
			return
		}
		writeJSON(w, 200, s.phoneStatus())
	case http.MethodPost:
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Mode string `json:"mode"`
			Host string `json:"host"`
			Port string `json:"port"`
		}
		if !decodeJSON(w, r, 4<<10, &req) {
			return
		}
		mode := s.cfg.HTTPSMode
		if strings.TrimSpace(req.Mode) != "" {
			parsed, ok := parseHTTPSMode(req.Mode)
			if !ok {
				writeErr(w, 400, "mode auto, https or http olmalı")
				return
			}
			mode = parsed
		}
		host := normalizeHTTPSHost(req.Host)
		if strings.TrimSpace(req.Host) == "" {
			host = s.cfg.HTTPSHost
		}
		port := strings.TrimSpace(req.Port)
		if port == "" {
			port = s.cfg.HTTPSPort
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			writeErr(w, 400, "geçersiz port")
			return
		}
		port = strconv.Itoa(n)
		changes := map[string]*string{}
		setEnv := func(name, value string) {
			cp := value
			changes[name] = &cp
		}
		setEnv("ATHENA_HTTPS", mode)
		setEnv("ATHENA_HTTPS_HOST", host)
		setEnv("ATHENA_HTTPS_PORT", port)
		if err := writeEnvValues(envFilePath(), changes); err != nil {
			s.log.Error("phone settings write failed", "err", err)
			writeErr(w, 500, "ayarlar yazılamadı")
			return
		}
		s.cfg.HTTPSMode = mode
		s.cfg.HTTPSHost = host
		s.cfg.HTTPSPort = port
		if mode == "off" {
			s.stopPhone()
			writeJSON(w, 200, s.phoneStatus())
			return
		}
		info := readTailscaleInfo()
		if mode == "auto" && info.IP == "" && host == "" && s.cfg.HTTPSCert == "" {
			s.stopPhone()
			writeJSON(w, 200, s.phoneStatus())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		status, _ := s.enablePhone(ctx)
		writeJSON(w, 200, status)
	default:
		writeErr(w, 405, "method not allowed")
	}
}
