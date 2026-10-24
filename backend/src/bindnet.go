package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

func inCGNAT(ip net.IP) bool {
	v4 := ip.To4()
	return v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

func localInterfaceHasIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		var other net.IP
		switch v := a.(type) {
		case *net.IPNet:
			other = v.IP
		case *net.IPAddr:
			other = v.IP
		}
		if other != nil && other.Equal(ip) {
			return true
		}
	}
	return false
}

func tailscaleBin() string {
	bins := []string{
		"tailscale",
		"/usr/local/bin/tailscale",
		"/opt/homebrew/bin/tailscale",
		"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		"/usr/bin/tailscale",
		"/snap/bin/tailscale",
		"C:\\Program Files\\Tailscale\\tailscale.exe",
	}
	for _, bin := range bins {
		bin = strings.TrimSpace(bin)
		if bin == "" {
			continue
		}
		if _, err := exec.LookPath(bin); err == nil {
			return bin
		}
	}
	return ""
}

func tailscaleCLIIP() string {
	bin := tailscaleBin()
	if bin == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	out, err := exec.CommandContext(ctx, bin, "ip", "-4").Output()
	cancel()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		ip := net.ParseIP(line)
		if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
			return ip.String()
		}
	}
	return ""
}

func tailscaleIPv4() string {
	ip := tailscaleCLIIP()
	if ip == "" {
		return ""
	}
	if !localInterfaceHasIP(net.ParseIP(ip)) {
		return ""
	}
	return ip
}

func lanIPv4List() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLoopback() || inCGNAT(ip) {
				continue
			}
			s := ip.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	priority := map[string]int{}
	for i, s := range out {
		ip := net.ParseIP(s)
		if ip != nil && ip.IsPrivate() {
			priority[s] = i + 100
		} else {
			priority[s] = i + 200
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if priority[out[j]] < priority[out[i]] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func ResolveBind(raw string) string {
	b := strings.ToLower(strings.TrimSpace(raw))
	switch b {
	case "", "all", "*", "any", "0.0.0.0":
		return "0.0.0.0"
	case "tailscale", "ts":
		if ip := tailscaleIPv4(); ip != "" {
			return ip
		}
		return "127.0.0.1"
	case "lan", "local", "wifi":
		ips := lanIPv4List()
		if len(ips) > 0 {
			return ips[0]
		}
		return "127.0.0.1"
	}
	if net.ParseIP(b) != nil {
		return b
	}
	return "127.0.0.1"
}

func announceURLs(bind, port string) []string {
	p := ":" + port
	if bind == "0.0.0.0" || bind == "::" || bind == "" {
		var hosts []string
		hosts = append(hosts, "127.0.0.1")
		if ip := tailscaleIPv4(); ip != "" {
			hosts = append(hosts, ip+"|Tailscale")
		}
		for _, ip := range lanIPv4List() {
			if ip != "" {
				hosts = append(hosts, ip+"|Ağ")
			}
		}
		seen := map[string]bool{}
		var out []string
		for _, h := range hosts {
			ip := strings.SplitN(h, "|", 2)[0]
			if seen[ip] {
				continue
			}
			seen[ip] = true
			label := ""
			if idx := strings.Index(h, "|"); idx >= 0 {
				label = " (" + h[idx+1:] + ")"
			}
			out = append(out, "http://"+ip+p+label)
		}
		return out
	}
	ip := net.ParseIP(bind)
	if ip != nil && ip.IsLoopback() {
		return []string{"http://" + bind + p}
	}
	return []string{"http://127.0.0.1" + p, urlForHost(bind, port)}
}

func urlForHost(host, port string) string {
	label := ""
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && !ip.IsLoopback() {
		if inCGNAT(ip) {
			label = " (Tailscale)"
		} else {
			label = " (Ağ)"
		}
	}
	return "http://" + host + ":" + port + label
}

func listenPrimary(log *slog.Logger, bind, port string) (net.Listener, string) {
	addr := net.JoinHostPort(bind, port)
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, urlForHost(bind, port)
	}
	log.Warn("birincil adres acilamadi, yerel dinlemeye geciliyor", "addr", addr, "err", err)
	ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		log.Error("dinleyici acilamadi", "addr", addr, "err", err)
		os.Exit(1)
	}
	return ln, "http://127.0.0.1:" + port
}

func listenLoopbackExtra(bind, port string, primary net.Listener) (net.Listener, string) {
	ip := net.ParseIP(strings.TrimSpace(bind))
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return nil, ""
	}
	if strings.HasPrefix(primary.Addr().String(), "127.0.0.1:") {
		return nil, ""
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return nil, ""
	}
	return ln, "http://127.0.0.1:" + port
}

func attachTailscale(log *slog.Logger, srv *Server, httpSrv *http.Server, port string) {
	try := func() bool {
		ip := tailscaleIPv4()
		if ip == "" {
			return false
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(ip, port))
		if err != nil {
			return false
		}
		u := urlForHost(ip, port)
		srv.AddAccessURL(u)
		log.Info("listening", "addr", ln.Addr().String())
		log.Info("erisim adresi", "url", u)
		go func() {
			_ = httpSrv.Serve(ln)
		}()
		return true
	}
	if try() {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if try() {
			return
		}
	}
}

type accessReport struct {
	Bind      string   `json:"bind"`
	Port      string   `json:"port"`
	Tailscale bool     `json:"tailscale"`
	URLs      []string `json:"urls"`
}
