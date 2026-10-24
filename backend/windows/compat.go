package windows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func Shell() (string, []string) {
	return "cmd", []string{"/C"}
}

func ShellCmd(raw string) *exec.Cmd {
	return quiet(exec.Command("cmd", "/C", raw))
}

func HasBinary(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func PowerShell() string {
	if p := HasBinary("powershell.exe", "powershell"); p != "" {
		return p
	}
	return "powershell"
}

func quiet(cmd *exec.Cmd) *exec.Cmd {
	HideWindow(cmd)
	return cmd
}

func StartCmd(args ...string) *exec.Cmd {
	full := append([]string{"/C", "start", `""`}, args...)
	return quiet(exec.Command("cmd", full...))
}

func StartMenuDirs() []string {
	var dirs []string
	if v := strings.TrimSpace(os.Getenv("ProgramData")); v != "" {
		dirs = append(dirs, filepath.Join(v, `Microsoft\Windows\Start Menu\Programs`))
	} else {
		dirs = append(dirs, `C:\ProgramData\Microsoft\Windows\Start Menu\Programs`)
	}
	if v := strings.TrimSpace(os.Getenv("APPDATA")); v != "" {
		dirs = append(dirs, filepath.Join(v, `Microsoft\Windows\Start Menu\Programs`))
	}
	return dirs
}

func ListApps() []string {
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[strings.ToLower(name)] {
			return
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(out) >= 500 {
			return
		}
		for _, e := range entries {
			if len(out) >= 500 {
				return
			}
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				walk(p)
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".lnk" || ext == ".url" {
				add(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
			}
		}
	}
	for _, d := range StartMenuDirs() {
		walk(d)
	}
	for _, exe := range []string{"notepad.exe", "calc.exe", "mspaint.exe", "cmd.exe", "powershell.exe", "explorer.exe", "msedge.exe", "chrome.exe", "firefox.exe", "winword.exe", "excel.exe", "spotify.exe", "code.exe", "vlc.exe", "discord.exe", "telegram.exe", "whatsapp.exe", "zoom.exe", "teams.exe"} {
		if _, err := exec.LookPath(exe); err == nil {
			add(strings.TrimSuffix(exe, ".exe"))
		}
	}
	return out
}

func FindApp(name string) (string, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return "", false
	}
	for _, app := range ListApps() {
		n := strings.ToLower(app)
		if n == want || strings.HasPrefix(n, want) || strings.Contains(n, want) {
			return app, true
		}
	}
	if _, err := exec.LookPath(want + ".exe"); err == nil {
		return want, true
	}
	return "", false
}

func ClipboardReadCmd() *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", "Get-Clipboard -Raw"))
}

func VolumeGetScript() string {
	return `Add-Type -TypeDefinition 'using System;using System.Runtime.InteropServices;public static class AV{[DllImport("winmm.dll")]public static extern int waveOutGetVolume(IntPtr h,out uint d);}' -ErrorAction SilentlyContinue; $v=0; [AV]::waveOutGetVolume([IntPtr]::Zero,[ref]$v)|Out-Null; [int](($v -band 0xffff)/655.35)`
}

func VolumeSetScript(level int) string {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	return `Add-Type -TypeDefinition 'using System;using System.Runtime.InteropServices;public static class AV{[DllImport("winmm.dll")]public static extern int waveOutSetVolume(IntPtr h,uint d);}' -ErrorAction SilentlyContinue; $s=[uint](` + itoa(level) + `*655.35); [AV]::waveOutSetVolume([IntPtr]::Zero,$s -bor ($s -shl 16))|Out-Null`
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

func VolumeGetCmd() *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", VolumeGetScript()))
}

func VolumeSetCmd(level int) *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", VolumeSetScript(level)))
}

func LockCmd() *exec.Cmd {
	return quiet(exec.Command("rundll32.exe", "user32.dll,LockWorkStation"))
}

func ScreenshotScript(path string) string {
	esc := strings.ReplaceAll(path, `'`, `''`)
	return `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $b=[Windows.Forms.Screen]::PrimaryScreen.Bounds; $bmp=New-Object Drawing.Bitmap($b.Width,$b.Height); $g=[Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[Drawing.Point]::Empty,$b.Size); $bmp.Save('` + esc + `'); $g.Dispose(); $bmp.Dispose()`
}

func ScreenshotCmd(path string) *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", ScreenshotScript(path)))
}

func NotifyScript(title, body string) string {
	t := strings.ReplaceAll(title, `'`, `''`)
	b := strings.ReplaceAll(body, `'`, `''`)
	return `(New-Object -ComObject WScript.Shell).Popup('` + b + `',5,'` + t + `',64)|Out-Null`
}

func NotifyCmd(title, body string) *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", NotifyScript(title, body)))
}

func DarkModeCmd(mode string) *exec.Cmd {
	val := "1"
	if mode == "dark" {
		val = "0"
	}
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	script := `reg add "` + key + `" /v AppsUseLightTheme /t REG_DWORD /d ` + val + ` /f | Out-Null; reg add "` + key + `" /v SystemUsesLightTheme /t REG_DWORD /d ` + val + ` /f`
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", script))
}

func FrontmostScript() string {
	return `Add-Type -TypeDefinition 'using System;using System.Text;using System.Runtime.InteropServices;public static class FG{[DllImport("user32.dll")]public static extern IntPtr GetForegroundWindow();[DllImport("user32.dll")]public static extern int GetWindowText(IntPtr h,StringBuilder t,int n);}' -ErrorAction SilentlyContinue; $h=[FG]::GetForegroundWindow(); $t=New-Object Text.StringBuilder(256); [FG]::GetWindowText($h,$t,256)|Out-Null; $t.ToString()`
}

func FrontmostCmd() *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", FrontmostScript()))
}

func BatteryCmd() *exec.Cmd {
	script := `$b=Get-CimInstance Win32_Battery -ErrorAction SilentlyContinue | Select-Object -First 1; if($b){$c=$b.BatteryStatus -ne 1; Write-Output ("pct="+$b.EstimatedChargeRemaining+";charging="+$c)} else { Write-Output "nobattery" }`
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", script))
}

func ProcessesCmd() *exec.Cmd {
	script := `Get-Process | Sort-Object CPU -Descending | Select-Object -First 10 | ForEach-Object { "pid="+$_.Id+" cpu="+[int]$_.CPU+" name="+$_.ProcessName }`
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", script))
}

func Capabilities() map[string]bool {
	return map[string]bool{
		"open_url":          true,
		"open_app":          true,
		"list_apps":         true,
		"run_command":       true,
		"open_file":         true,
		"get_clipboard":     true,
		"set_clipboard":     true,
		"send_notification": true,
		"get_volume":        true,
		"set_volume":        true,
		"lock_screen":       true,
		"take_screenshot":   true,
		"set_dark_mode":     true,
		"get_frontmost_app": true,
		"get_processes":     true,
		"get_system_info":   true,
		"get_uptime":        true,
	}
}

func MissingNotes() []string {
	return []string{}
}
