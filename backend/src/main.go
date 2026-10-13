package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

func main() {
	cfg := LoadConfig()
	log := NewLogger()
	log.Info("athena booting",
		"model", cfg.Model,
		"chat_model", cfg.ChatModel,
		"goos", runtime.GOOS,
		"goarch", runtime.GOARCH,
		"go", runtime.Version(),
	)
	if cfg.TelegramBotToken != "" && cfg.TelegramChatID != "" {
		log.Info("telegram enabled")
	} else {
		log.Warn("telegram disabled, set TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID in .env")
	}
	if cfg.SlackBotToken != "" && cfg.SlackChannelID != "" {
		log.Info("slack enabled")
	} else {
		log.Warn("slack disabled, set SLACK_BOT_TOKEN and SLACK_CHANNEL_ID in .env")
	}

	browser, err := NewBrowser()
	if err != nil {
		log.Error("browser init failed", "err", err)
		os.Exit(1)
	}

	monitor := NewMonitor()
	approvals := NewApprovalManager()
	agent := NewAgent(cfg, browser, monitor, nil, log, approvals)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := ensureSherpaPython(ctx); err != nil {
			log.Error("tts warmup python failed", "err", err)
			return
		}
		if _, err := ensureSherpaFiles(ctx); err != nil {
			log.Error("tts warmup download failed", "err", err)
			return
		}
		log.Info("tts warmup ready")
	}()

	runFn := func(ctx context.Context, prompt string) (string, error) {
		_, err := agent.Run(ctx, "scheduler", prompt)
		if err != nil {
			log.Error("cron prompt failed", "err", err)
		}
		return "", err
	}
	sched := NewScheduler("data/cron.json", runFn)
	agent.sched = sched

	srv := NewServer(cfg, agent, monitor, sched, log)
	httpSrv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Bind, cfg.Port),
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		log.Info("listening", "addr", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Info("shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	browser.Close()
}
