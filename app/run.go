package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			cmd = exec.Command("xdg-open", url)
		} else {
			cmd = exec.Command("gio", "open", url)
		}
	}
	return cmd.Start()
}

func cmdRun(args []string) int {
	root, code := mustRoot()
	if code != 0 {
		return code
	}
	_ = args
	backend := exec.Command("go", "run", "./backend/src")
	backend.Dir = filepath.Join(root, "backend", "src")
	backend.Stdout = os.Stdout
	backend.Stderr = os.Stderr
	backend.Env = os.Environ()
	frontend := exec.Command("npm", "run", "dev", "--prefix", "frontend")
	frontend.Dir = root
	frontend.Stdout = os.Stdout
	frontend.Stderr = os.Stderr
	frontend.Env = os.Environ()
	if err := backend.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "backend baslatilamadi: "+err.Error())
		return 1
	}
	fmt.Println("backend baslatildi")
	time.Sleep(2 * time.Second)
	if err := frontend.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "frontend baslatilamadi: "+err.Error())
		_ = backend.Process.Kill()
		return 1
	}
	fmt.Println("frontend baslatildi: http://127.0.0.1:5173")
	go func() {
		time.Sleep(4 * time.Second)
		_ = openBrowser("http://127.0.0.1:5173/")
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Println("kapatiliyor")
	_ = frontend.Process.Kill()
	_ = backend.Process.Kill()
	_, _ = frontend.Process.Wait()
	_, _ = backend.Process.Wait()
	return 0
}
