package windows

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type Frame struct {
	Data             []byte
	MIME             string
	ScreenW, ScreenH int
	FrameW, FrameH   int
}

func resizeRGBA(src *image.RGBA, width int) *image.RGBA {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if width <= 0 || width >= sw || sh == 0 {
		return src
	}
	minX, minY := bounds.Min.X, bounds.Min.Y
	dh := max((sh*width+sw/2)/sw, 1)
	dst := image.NewRGBA(image.Rect(0, 0, width, dh))
	for dy := 0; dy < dh; dy++ {
		y0, y1 := dy*sh/dh, max((dy+1)*sh/dh, dy*sh/dh+1)
		n := uint32(y1 - y0)
		for dx := 0; dx < width; dx++ {
			x0, x1 := dx*sw/width, max((dx+1)*sw/width, dx*sw/width+1)
			var r, g, b uint32
			for y := y0; y < y1; y++ {
				start := src.PixOffset(minX+x0, minY+y)
				for i := start; i < start+(x1-x0)*4; i += 4 {
					r, g, b = r+uint32(src.Pix[i]), g+uint32(src.Pix[i+1]), b+uint32(src.Pix[i+2])
				}
			}
			count := n * uint32(x1-x0)
			o := dst.PixOffset(dx, dy)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(r/count), uint8(g/count), uint8(b/count), 255
		}
	}
	return dst
}

func newFrame(img *image.RGBA, width, quality int, format string) (Frame, error) {
	if quality < 1 {
		quality = 75
	} else if quality > 100 {
		quality = 100
	}
	out := resizeRGBA(img, width)
	var buf bytes.Buffer
	f := Frame{MIME: "image/jpeg", ScreenW: img.Bounds().Dx(), ScreenH: img.Bounds().Dy(), FrameW: out.Bounds().Dx(), FrameH: out.Bounds().Dy()}
	var err error
	if format == "png" {
		f.MIME = "image/png"
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, out)
	} else {
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: quality})
	}
	f.Data = buf.Bytes()
	return f, err
}

const (
	vkTab, vkReturn                   = 0x09, 0x0D
	vkShift, vkControl, vkMenu, vkWin = 0x10, 0x11, 0x12, 0x5B
)

var namedKeys = map[string]uint16{
	"enter": 0x0D, "return": 0x0D, "tab": 0x09, "escape": 0x1B, "esc": 0x1B,
	"backspace": 0x08, "delete": 0x2E, "forwarddelete": 0x2E, "space": 0x20, "insert": 0x2D,
	"pageup": 0x21, "pagedown": 0x22, "end": 0x23, "home": 0x24,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
}

type keybdInput struct {
	Vk, Scan  uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type keyInput struct {
	Type uint32
	Ki   keybdInput
	_    [8]byte
}

func isExtendedKey(vk uint16) bool {
	return vk >= 0x21 && vk <= 0x28 || vk == 0x2D || vk == 0x2E || vk == vkWin
}

func parseKeySpec(key string, modifiers []string) (mods []uint16, vk uint16, char rune, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, 0, 0, fmt.Errorf("tuş gerekli")
	}
	lower := strings.ToLower(key)
	var cmd, ctrl, alt, shift, win bool
	for _, m := range modifiers {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "cmd", "command":
			cmd = true
		case "ctrl", "control":
			ctrl = true
		case "alt", "option", "opt":
			alt = true
		case "shift":
			shift = true
		case "meta", "win", "windows", "super":
			win = true
		case "":
		default:
			return nil, 0, 0, fmt.Errorf("geçersiz tuş birleşimi")
		}
	}
	if cmd {
		switch {
		case lower == "tab":
			alt = true
		case lower == "space" && !ctrl && !alt && !shift && !win:
			win, key, lower = true, "s", "s"
		default:
			ctrl = true
		}
	}
	runes := []rune(key)
	fn := 0
	isFKey := false
	if len(lower) > 1 && lower[0] == 'f' {
		if n, convErr := strconv.Atoi(lower[1:]); convErr == nil && n >= 1 && n <= 12 {
			fn, isFKey = n, true
		}
	}
	switch {
	case namedKeys[lower] != 0:
		vk = namedKeys[lower]
	case isFKey:
		vk = uint16(0x70 + fn - 1)
	case len(runes) != 1:
		return nil, 0, 0, fmt.Errorf("bilinmeyen tuş")
	case runes[0] >= 'a' && runes[0] <= 'z':
		vk = uint16(runes[0] - 'a' + 'A')
	case runes[0] >= 'A' && runes[0] <= 'Z':
		vk, shift = uint16(runes[0]), true
	case runes[0] >= '0' && runes[0] <= '9':
		vk = uint16(runes[0])
	default:
		char = runes[0]
	}
	for _, m := range []struct {
		on bool
		vk uint16
	}{{ctrl, vkControl}, {alt, vkMenu}, {shift, vkShift}, {win, vkWin}} {
		if m.on {
			mods = append(mods, m.vk)
		}
	}
	return mods, vk, char, nil
}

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
	script := `$t=Get-Clipboard -Raw; if($t){$b=[Text.Encoding]::UTF8.GetBytes([string]$t); $o=[Console]::OpenStandardOutput(); $o.Write($b,0,$b.Length); $o.Flush()}`
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", script))
}

