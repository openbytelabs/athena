package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type KeyMeta struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Group   string `json:"group"`
	Secret  bool   `json:"secret"`
	Restart bool   `json:"restart"`
}

type KeyStatus struct {
	KeyMeta
	Configured bool   `json:"configured"`
	Preview    string `json:"preview"`
}

var ManagedKeys = []KeyMeta{
	{Name: "GROQ_API_KEY", Label: "Groq API anahtarı", Group: "Yapay Zeka", Secret: true},
	{Name: "GROQ_BASE_URL", Label: "Groq adresi", Group: "Yapay Zeka"},
	{Name: "ATHENA_CHAT_API_KEY", Label: "Sohbet API anahtarı", Group: "Yapay Zeka", Secret: true},
	{Name: "ATHENA_CHAT_BASE_URL", Label: "Sohbet adresi", Group: "Yapay Zeka"},
	{Name: "ATHENA_CHAT_MODEL", Label: "Sohbet modeli", Group: "Yapay Zeka"},
	{Name: "OPENCODE_API_KEY", Label: "OpenCode API anahtarı", Group: "Yapay Zeka", Secret: true},
	{Name: "OPENCODE_BASE_URL", Label: "OpenCode adresi", Group: "Yapay Zeka"},
	{Name: "OPENCODE_MODEL", Label: "OpenCode modeli", Group: "Yapay Zeka"},
	{Name: "ATHENA_ROUTER_MODEL", Label: "Yönlendirici model", Group: "Yapay Zeka"},
	{Name: "ATHENA_MODEL", Label: "Yedek model", Group: "Yapay Zeka"},
	{Name: "ATHENA_WHISPER_MODEL", Label: "Ses tanıma modeli", Group: "Ses"},
	{Name: "ATHENA_TTS_VOICE", Label: "Seslendirme sesi", Group: "Ses"},
	{Name: "ATHENA_STT_LANGUAGE", Label: "Konuşma dili", Group: "Ses"},
	{Name: "TELEGRAM_BOT_TOKEN", Label: "Telegram bot anahtarı", Group: "Mesajlaşma", Secret: true},
	{Name: "TELEGRAM_CHAT_ID", Label: "Telegram sohbet kimliği", Group: "Mesajlaşma", Secret: true},
	{Name: "SLACK_BOT_TOKEN", Label: "Slack bot anahtarı", Group: "Mesajlaşma", Secret: true},
	{Name: "SLACK_CHANNEL_ID", Label: "Slack kanal kimliği", Group: "Mesajlaşma", Secret: true},
	{Name: "DISCORD_WEBHOOK_URL", Label: "Discord bağlantısı", Group: "Mesajlaşma", Secret: true},
	{Name: "SYNAPIC_API_KEY", Label: "Arama API anahtarı", Group: "Mesajlaşma", Secret: true},
	{Name: "ATHENA_API_TOKEN", Label: "Erişim anahtarı", Group: "Sunucu", Secret: true},
	{Name: "ATHENA_ACCESS_MODE", Label: "Erişim modu", Group: "Erişim"},
	{Name: "ATHENA_ALLOWED_ORIGINS", Label: "İzinli adresler", Group: "Sunucu"},
	{Name: "ATHENA_PORT", Label: "Port", Group: "Sunucu", Restart: true},
	{Name: "ATHENA_BIND", Label: "Dinleme adresi", Group: "Sunucu", Restart: true},
	{Name: "ATHENA_HTTPS", Label: "Telefon protokolü", Group: "Sunucu", Restart: true},
	{Name: "ATHENA_HTTPS_PORT", Label: "HTTPS portu", Group: "Sunucu", Restart: true},
	{Name: "ATHENA_HTTPS_HOST", Label: "HTTPS makine adı", Group: "Sunucu", Restart: true},
}

func managedKey(name string) *KeyMeta {
	for i := range ManagedKeys {
		if ManagedKeys[i].Name == name {
			return &ManagedKeys[i]
		}
	}
	return nil
}

