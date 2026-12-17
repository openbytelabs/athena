package main

import (
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	GroqAPIKey         string
	GroqBaseURL        string
	ChatAPIKey         string
	ChatBaseURL        string
	ChatModel          string
	Model              string
	RouterModel        string
	OpenCodeAPIKey     string
	OpenCodeBaseURL    string
	OpenCodeModel      string
	Port               string
	Bind               string
	BindLocked         bool
	HTTPSMode          string
	HTTPSPort          string
	HTTPSHost          string
	HTTPSCert          string
	HTTPSKey           string
	APIToken           string
	AccessMode         string
	AllowedOrigins     []string
	WhisperModel       string
	TTSVoice           string
	STTLanguage        string
	TelegramBotToken   string
	TelegramChatID     string
	SlackBotToken      string
	SlackChannelID     string
	DiscordWebhook     string
	SynapicAPIKey      string
	MainURL            string
	MainClientID       string
	MainClientSecret   string
	MainEmail          string
	MainPassword       string
	MainUserToken      string
	MainEnrollmentKey  string
	MainNode           bool
	MainNodeID         string
	MainNodeCredential string
	MainStatePath      string
	MainPublicURL      string
	MainServices       []string
	MainCapacity       int
	MainInsecureTLS    bool
}

var appModeActive = false

