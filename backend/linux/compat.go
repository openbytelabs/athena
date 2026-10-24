package linux

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func Shell() (string, []string) {
	return "sh", []string{"-c"}
}

func OpenCmd(target string) *exec.Cmd {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		return exec.Command("xdg-open", target)
	}
	return exec.Command("gio", "open", target)
}

func AppDirs() []string {
	dirs := []string{
		"/usr/share/applications",
		"/usr/local/share/applications",
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		dirs = append(dirs, filepath.Join(h, ".local", "share", "applications"))
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")); xdg != "" {
		for _, d := range strings.Split(xdg, ":") {
			d = strings.TrimSpace(d)
			if d != "" {
				dirs = append(dirs, filepath.Join(d, "applications"))
			}
		}
	}
	return dirs
}

type DesktopApp struct {
	ID   string
	Name string
	Exec string
}

func ParseDesktopFile(path string) (DesktopApp, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return DesktopApp{}, false
	}
	var app DesktopApp
	app.ID = strings.TrimSuffix(filepath.Base(path), ".desktop")
	section := ""
	hidden := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		if section != "[Desktop Entry]" {
			continue
		}
		if strings.HasPrefix(line, "Name=") && app.Name == "" {
			app.Name = strings.TrimSpace(strings.TrimPrefix(line, "Name="))
		}
		if strings.HasPrefix(line, "Exec=") && app.Exec == "" {
			app.Exec = strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
		}
		if line == "NoDisplay=true" || line == "Hidden=true" {
			hidden = true
		}
	}
	if hidden || app.Name == "" {
		return DesktopApp{}, false
	}
	return app, true
}

func ListApps() []DesktopApp {
	seen := map[string]bool{}
	var out []DesktopApp
	for _, dir := range AppDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			app, ok := ParseDesktopFile(filepath.Join(dir, e.Name()))
			if !ok || seen[app.Name] {
				continue
			}
			seen[app.Name] = true
			out = append(out, app)
			if len(out) >= 500 {
				return out
			}
		}
	}
	return out
}

func FindAppExec(name string) (DesktopApp, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	var best DesktopApp
	bestScore := 0
	for _, app := range ListApps() {
		n := strings.ToLower(app.Name)
		score := 0
		switch {
		case n == want:
			score = 4
		case strings.HasPrefix(n, want):
			score = 3
		case strings.Contains(n, want):
			score = 2
		}
		if score > bestScore && app.Exec != "" {
			bestScore = score
			best = app
		}
	}
	return best, bestScore > 0
}

func CleanExec(raw string) string {
	fields := strings.Fields(raw)
	kept := fields[:0]
	for _, f := range fields {
		if strings.HasPrefix(f, "%") {
			continue
		}
		kept = append(kept, f)
	}
	return strings.Join(kept, " ")
}

