package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The desktop side of the audio bridge. Both directions are optional and are
// only opened while the user has explicitly enabled them in desktop settings.
// Audio is 16 kHz mono signed 16-bit little-endian PCM.

type audioBridge struct {
	mu       sync.Mutex
	player   *exec.Cmd
	playerIn io.WriteCloser
	lastErr  time.Time
}

var desktopAudio = &audioBridge{}

func audioBinary(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	candidate := name
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(candidate), ".exe") {
		candidate += ".exe"
	}
	paths := []string{
		"/opt/homebrew/bin/" + candidate,
		"/usr/local/bin/" + candidate,
		"/usr/bin/" + candidate,
		`C:\ffmpeg\bin\` + candidate,
	}
	for _, path := range paths {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s bulunamadı", name)
}

func (a *audioBridge) ensurePlayer() error {
	a.mu.Lock()
	if a.player != nil {
		a.mu.Unlock()
		return nil
	}
	a.mu.Unlock()
	bin, err := audioBinary("ffplay")
	if err != nil {
		return fmt.Errorf("ffplay bulunamadı; telefon sesi oynatılamıyor")
	}
	cmd := exec.Command(bin,
		"-nodisp", "-autoexit", "-loglevel", "quiet", "-fflags", "nobuffer",
		"-f", "s16le", "-ar", "16000", "-ac", "1", "-i", "pipe:0")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	a.mu.Lock()
	a.player = cmd
	a.playerIn = in
	a.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		a.mu.Lock()
		if a.player == cmd {
			a.player = nil
			a.playerIn = nil
		}
		a.mu.Unlock()
	}()
	return nil
}

func (a *audioBridge) stopPlayer() {
	a.mu.Lock()
	cmd := a.player
	in := a.playerIn
	a.player = nil
	a.playerIn = nil
	a.mu.Unlock()
	if in != nil {
		_ = in.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (a *audioBridge) writePCM(data []byte) {
	if len(data) == 0 {
		return
	}
	a.mu.Lock()
	in := a.playerIn
	a.mu.Unlock()
	if in == nil {
		return
	}
	if _, err := in.Write(data); err != nil {
		a.stopPlayer()
	}
}

func (a *audioBridge) warn(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.lastErr) < 20*time.Second {
		return
	}
	a.lastErr = time.Now()
	slog.Warn("remote audio", "error", err)
}

func (r *remoteRuntime) micLoop(ctx context.Context) {
	var cancel context.CancelFunc
	lastListening := false
	defer func() {
		if cancel != nil {
			cancel()
		}
	}()
	for {
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		allowed := r.micAllowed
		r.mu.Unlock()
		_, _, paired := r.session()
		listening := lastListening
		if allowed && paired {
			if value, ok := r.audioListenerListening(ctx); ok {
				listening = value
				lastListening = value
			}
		}
		if allowed && paired && listening {
			if cancel == nil {
				mctx, c := context.WithCancel(ctx)
				cancel = c
				go r.captureMic(mctx)
			}
		} else if cancel != nil {
			cancel()
			cancel = nil
		}
		sleepContext(ctx, 800*time.Millisecond)
	}
}

func (r *remoteRuntime) audioListenerListening(ctx context.Context) (bool, bool) {
	token, _, paired := r.session()
	if token == "" || !paired {
		return false, false
	}
	out, err := r.get(ctx, "/api/agent/audio/listener", token, 8*time.Second)
	if err != nil {
		return false, false
	}
	if listening, ok := out["listening"].(bool); ok {
		return listening, true
	}
	return true, true
}

func micFailureSleep(ctx context.Context, failures int) {
	delay := time.Duration(failures) * 15 * time.Second
	if delay < 15*time.Second {
		delay = 15 * time.Second
	}
	if delay > 60*time.Second {
		delay = 60 * time.Second
	}
	sleepContext(ctx, delay)
}

func (r *remoteRuntime) captureMic(ctx context.Context) {
	failures := 0
	for ctx.Err() == nil {
		cmd, err := micCaptureCommand(ctx)
		if err != nil {
			r.setMicError(err.Error())
			desktopAudio.warn(err)
			failures++
			micFailureSleep(ctx, failures)
			continue
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			r.setMicError(err.Error())
			desktopAudio.warn(err)
			failures++
			micFailureSleep(ctx, failures)
			continue
		}
		if err := cmd.Start(); err != nil {
			r.setMicError(err.Error())
			desktopAudio.warn(err)
			failures++
			micFailureSleep(ctx, failures)
			continue
		}
		startedAt := time.Now()
		r.setMicError("")
		buf := make([]byte, 3200)
		for ctx.Err() == nil {
			n, readErr := io.ReadFull(stdout, buf)
			if n > 0 {
				chunk := base64.StdEncoding.EncodeToString(buf[:n])
				if err := r.pushMicChunk(ctx, chunk); err != nil {
					desktopAudio.warn(err)
					break
				}
			}
			if readErr != nil {
				break
			}
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		if ctx.Err() == nil {
			if time.Since(startedAt) < 10*time.Second {
				failures++
				micFailureSleep(ctx, failures)
			} else {
				failures = 0
				sleepContext(ctx, 2*time.Second)
			}
		}
	}
}

func micCaptureCommand(ctx context.Context) (*exec.Cmd, error) {
	bin, err := audioBinary("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("ffmpeg bulunamadı; bilgisayar mikrofonu okunamıyor")
	}
	args := []string{"-hide_banner", "-loglevel", "error"}
	switch runtime.GOOS {
	case "darwin":
		args = append(args, "-f", "avfoundation", "-i", ":0")
	case "windows":
		device, derr := windowsAudioDevice(ctx, bin)
		if derr != nil {
			return nil, derr
		}
		args = append(args, "-f", "dshow", "-i", "audio="+device)
	default:
		args = append(args, "-f", "pulse", "-i", "default")
	}
	args = append(args, "-ac", "1", "-ar", "16000", "-f", "s16le", "-")
	return exec.CommandContext(ctx, bin, args...), nil
}

func windowsAudioDevice(ctx context.Context, bin string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(cctx, bin,
		"-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy").CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "(audio)") {
			continue
		}
		start := strings.Index(line, "\"")
		end := strings.LastIndex(line, "\"")
		if start >= 0 && end > start {
			name := strings.TrimSpace(line[start+1 : end])
			if name != "" {
				return name, nil
			}
		}
	}
	return "", fmt.Errorf("Windows ses giriş aygıtı bulunamadı")
}