func cfgValue(cfg *Config, name string) string {
	switch name {
	case "GROQ_API_KEY":
		return cfg.GroqAPIKey
	case "GROQ_BASE_URL":
		return cfg.GroqBaseURL
	case "ATHENA_CHAT_API_KEY":
		return cfg.ChatAPIKey
	case "ATHENA_CHAT_BASE_URL":
		return cfg.ChatBaseURL
	case "ATHENA_CHAT_MODEL":
		return cfg.ChatModel
	case "ATHENA_ROUTER_MODEL":
		return cfg.RouterModel
	case "ATHENA_MODEL":
		return cfg.Model
	case "OPENCODE_API_KEY":
		return cfg.OpenCodeAPIKey
	case "OPENCODE_BASE_URL":
		return cfg.OpenCodeBaseURL
	case "OPENCODE_MODEL":
		return cfg.OpenCodeModel
	case "ATHENA_WHISPER_MODEL":
		return cfg.WhisperModel
	case "ATHENA_TTS_VOICE":
		return cfg.TTSVoice
	case "ATHENA_STT_LANGUAGE":
		return cfg.STTLanguage
	case "TELEGRAM_BOT_TOKEN":
		return cfg.TelegramBotToken
	case "TELEGRAM_CHAT_ID":
		return cfg.TelegramChatID
	case "SLACK_BOT_TOKEN":
		return cfg.SlackBotToken
	case "SLACK_CHANNEL_ID":
		return cfg.SlackChannelID
	case "DISCORD_WEBHOOK_URL":
		return cfg.DiscordWebhook
	case "SYNAPIC_API_KEY":
		return cfg.SynapicAPIKey
	case "ATHENA_API_TOKEN":
		return cfg.APIToken
	case "ATHENA_ACCESS_MODE":
		return cfg.AccessMode
	case "ATHENA_ALLOWED_ORIGINS":
		return strings.Join(cfg.AllowedOrigins, ", ")
	case "ATHENA_PORT":
		return cfg.Port
	case "ATHENA_BIND":
		return cfg.Bind
	case "ATHENA_HTTPS":
		return cfg.HTTPSMode
	case "ATHENA_HTTPS_PORT":
		return cfg.HTTPSPort
	case "ATHENA_HTTPS_HOST":
		return cfg.HTTPSHost
	}
	return ""
}

func maskPreview(value string, secret bool) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if !secret {
		return truncateRunes(value, 80)
	}
	r := []rune(value)
	if len(r) <= 4 {
		return "••••"
	}
	return "••••" + string(r[len(r)-4:])
}

func envFilePath() string {
	if appModeActive {
		return filepath.Join(dataDir(), ".env")
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), ".env")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if _, err := os.Stat(".env"); err == nil {
		return ".env"
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), ".env")
	}
	return ".env"
}

func quoteEnvValue(v string) string {
	if v == "" || strings.ContainsAny(v, " \t#\"'") {
		r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "")
		return "\"" + r.Replace(v) + "\""
	}
	return v
}

func writeEnvValues(path string, values map[string]*string) error {
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = strings.Split(string(b), "\n")
	}
	handled := make(map[string]bool)
	out := make([]string, 0, len(lines)+len(values))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		key := trimmed
		if strings.HasPrefix(trimmed, "export ") {
			key = strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
		}
		name := key
		if i := strings.Index(key, "="); i >= 0 {
			name = strings.TrimSpace(key[:i])
		} else {
			out = append(out, line)
			continue
		}
		if v, ok := values[name]; ok && managedKey(name) != nil {
			handled[name] = true
			if v == nil {
				continue
			}
			out = append(out, name+"="+quoteEnvValue(*v))
			continue
		}
		out = append(out, line)
	}
	for name, v := range values {
		if handled[name] || v == nil || managedKey(name) == nil {
			continue
		}
		out = append(out, name+"="+quoteEnvValue(*v))
	}
	text := strings.Join(out, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return os.WriteFile(path, []byte(text), 0600)
}