func ClipboardWriteScript() string {
	return `$s=[Console]::OpenStandardInput(); $m=New-Object IO.MemoryStream; $s.CopyTo($m); Set-Clipboard -Value ([Text.Encoding]::UTF8.GetString($m.ToArray()))`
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
	return `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $b=[Windows.Forms.Screen]::PrimaryScreen.Bounds; $bmp=New-Object Drawing.Bitmap($b.Width,$b.Height); $g=[Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen($b.Location,[Drawing.Point]::Empty,$b.Size); try { $c=[Windows.Forms.Cursor]::Current; $p=[Windows.Forms.Cursor]::Position; $hot=$c.HotSpot; $sz=$c.Size; $rect=[Drawing.Rectangle]::new([int]($p.X-$b.X-$hot.X),[int]($p.Y-$b.Y-$hot.Y),[int]$sz.Width,[int]$sz.Height); $c.Draw($g,$rect) } catch {}; $bmp.Save('` + esc + `'); $g.Dispose(); $bmp.Dispose()`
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
	return `Add-Type -TypeDefinition 'using System;using System.Text;using System.Runtime.InteropServices;public static class FG{[DllImport("user32.dll")]public static extern IntPtr GetForegroundWindow();[DllImport("user32.dll")]public static extern int GetWindowText(IntPtr h,StringBuilder t,int n);}' -ErrorAction SilentlyContinue; $h=[FG]::GetForegroundWindow(); $t=New-Object Text.StringBuilder(256); [FG]::GetWindowText($h,$t,256)|Out-Null; $b=[Text.Encoding]::UTF8.GetBytes($t.ToString()); $o=[Console]::OpenStandardOutput(); $o.Write($b,0,$b.Length); $o.Flush()`
}

func FrontmostCmd() *exec.Cmd {
	return quiet(exec.Command(PowerShell(), "-NoProfile", "-Command", FrontmostScript()))
}

func mediaScriptIntro() string {
	return `$ErrorActionPreference='Stop'; $OutputEncoding=New-Object System.Text.UTF8Encoding $false; try{[Console]::OutputEncoding=[System.Text.Encoding]::UTF8}catch{}; Add-Type -AssemblyName System.Runtime.WindowsRuntime|Out-Null; $asTask=([System.WindowsRuntimeSystemExtensions].GetMethods()|Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -like 'IAsyncOperation*' -and $_.GetGenericArguments().Count -eq 1 })[0]; function Await($op,$type){$task=$asTask.MakeGenericMethod($type).Invoke($null,@($op)); return $task.GetAwaiter().GetResult()}; $managerType=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]; $mgr=Await ($managerType::RequestAsync()) $managerType; if(-not $mgr){exit 0}; $session=$null; foreach($s in $mgr.GetSessions()){if($s.SourceAppUserModelId -match 'spotify'){$session=$s;break}}; if(-not $session){$session=$mgr.GetCurrentSession()}; if(-not $session){exit 0}; `
}

func mediaScriptState() string {
	return `$propsType=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties,Windows.Media.Control,ContentType=WindowsRuntime]; $props=$null; try{$props=Await ($session.TryGetMediaPropertiesAsync()) $propsType}catch{}; $play=$session.GetPlaybackInfo(); $source=$session.SourceAppUserModelId; if($source -match 'spotify'){$source='Spotify'}; $title=''; $artist=''; if($props){$title=$props.Title;$artist=$props.Artist}; $state='stopped'; if($play){$state=$play.PlaybackStatus.ToString()}; [Console]::Out.Write($title+[char]31+$artist+[char]31+$state+[char]31+$source)`
}

func MediaReadScript() string {
	return mediaScriptIntro() + mediaScriptState()
}

func MediaActionScript(action string) string {
	call := ""
	switch action {
	case "play":
		call = `Await ($session.TryPlayAsync()) ([bool])|Out-Null`
	case "pause":
		call = `Await ($session.TryPauseAsync()) ([bool])|Out-Null`
	case "play_pause":
		call = `Await ($session.TryTogglePlayPauseAsync()) ([bool])|Out-Null`
	case "next":
		call = `Await ($session.TrySkipNextAsync()) ([bool])|Out-Null`
	case "previous":
		call = `Await ($session.TrySkipPreviousAsync()) ([bool])|Out-Null`
	default:
		return MediaReadScript()
	}
	return mediaScriptIntro() + call + `; Start-Sleep -Milliseconds 250; ` + mediaScriptState()
}

func MediaReadCmd(ctx context.Context) *exec.Cmd {
	return quiet(exec.CommandContext(ctx, PowerShell(), "-NoProfile", "-Command", MediaReadScript()))
}

func MediaActionCmd(ctx context.Context, action string) *exec.Cmd {
	return quiet(exec.CommandContext(ctx, PowerShell(), "-NoProfile", "-Command", MediaActionScript(action)))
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
