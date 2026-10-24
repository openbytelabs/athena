//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	wincompat "athena/backend/windows"

	webview "github.com/jchv/go-webview2"
	webviewloader "github.com/jchv/go-webview2/webviewloader"
)

const webviewBootstrapperURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124702"

func RunGUI(url string) error {
	if ver, verr := webviewloader.GetInstalledVersion(); verr != nil || ver == "" {
		if err := installWebView2(); err != nil {
			return err
		}
	}
	w := guiWindow(url)
	if w == nil {
		if err := installWebView2(); err != nil {
			return err
		}
		w = guiWindow(url)
	}
	if w == nil {
		return errors.New("webview2 penceresi olusturulamadi")
	}
	w.Run()
	return nil
}

func guiWindow(url string) webview.WebView {
	w := webview.NewWithOptions(webview.WebViewOptions{
		Debug:    false,
		DataPath: filepath.Join(dataDir(), "webview2"),
		WindowOptions: webview.WindowOptions{
			Title:  "Athena",
			Width:  1280,
			Height: 860,
			Center: true,
		},
	})
	if w == nil {
		return nil
	}
	w.SetSize(900, 600, webview.HintMin)
	w.Navigate(url)
	return w
}

func installWebView2() error {
	tmp, err := os.CreateTemp("", "athena-webview2-*.exe")
	if err != nil {
		return err
	}
	setup := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(setup)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := downloadFile(ctx, webviewBootstrapperURL, setup, 32<<20); err != nil {
		return err
	}
	cmd := exec.Command("cmd", "/C", "start", "/Wait", `""`, setup, "/install", "/silent", "/norestart")
	wincompat.HideWindow(cmd)
	return cmd.Run()
}