func LoadConfig() *Config {
	if appModeActive {
		_ = godotenv.Load(filepath.Join(dataDir(), ".env"))
	} else {
		_ = godotenv.Load()
		if _, err := os.Stat(".env"); err != nil {
			if exe, err := os.Executable(); err == nil {
				_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
			}
		}
	}
	cfg := &Config{
		GroqAPIKey:         getenv("GROQ_API_KEY", ""),
		GroqBaseURL:        getenv("GROQ_BASE_URL", "https://api.groq.com/openai/v1"),
		ChatAPIKey:         strings.TrimSpace(os.Getenv("ATHENA_CHAT_API_KEY")),
		ChatBaseURL:        getenv("ATHENA_CHAT_BASE_URL", "https://text.pollinations.ai/openai"),
		ChatModel:          getenv("ATHENA_CHAT_MODEL", "openai"),
		RouterModel:        getenv("ATHENA_ROUTER_MODEL", "openai"),
		Model:              getenv("ATHENA_MODEL", ""),
		OpenCodeAPIKey:     strings.TrimSpace(os.Getenv("OPENCODE_API_KEY")),
		OpenCodeBaseURL:    strings.TrimSpace(os.Getenv("OPENCODE_BASE_URL")),
		OpenCodeModel:      strings.TrimSpace(os.Getenv("OPENCODE_MODEL")),
		Port:               getenv("ATHENA_PORT", "7777"),
		Bind:               getenv("ATHENA_BIND", "0.0.0.0"),
		BindLocked:         strings.TrimSpace(os.Getenv("ATHENA_BIND")) != "",
		HTTPSMode:          normalizeHTTPSMode(getenv("ATHENA_HTTPS", "auto")),
		HTTPSPort:          getenv("ATHENA_HTTPS_PORT", "8443"),
		HTTPSHost:          normalizeHTTPSHost(os.Getenv("ATHENA_HTTPS_HOST")),
		HTTPSCert:          strings.TrimSpace(os.Getenv("ATHENA_HTTPS_CERT")),
		HTTPSKey:           strings.TrimSpace(os.Getenv("ATHENA_HTTPS_KEY")),
		APIToken:           strings.TrimSpace(os.Getenv("ATHENA_API_TOKEN")),
		AccessMode:         normalizeAccessMode(getenv("ATHENA_ACCESS_MODE", "approval")),
		WhisperModel:       getenv("ATHENA_WHISPER_MODEL", "whisper-large-v3-turbo"),
		TTSVoice:           getenv("ATHENA_TTS_VOICE", "tr-TR-AhmetNeural"),
		STTLanguage:        getenv("ATHENA_STT_LANGUAGE", "tr"),
		TelegramBotToken:   getenv("TELEGRAM_BOT_TOKEN", ""),
		TelegramChatID:     getenv("TELEGRAM_CHAT_ID", ""),
		SlackBotToken:      getenv("SLACK_BOT_TOKEN", ""),
		SlackChannelID:     getenv("SLACK_CHANNEL_ID", ""),
		DiscordWebhook:     strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL")),
		SynapicAPIKey:      strings.TrimSpace(os.Getenv("SYNAPIC_API_KEY")),
		MainURL:            strings.TrimRight(strings.TrimSpace(os.Getenv("ATHENA_MAIN_URL")), "/"),
		MainClientID:       strings.TrimSpace(os.Getenv("ATHENA_MAIN_CLIENT_ID")),
		MainClientSecret:   strings.TrimSpace(os.Getenv("ATHENA_MAIN_CLIENT_SECRET")),
		MainEmail:          strings.TrimSpace(os.Getenv("ATHENA_MAIN_EMAIL")),
		MainPassword:       os.Getenv("ATHENA_MAIN_PASSWORD"),
		MainUserToken:      strings.TrimSpace(os.Getenv("ATHENA_MAIN_USER_TOKEN")),
		MainEnrollmentKey:  strings.TrimSpace(os.Getenv("ATHENA_MAIN_ENROLLMENT_KEY")),
		MainNode:           getenvBool("ATHENA_MAIN_NODE", false),
		MainNodeID:         strings.TrimSpace(os.Getenv("ATHENA_MAIN_NODE_ID")),
		MainNodeCredential: strings.TrimSpace(os.Getenv("ATHENA_MAIN_NODE_CREDENTIAL")),
		MainPublicURL:      strings.TrimSpace(os.Getenv("ATHENA_MAIN_PUBLIC_URL")),
		MainServices:       getenvList("ATHENA_MAIN_SERVICES", "search,chat,calls,connections,control"),
		MainCapacity:       getenvInt("ATHENA_MAIN_CAPACITY", 100),
		MainInsecureTLS:    getenvBool("ATHENA_MAIN_INSECURE_TLS", false),
	}
	if p, err := strconv.Atoi(strings.TrimSpace(cfg.Port)); err != nil || p < 1 || p > 65535 {
		cfg.Port = "7777"
	} else {
		cfg.Port = strconv.Itoa(p)
	}
	if p, err := strconv.Atoi(strings.TrimSpace(cfg.HTTPSPort)); err != nil || p < 1 || p > 65535 {
		cfg.HTTPSPort = "8443"
	} else {
		cfg.HTTPSPort = strconv.Itoa(p)
	}
	if cfg.DiscordWebhook != "" {
		if u, err := url.Parse(cfg.DiscordWebhook); err != nil || u.Scheme != "https" || u.Host == "" {
			cfg.DiscordWebhook = ""
		} else {
			host := strings.ToLower(u.Hostname())
			if !(host == "discord.com" || strings.HasSuffix(host, ".discord.com") || host == "discordapp.com" || strings.HasSuffix(host, ".discordapp.com")) || !strings.HasPrefix(u.Path, "/api/webhooks/") {
				cfg.DiscordWebhook = ""
			}
		}
	}
	cfg.Bind = strings.TrimSpace(cfg.Bind)
	if cfg.Bind == "" || len(cfg.Bind) > 253 {
		cfg.Bind = "0.0.0.0"
	}
	if u, err := url.Parse(cfg.GroqBaseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		cfg.GroqBaseURL = "https://api.groq.com/openai/v1"
	} else {
		cfg.GroqBaseURL = strings.TrimSuffix(cfg.GroqBaseURL, "/")
	}
	if u, err := url.Parse(cfg.ChatBaseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		cfg.ChatBaseURL = "https://text.pollinations.ai/openai"
	} else {
		cfg.ChatBaseURL = strings.TrimSuffix(cfg.ChatBaseURL, "/")
	}
	if cfg.OpenCodeBaseURL != "" {
		if u, err := url.Parse(cfg.OpenCodeBaseURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			cfg.OpenCodeBaseURL = "https://opencode.ai/inference/openai/v1"
		} else {
			cfg.OpenCodeBaseURL = strings.TrimSuffix(cfg.OpenCodeBaseURL, "/")
		}
	}
	for _, o := range strings.Split(os.Getenv("ATHENA_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" && len(o) <= 253 {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}
	if cfg.GroqAPIKey == "" {
		slog.Warn("GROQ_API_KEY tanimsiz, ses yaziya cevirme kapali basliyor. Ayarlar ekranindan eklenebilir.")
	}
	return cfg
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getenvBool(k string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func getenvInt(k string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(k)))
	if err != nil {
		return def
	}
	return n
}

func getenvList(k, def string) []string {
	raw := os.Getenv(k)
	if strings.TrimSpace(raw) == "" {
		raw = def
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		s := strings.ToLower(strings.TrimSpace(part))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func normalizeAccessMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "full", "tam":
		return "full"
	case "limited", "sinirli":
		return "limited"
	default:
		return "approval"
	}
}

func NewLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

type ChatMessage struct {
	Role       string          `json:"role"`
	Content    string          `json:"content,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Name       string          `json:"name,omitempty"`
	Raw        json.RawMessage `json:"-"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolCallFunc `json:"function"`
}

type ToolCallFunc struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type SystemSnapshot struct {
	CPUModel    string  `json:"cpu_model"`
	CPUCores    int     `json:"cpu_cores"`
	CPUUsage    float64 `json:"cpu_usage"`
	RAMTotalGB  float64 `json:"ram_total_gb"`
	RAMUsedGB   float64 `json:"ram_used_gb"`
	RAMPercent  float64 `json:"ram_percent"`
	DiskTotalGB float64 `json:"disk_total_gb"`
	DiskFreeGB  float64 `json:"disk_free_gb"`
	DiskPercent float64 `json:"disk_percent"`
	BatteryPct  float64 `json:"battery_pct"`
	Charging    bool    `json:"charging"`
	GoVersion   string  `json:"go_version"`
	OS          string  `json:"os"`
	Arch        string  `json:"arch"`
	Timestamp   int64   `json:"timestamp"`
}

func now() int64 { return time.Now().Unix() }