func applyKeyToConfig(cfg *Config, name, value string) {
	value = strings.TrimSpace(value)
	switch name {
	case "GROQ_API_KEY":
		cfg.GroqAPIKey = value
	case "GROQ_BASE_URL":
		if value != "" {
			cfg.GroqBaseURL = strings.TrimSuffix(value, "/")
		}
	case "ATHENA_CHAT_API_KEY":
		cfg.ChatAPIKey = value
	case "ATHENA_CHAT_BASE_URL":
		if value != "" {
			cfg.ChatBaseURL = strings.TrimSuffix(value, "/")
		}
	case "ATHENA_CHAT_MODEL":
		if value != "" {
			cfg.ChatModel = value
		}
	case "ATHENA_ROUTER_MODEL":
		if value != "" {
			cfg.RouterModel = value
		}
	case "ATHENA_MODEL":
		if value != "" {
			cfg.Model = value
		}
	case "OPENCODE_API_KEY":
		cfg.OpenCodeAPIKey = value
	case "OPENCODE_BASE_URL":
		if value != "" {
			cfg.OpenCodeBaseURL = strings.TrimSuffix(value, "/")
		}
	case "OPENCODE_MODEL":
		if value != "" {
			cfg.OpenCodeModel = value
		}
	case "ATHENA_WHISPER_MODEL":
		if value != "" {
			cfg.WhisperModel = value
		}
	case "ATHENA_TTS_VOICE":
		if value != "" {
			cfg.TTSVoice = value
		}
	case "ATHENA_STT_LANGUAGE":
		if value != "" {
			cfg.STTLanguage = value
		}
	case "TELEGRAM_BOT_TOKEN":
		cfg.TelegramBotToken = value
	case "TELEGRAM_CHAT_ID":
		cfg.TelegramChatID = value
	case "SLACK_BOT_TOKEN":
		cfg.SlackBotToken = value
	case "SLACK_CHANNEL_ID":
		cfg.SlackChannelID = value
	case "DISCORD_WEBHOOK_URL":
		cfg.DiscordWebhook = value
	case "SYNAPIC_API_KEY":
		cfg.SynapicAPIKey = value
	case "ATHENA_API_TOKEN":
		cfg.APIToken = value
	case "ATHENA_ACCESS_MODE":
		cfg.AccessMode = normalizeAccessMode(value)
	case "ATHENA_ALLOWED_ORIGINS":
		cfg.AllowedOrigins = nil
		for _, o := range strings.Split(value, ",") {
			if o = strings.TrimSpace(o); o != "" && len(o) <= 253 {
				cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
			}
		}
	case "ATHENA_PORT":
		if p, err := strconv.Atoi(value); err == nil && p >= 1 && p <= 65535 {
			cfg.Port = strconv.Itoa(p)
		}
	case "ATHENA_BIND":
		if value != "" && len(value) <= 253 {
			cfg.Bind = value
		}
	case "ATHENA_HTTPS":
		cfg.HTTPSMode = normalizeHTTPSMode(value)
	case "ATHENA_HTTPS_PORT":
		if p, err := strconv.Atoi(value); err == nil && p >= 1 && p <= 65535 {
			cfg.HTTPSPort = strconv.Itoa(p)
		}
	case "ATHENA_HTTPS_HOST":
		cfg.HTTPSHost = normalizeHTTPSHost(value)
	}
}

func (s *Server) handleConfigKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		if !s.checkRate(w, r, false) {
			return
		}
		out := make([]KeyStatus, 0, len(ManagedKeys))
		for _, m := range ManagedKeys {
			v := cfgValue(s.cfg, m.Name)
			out = append(out, KeyStatus{
				KeyMeta:    m,
				Configured: strings.TrimSpace(v) != "",
				Preview:    maskPreview(v, m.Secret),
			})
		}
		writeJSON(w, 200, out)
	case "PUT":
		if !s.checkRate(w, r, true) {
			return
		}
		var req struct {
			Values map[string]string `json:"values"`
		}
		if !decodeJSON(w, r, 16<<10, &req) {
			return
		}
		if len(req.Values) == 0 {
			writeErr(w, 400, "values required")
			return
		}
		if len(req.Values) > len(ManagedKeys) {
			writeErr(w, 400, "too many values")
			return
		}
		changes := make(map[string]*string, len(req.Values))
		for name, v := range req.Values {
			meta := managedKey(strings.TrimSpace(name))
			if meta == nil {
				writeErr(w, 400, "unknown key: "+name)
				return
			}
			v = strings.TrimSpace(truncateRunes(v, 500))
			if v == "" {
				changes[meta.Name] = nil
				continue
			}
			cp := v
			changes[meta.Name] = &cp
		}
		if err := writeEnvValues(envFilePath(), changes); err != nil {
			s.log.Error("keys write failed", "err", err)
			writeErr(w, 500, "could not write .env")
			return
		}
		updated := make([]string, 0, len(changes))
		restart := false
		chatChanged := false
		for name, v := range changes {
			val := ""
			if v != nil {
				val = *v
			}
			applyKeyToConfig(s.cfg, name, val)
			updated = append(updated, name)
			if meta := managedKey(name); meta != nil && meta.Restart {
				restart = true
			}
			switch name {
			case "ATHENA_CHAT_API_KEY", "ATHENA_CHAT_BASE_URL", "ATHENA_CHAT_MODEL", "GROQ_API_KEY", "GROQ_BASE_URL", "ATHENA_MODEL", "OPENCODE_API_KEY", "OPENCODE_BASE_URL", "OPENCODE_MODEL":
				chatChanged = true
			}
		}
		if chatChanged {
			s.agent.rebuildClients()
		}
		s.log.Info("keys updated", "updated", strings.Join(updated, ","), "restart", restart)
		writeJSON(w, 200, map[string]any{"ok": true, "updated": updated, "restart_required": restart})
	default:
		writeErr(w, 405, "method not allowed")
	}
}
