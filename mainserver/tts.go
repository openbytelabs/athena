package main

import (
	"bufio"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pocketTTSWorker = `
import json
import os
import sys
import wave

def emit(value):
    sys.stdout.write(json.dumps(value, ensure_ascii=False) + "\n")
    sys.stdout.flush()

def main():
    voice = os.environ.get("ATHENA_TTS_VOICE", "male_2")
    try:
        from pocket_tts_turkish import TurkishTTS, save_wav
    except Exception as exc:
        emit({"ok": False, "error": "pocket-tts-turkish yuklenemedi: " + str(exc)})
        return
    try:
        tts = TurkishTTS.from_pretrained(device="cpu")
    except Exception as exc:
        emit({"ok": False, "error": "model yuklenemedi: " + str(exc)})
        return
    emit({"ready": True, "sample_rate": tts.sample_rate, "voices": tts.voices})
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
            text = str(req.get("text", "")).strip()
            out = str(req.get("out", "")).strip()
            if not text or not out:
                raise ValueError("text and out are required")
            chosen = str(req.get("voice") or voice).strip() or voice
            if chosen not in tts.voices:
                chosen = voice if voice in tts.voices else tts.default_voice
            emotion = req.get("emotion") or None
            audio = tts.generate(text, voice=chosen, emotion=emotion)
            save_wav(out, audio, tts.sample_rate)
            emit({"ok": True, "out": out, "voice": chosen, "sample_rate": tts.sample_rate})
        except Exception as exc:
            emit({"ok": False, "error": str(exc)})

main()
`

const ttsMaxChars = 2000

type ttsRequest struct {
	Text    string `json:"text"`
	Voice   string `json:"voice"`
	Emotion string `json:"emotion"`
}

type ttsCacheEntry struct {
	key  string
	data []byte
}

type ttsService struct {
	cfg      *Config
	log      *slog.Logger
	mu       sync.Mutex
	cmd      *exec.Cmd
	stdin    *bufio.Writer
	stdout   *bufio.Reader
	ready    bool
	brokenAt time.Time
	loadMu   sync.Mutex
	cache    map[string][]byte
	order    *list.List
	bytes    int
}

func newTTSService(cfg *Config, log *slog.Logger) *ttsService {
	return &ttsService{
		cfg:   cfg,
		log:   log,
		cache: map[string][]byte{},
		order: list.New(),
	}
}

func (t *ttsService) enabled() bool {
	return t != nil && t.cfg != nil && t.cfg.TTSEnabled
}

func (t *ttsService) warm() {
	if !t.enabled() {
		return
	}
	go func() {
		if err := t.ensureWorker(); err != nil {
			t.log.Warn("tts warmup failed", "err", err)
			return
		}
		t.log.Info("tts ready", "model", t.cfg.TTSModel, "voice", t.cfg.TTSVoice)
	}()
}

func (t *ttsService) ensureWorker() error {
	if !t.enabled() {
		return errors.New("tts disabled")
	}
	t.loadMu.Lock()
	defer t.loadMu.Unlock()
	t.mu.Lock()
	if t.ready && t.cmd != nil {
		t.mu.Unlock()
		return nil
	}
	if !t.brokenAt.IsZero() && time.Since(t.brokenAt) < 30*time.Second {
		t.mu.Unlock()
		return errors.New("tts worker failed")
	}
	t.mu.Unlock()
	script := filepath.Join(t.cfg.DataDir, "pocket-tts-worker.py")
	if err := os.MkdirAll(t.cfg.DataDir, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(script, []byte(pocketTTSWorker), 0600); err != nil {
		return err
	}
	python := strings.TrimSpace(t.cfg.TTSPython)
	if python == "" {
		python = "python3"
	}
	cmd := exec.Command(python, script)
	cmd.Env = append(os.Environ(),
		"HF_HOME="+filepath.Join(t.cfg.DataDir, "pocket-tts"),
		"HF_HUB_CACHE="+filepath.Join(t.cfg.DataDir, "pocket-tts", "hub"),
		"ATHENA_TTS_VOICE="+t.cfg.TTSVoice,
		"PYTHONUNBUFFERED=1",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(stdout, 1<<20)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		t.markBroken()
		return fmt.Errorf("tts worker baslatilamadi: %w", err)
	}
	var hello struct {
		Ready      bool     `json:"ready"`
		OK         bool     `json:"ok"`
		Error      string   `json:"error"`
		SampleRate int      `json:"sample_rate"`
		Voices     []string `json:"voices"`
	}
	if err := json.Unmarshal([]byte(line), &hello); err != nil {
		_ = cmd.Process.Kill()
		t.markBroken()
		return fmt.Errorf("tts worker yaniti okunamadi: %w", err)
	}
	if !hello.Ready {
		_ = cmd.Process.Kill()
		t.markBroken()
		if hello.Error == "" {
			hello.Error = "model hazir degil"
		}
		return errors.New(hello.Error)
	}
	t.mu.Lock()
	t.cmd = cmd
	t.stdin = bufio.NewWriterSize(stdin, 1<<16)
	t.stdout = reader
	t.ready = true
	t.brokenAt = time.Time{}
	t.mu.Unlock()
	t.log.Info("pocket tts worker started", "sample_rate", hello.SampleRate, "voices", strings.Join(hello.Voices, ","))
	go func() {
		_ = cmd.Wait()
		t.mu.Lock()
		if t.cmd == cmd {
			t.ready = false
			t.cmd = nil
			t.stdin = nil
			t.stdout = nil
		}
		t.mu.Unlock()
	}()
	return nil
}

func (t *ttsService) synthesize(text, voice, emotion string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("text required")
	}
	if len([]rune(text)) > ttsMaxChars {
		text = string([]rune(text)[:ttsMaxChars])
	}
	voice = cleanText(voice, 40)
	if voice == "" {
		voice = t.cfg.TTSVoice
	}
	emotion = cleanText(emotion, 20)
	key := t.cacheKey(text, voice, emotion)
	if data := t.cacheGet(key); data != nil {
		return data, nil
	}
	if err := t.ensureWorker(); err != nil {
		return nil, err
	}
	out := filepath.Join(t.cfg.DataDir, "tts-out-"+hex.EncodeToString([]byte(key))[:20]+".wav")
	payload, _ := json.Marshal(map[string]any{"text": text, "voice": voice, "emotion": emotion, "out": out})
	t.mu.Lock()
	if !t.ready || t.stdin == nil || t.stdout == nil {
		t.mu.Unlock()
		return nil, errors.New("tts worker not ready")
	}
	if _, err := t.stdin.Write(append(payload, '\n')); err != nil {
		t.mu.Unlock()
		t.resetWorker()
		return nil, err
	}
	if err := t.stdin.Flush(); err != nil {
		t.mu.Unlock()
		t.resetWorker()
		return nil, err
	}
	line, err := t.stdout.ReadString('\n')
	t.mu.Unlock()
	if err != nil {
		t.resetWorker()
		return nil, err
	}
	var reply struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Out   string `json:"out"`
	}
	if err := json.Unmarshal([]byte(line), &reply); err != nil {
		return nil, err
	}
	if !reply.OK {
		if reply.Error == "" {
			reply.Error = "tts failed"
		}
		return nil, errors.New(reply.Error)
	}
	data, err := os.ReadFile(out)
	_ = os.Remove(out)
	if err != nil {
		return nil, err
	}
	t.cachePut(key, data)
	return data, nil
}

