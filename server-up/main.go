package main

import (
	"fmt"
	"os"
)

func main() {
	root := projectRoot()
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage()
		fmt.Println()
		printPorts(root)
		fmt.Println()
		printStatus(root)
		return
	}
	switch args[0] {
	case "up", "baslat", "başlat", "start":
		up(root)
	case "down", "durdur", "stop":
		down(root)
	case "status", "durum":
		printStatus(root)
	case "tunnel":
		tunnelCommand(root)
	case "tailscale":
		tailscaleCommand(root)
	case "guide", "cloudflare", "yardim", "yardım":
		cfg := loadConfig()
		printPorts(root)
		fmt.Println()
		printTunnelGuide(cfg.CaracasHost, cfg.MainserverHost, cfg.TunnelID)
	case "help", "-h", "--help":
		cfg := loadConfig()
		printUsage()
		fmt.Println()
		printPorts(root)
		fmt.Println()
		printTunnelGuide(cfg.CaracasHost, cfg.MainserverHost, cfg.TunnelID)
	default:
		fmt.Printf("Bilinmeyen komut: %s\n\n", args[0])
		printUsage()
	}
}

func up(root string) {
	for _, s := range services(root) {
		startService(s)
	}
	startTunnel(root, loadConfig())
	fmt.Println()
	printPorts(root)
	fmt.Println()
	for _, s := range services(root) {
		fmt.Printf("%s web adresi: %s%s\n", s.Name, s.PublicURL(), s.HealthPath)
	}
}

func down(root string) {
	stopTunnel()
	for _, s := range services(root) {
		stopService(s)
	}
	fmt.Println()
	fmt.Println("Tüm servisler durduruldu.")
}

func printStatus(root string) {
	fmt.Println("Durum:")
	for _, s := range services(root) {
		printServiceStatus(s)
	}
	fmt.Printf("Cloudflare Tunnel:\n  Durum: %s\n", mark(tunnelRunning()))
	if cloudflaredBinary() == "" {
		fmt.Println("  Not: cloudflared kurulu değil (kurulum: brew install cloudflared)")
	}
}

func printPorts(root string) {
	fmt.Println("Portlar ve adresler:")
	for _, s := range services(root) {
		fmt.Printf("  %s: http://127.0.0.1:%d%s -> %s%s\n", s.Name, s.Port, s.HealthPath, s.PublicURL(), s.HealthPath)
	}
	fmt.Println("  Cloudflare Tunnel: caracas.yigitkabak.tr (6060) + athenaproxy.yigitkabak.tr (7090)")
}

func printUsage() {
	fmt.Println(`server-up - Caracas ve Mainserver kontrol aracı

Komutlar:
  go run ./server-up up       Caracas + Mainserver + Tunnel başlatır
  go run ./server-up down     Hepsini durdurur
  go run ./server-up status   Durum, portlar ve web adresleri
  go run ./server-up tunnel   Domain/subdomain sorar, Cloudflare yapılandırmasını günceller, tunnel'ı başlatır
  go run ./server-up tailscale  Tailscale kurulum rehberi, IP sorar, bağlantıyı kurar ve test eder
  go run ./server-up guide    Sadece Cloudflare bağlantı açıklamasını gösterir`)
}