func HasBinary(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func ClipboardReadCmd() *exec.Cmd {
	if HasBinary("wl-paste") != "" {
		return exec.Command("wl-paste", "--no-newline")
	}
	if HasBinary("xclip") != "" {
		return exec.Command("xclip", "-o", "-selection", "clipboard")
	}
	return exec.Command("xsel", "--clipboard", "--output")
}

func ClipboardWriteCmd() *exec.Cmd {
	if HasBinary("wl-copy") != "" {
		return exec.Command("wl-copy")
	}
	if HasBinary("xclip") != "" {
		return exec.Command("xclip", "-i", "-selection", "clipboard")
	}
	return exec.Command("xsel", "--clipboard", "--input")
}

func VolumeGetCmd() *exec.Cmd {
	if HasBinary("pactl") != "" {
		return exec.Command("sh", "-c", "pactl get-sink-volume @DEFAULT_SINK@ 2>/dev/null | grep -o '[0-9]*%' | head -1")
	}
	return exec.Command("sh", "-c", "amixer get Master 2>/dev/null | grep -o '\\[[0-9]*%\\]' | head -1 | tr -d '[]%'")
}

func VolumeSetCmd(level int) *exec.Cmd {
	v := level
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	if HasBinary("pactl") != "" {
		return exec.Command("pactl", "set-sink-volume", "@DEFAULT_SINK@", itoa(v)+"%")
	}
	return exec.Command("amixer", "set", "Master", itoa(v)+"%")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func LockCmd() *exec.Cmd {
	return exec.Command("sh", "-c", "loginctl lock-session 2>/dev/null || gnome-screensaver-command -l 2>/dev/null || dm-tool lock 2>/dev/null || xdg-screensaver lock 2>/dev/null || swaylock 2>/dev/null || true")
}

func ScreenshotCmd(path string) *exec.Cmd {
	script := "gnome-screenshot -f " + path + " 2>/dev/null || grim " + path + " 2>/dev/null || scrot " + path + " 2>/dev/null || import -window root " + path
	return exec.Command("sh", "-c", script)
}

func NotifyCmd(title, body string) *exec.Cmd {
	return exec.Command("notify-send", title, body)
}

func DarkModeCmd(mode string) *exec.Cmd {
	if mode == "dark" {
		return exec.Command("sh", "-c", "gsettings set org.gnome.desktop.interface color-scheme 'prefer-dark' 2>/dev/null || gsettings set org.gnome.desktop.interface gtk-theme 'Adwaita-dark' 2>/dev/null || true")
	}
	return exec.Command("sh", "-c", "gsettings set org.gnome.desktop.interface color-scheme 'default' 2>/dev/null || gsettings set org.gnome.desktop.interface gtk-theme 'Adwaita' 2>/dev/null || true")
}

func FrontmostCmd() *exec.Cmd {
	return exec.Command("sh", "-c", "xdotool getactivewindow getwindowname 2>/dev/null || (xprop -id $(xdotool getactivewindow 2>/dev/null) WM_NAME 2>/dev/null | cut -d '\"' -f 2)")
}

func BatteryCmd() *exec.Cmd {
	return exec.Command("sh", "-c", "upower -i $(upower -e 2>/dev/null | grep BAT | head -1) 2>/dev/null || acpi -b 2>/dev/null || true")
}

func Capabilities() map[string]bool {
	return map[string]bool{
		"open_url":          true,
		"open_app":          true,
		"list_apps":         true,
		"run_command":       true,
		"open_file":         true,
		"get_clipboard":     HasBinary("xclip", "xsel", "wl-paste") != "",
		"set_clipboard":     HasBinary("xclip", "xsel", "wl-copy") != "",
		"send_notification": HasBinary("notify-send") != "",
		"get_volume":        HasBinary("amixer", "pactl") != "",
		"set_volume":        HasBinary("amixer", "pactl") != "",
		"lock_screen":       true,
		"take_screenshot":   HasBinary("gnome-screenshot", "grim", "scrot", "import") != "",
		"set_dark_mode":     HasBinary("gsettings") != "",
		"get_frontmost_app": HasBinary("xdotool", "xprop") != "",
		"get_processes":     true,
		"get_system_info":   true,
		"get_uptime":        true,
	}
}

func MissingNotes() []string {
	var notes []string
	caps := Capabilities()
	if !caps["get_clipboard"] {
		notes = append(notes, "pano icin xclip, xsel ya da wl-clipboard kur")
	}
	if !caps["send_notification"] {
		notes = append(notes, "bildirim icin libnotify-bin kur (notify-send)")
	}
	if !caps["get_volume"] {
		notes = append(notes, "ses icin alsa-utils ya da pulseaudio-utils kur")
	}
	if !caps["take_screenshot"] {
		notes = append(notes, "ekran goruntusu icin gnome-screenshot, grim ya da scrot kur")
	}
	if !caps["get_frontmost_app"] {
		notes = append(notes, "ondeki uygulama icin xdotool kur")
	}
	return notes
}