func (t *ttsService) markBroken() {
	t.mu.Lock()
	t.brokenAt = time.Now()
	t.mu.Unlock()
}

func (t *ttsService) resetWorker() {
	t.mu.Lock()
	cmd := t.cmd
	t.ready = false
	t.brokenAt = time.Now()
	t.cmd = nil
	t.stdin = nil
	t.stdout = nil
	t.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (t *ttsService) cacheKey(text, voice, emotion string) string {
	sum := sha256.Sum256([]byte(voice + "\x00" + emotion + "\x00" + text))
	return hex.EncodeToString(sum[:])
}

func (t *ttsService) cacheGet(key string) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	data, ok := t.cache[key]
	if !ok {
		return nil
	}
	for e := t.order.Front(); e != nil; e = e.Next() {
		if e.Value.(*ttsCacheEntry).key == key {
			t.order.MoveToFront(e)
			break
		}
	}
	return data
}

func (t *ttsService) cachePut(key string, data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(data) == 0 {
		return
	}
	if old, ok := t.cache[key]; ok {
		t.bytes -= len(old)
		delete(t.cache, key)
	}
	entry := &ttsCacheEntry{key: key, data: data}
	t.cache[key] = data
	t.order.PushFront(entry)
	t.bytes += len(data)
	for t.order.Len() > 40 || t.bytes > 64<<20 {
		back := t.order.Back()
		if back == nil {
			break
		}
		item := back.Value.(*ttsCacheEntry)
		t.order.Remove(back)
		if old, ok := t.cache[item.key]; ok {
			t.bytes -= len(old)
			delete(t.cache, item.key)
		}
	}
}

func (a *App) handleTTS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if _, ok := a.auth.RequireClient(w, r); !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("tts|"+user.ID, 120); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "tts rate limit exceeded")
		return
	}
	var req ttsRequest
	if !decodeJSON(w, r, 32<<10, &req, true) {
		return
	}
	if !a.tts.enabled() {
		writeErr(w, http.StatusServiceUnavailable, "tts disabled")
		return
	}
	data, err := a.tts.synthesize(req.Text, req.Voice, req.Emotion)
	if err != nil {
		a.log.Error("tts failed", "err", err)
		writeErr(w, http.StatusServiceUnavailable, "tts failed")
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(data)
}
