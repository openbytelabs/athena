package main

import (
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	GroqAPIKey       string
	GroqBaseURL      string
	ChatAPIKey       string
	ChatBaseURL      string
	ChatModel        string
	Model            string
	Port             string
	Bind             string
	APIToken         string
	AllowedOrigins   []string
	WhisperModel     string
	TTSVoice         string
	STTLanguage      string
	TelegramBotToken string
	TelegramChatID   string
	SlackBotToken    string
	SlackChannelID   string
	DiscordWebhook   string
	SynapicAPIKey    string
}

func LoadConfig() *Config {
	_ = godotenv.Load()
	cfg := &Config{
		GroqAPIKey:       getenv("GROQ_API_KEY", ""),
		GroqBaseURL:      getenv("GROQ_BASE_URL", "https://api.groq.com/openai/v1"),
		ChatAPIKey:       strings.TrimSpace(os.Getenv("ATHENA_CHAT_API_KEY")),
		ChatBaseURL:      getenv("ATHENA_CHAT_BASE_URL", "https://text.pollinations.ai/openai"),
		ChatModel:        getenv("ATHENA_CHAT_MODEL", "openai"),
		Model:            getenv("ATHENA_MODEL", "qwen/qwen3.8-27b"),
		Port:             getenv("ATHENA_PORT", "7777"),
		Bind:             getenv("ATHENA_BIND", "127.0.0.1"),
		APIToken:         strings.TrimSpace(os.Getenv("ATHENA_API_TOKEN")),
		WhisperModel:     getenv("ATHENA_WHISPER_MODEL", "whisper-large-v3-turbo"),
		TTSVoice:         getenv("ATHENA_TTS_VOICE", "tr-TR-AhmetNeural"),
		STTLanguage:      getenv("ATHENA_STT_LANGUAGE", "tr"),
		TelegramBotToken: getenv("TELEGRAM_BOT_TOKEN", ""),
		TelegramChatID:   getenv("TELEGRAM_CHAT_ID", ""),
		SlackBotToken:    getenv("SLACK_BOT_TOKEN", ""),
		SlackChannelID:   getenv("SLACK_CHANNEL_ID", ""),
		DiscordWebhook:   strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL")),
		SynapicAPIKey:    strings.TrimSpace(os.Getenv("SYNAPIC_API_KEY")),
	}
	if p, err := strconv.Atoi(strings.TrimSpace(cfg.Port)); err != nil || p < 1 || p > 65535 {
		cfg.Port = "7777"
	} else {
		cfg.Port = strconv.Itoa(p)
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
		cfg.Bind = "127.0.0.1"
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
	for _, o := range strings.Split(os.Getenv("ATHENA_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" && len(o) <= 253 {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}
	if cfg.GroqAPIKey == "" {
		slog.Error("GROQ_API_KEY missing in .env")
		os.Exit(1)
	}
	return cfg
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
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
