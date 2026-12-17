package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"

	linuxcompat "athena/backend/linux"
	wincompat "athena/backend/windows"
)

type Platform struct {
	OS          string          `json:"os"`
	Arch        string          `json:"arch"`
	Label       string          `json:"label"`
	Shell       string          `json:"shell"`
	Desktop     string          `json:"desktop"`
	GoVersion   string          `json:"go_version"`
	Caps        map[string]bool `json:"caps"`
	Unsupported []string        `json:"unsupported"`
	Notes       []string        `json:"notes"`
}

var (
	platformOnce sync.Once
	platformInfo Platform
)

func platformLabel(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return goos
	}
}

func linuxDesktop() string {
	for _, k := range []string{"XDG_CURRENT_DESKTOP", "DESKTOP_SESSION"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	if strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != "" {
		return "Wayland"
	}
	if strings.TrimSpace(os.Getenv("DISPLAY")) != "" {
		return "X11"
	}
	return ""
}

func darwinCaps() map[string]bool {
	return map[string]bool{
		"open_url": true, "open_app": true, "list_apps": true,
		"run_command": true, "open_file": true,
		"get_clipboard": true, "set_clipboard": true,
		"send_notification": true, "get_volume": true, "set_volume": true,
		"lock_screen": true, "take_screenshot": true, "set_dark_mode": true,
		"get_frontmost_app": true, "get_processes": true,
		"get_system_info": true, "get_uptime": true,
	}
}

func InitPlatform(log *slog.Logger) Platform {
	platformOnce.Do(func() {
		goos := runtime.GOOS
		p := Platform{
			OS:        goos,
			Arch:      runtime.GOARCH,
			Label:     platformLabel(goos),
			GoVersion: runtime.Version(),
			Caps:      map[string]bool{},
		}
		switch goos {
		case "windows":
			p.Shell = "cmd /C"
			p.Caps = wincompat.Capabilities()
			p.Notes = wincompat.MissingNotes()
		case "linux":
			p.Shell = "sh -c"
			p.Desktop = linuxDesktop()
			p.Caps = linuxcompat.Capabilities()
			p.Notes = linuxcompat.MissingNotes()
		default:
			p.Shell = "sh -c"
			p.Caps = darwinCaps()
		}
		for tool, ok := range p.Caps {
			if !ok {
				p.Unsupported = append(p.Unsupported, tool)
			}
		}
		sort.Strings(p.Unsupported)
		platformInfo = p
		if log != nil {
			log.Info("platform detected",
				"os", p.OS,
				"arch", p.Arch,
				"shell", p.Shell,
				"desktop", p.Desktop,
				"unsupported", strings.Join(p.Unsupported, ","),
			)
			for _, n := range p.Notes {
				log.Warn("platform missing dependency", "note", n)
			}
		}
	})
	return platformInfo
}

func CurrentPlatform() Platform {
	if platformInfo.OS == "" {
		return InitPlatform(nil)
	}
	return platformInfo
}

func SupportsTool(name string) bool {
	p := CurrentPlatform()
	ok, known := p.Caps[name]
	if !known {
		return true
	}
	return ok
}

func UnsupportedTools() []string {
	return CurrentPlatform().Unsupported
}

func PlatformInfo() Platform {
	return CurrentPlatform()
}

func ShellExec(ctx context.Context, cmdStr string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		cmd := exec.CommandContext(ctx, "cmd")
		wincompat.HideWindow(cmd)
		wincompat.SetCmdLine(cmd, `cmd /C chcp 65001 >nul & `+cmdStr)
		return cmd
	}
	return exec.CommandContext(ctx, "sh", "-c", cmdStr)
}

func pythonBinaries() []string {
	if runtime.GOOS == "windows" {
		return []string{"python3", "python", "py"}
	}
	return []string{"python3", "python"}
}

func pipBinaries() []string {
	if runtime.GOOS == "windows" {
		return []string{"pip3", "pip", "py"}
	}
	return []string{"pip3", "pip"}
}

func pythonArgs(py string, args ...string) []string {
	if py == "py" {
		return append([]string{"-3"}, args...)
	}
	return args
}

func (a *Agent) platformBlock() string {
	p := CurrentPlatform()
	var b strings.Builder
	fmt.Fprintf(&b, "CALISTIGI SISTEM: %s (%s/%s), komut kabugu %s", p.Label, p.OS, p.Arch, p.Shell)
	if p.Desktop != "" {
		fmt.Fprintf(&b, ", masaustu %s", p.Desktop)
	}
	b.WriteString(". ")
	if len(p.Unsupported) > 0 {
		b.WriteString("Bu sistemde su araclar calismaz, bunlari cagirma ve kullanici isterse kisa nedenini soyle: " + strings.Join(p.Unsupported, ", ") + ". ")
	}
	switch p.OS {
	case "windows":
		b.WriteString("Komutlar cmd /C ile calisir, dosya yollari ters taksim kullanir, uygulama acmak icin open_app kullan.")
	case "linux":
		b.WriteString("Komutlar sh -c ile calisir, uygulama acmak icin open_app kullan, .desktop Exec satirindaki program calistirilir.")
	default:
		b.WriteString("Komutlar sh -c ile calisir, uygulama acmak icin open_app, site acmak icin open_url kullan.")
	}
	return b.String()
}
