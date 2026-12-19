package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func pickPort(bind, base string) string {
	n, err := strconv.Atoi(strings.TrimSpace(base))
	if err != nil || n < 1 || n > 65535 {
		n = 7777
	}
	for p := n; p < n+20; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(p)))
		if err != nil {
			continue
		}
		_ = ln.Close()
		return strconv.Itoa(p)
	}
	return strconv.Itoa(n)
}

func main() {
	appMode := flag.Bool("app", false, "")
	portFlag := flag.String("port", "", "")
	bindFlag := flag.String("bind", "", "")
	openUI := flag.Bool("open", true, "")
	flag.Parse()
	appModeActive = *appMode
	cfg := LoadConfig()
	applyMainLink(cfg)
	if strings.TrimSpace(*bindFlag) != "" {
		cfg.Bind = strings.TrimSpace(*bindFlag)
		cfg.BindLocked = true
	}
	if !cfg.BindLocked && *appMode {
		cfg.Bind = "tailscale"
	}
	bindWant := strings.ToLower(strings.TrimSpace(cfg.Bind))
	wantTailscale := bindWant == "tailscale" || bindWant == "ts"
	cfg.Bind = ResolveBind(cfg.Bind)
	if strings.TrimSpace(*portFlag) != "" {
		cfg.Port = strings.TrimSpace(*portFlag)
	}
	cfg.Port = pickPort(cfg.Bind, cfg.Port)
	log := NewLogger()
	mainClient := NewMainClient(cfg, log)
	plat := InitPlatform(log)
	log.Info("athena booting",
		"model", cfg.Model,
		"chat_model", cfg.ChatModel,
		"goos", plat.OS,
		"goarch", plat.Arch,
		"shell", plat.Shell,
		"desktop", plat.Desktop,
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
	db, dataDirPath, err := OpenDB()
	if err != nil {
		log.Error("database open failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	mem := NewMemoryStore(db, dataDirPath)
	sess := NewSessionStore(db, dataDirPath)
	sess.Folders = NewFolderStore(db, dataDirPath)
	prov := NewProviderStore(db, dataDirPath)
	wid := NewWidgetStore(db, dataDirPath)
	cal := NewCalendarStore(db, dataDirPath)
	agent := NewAgent(cfg, browser, monitor, nil, log, approvals, mem, sess, prov, wid, cal)
	agent.main = mainClient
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

	runFn := func(ctx context.Context, task ScheduledTask) (string, error) {
		if strings.EqualFold(strings.TrimSpace(task.Kind), "call") {
			text := task.Prompt
			if res, err := agent.Run(ctx, "call-"+task.ID, task.Prompt, "", nil); err == nil {
				if clean := stripReplyMarkers(SanitizeForSpeech(res)); clean != "" {
					text = clean
				}
			} else {
				log.Warn("scheduled call content failed, using prompt", "err", err)
			}
			out, err := mainClient.RingOwner(ctx, text, "schedule")
			if err != nil {
				log.Error("scheduled call failed", "err", err)
				return "", err
			}
			log.Info("scheduled call started", "call_id", out["call_id"])
			return "", nil
		}
		res, err := agent.Run(ctx, "scheduler", task.Prompt, "", nil)
		if err != nil {
			log.Error("cron prompt failed", "err", err)
		}
		if res != "" && strings.TrimSpace(task.Channel) != "" && normalizeChannel(task.Channel) != "none" {
			agent.deliver(task.Channel, res)
		}
		return "", err
	}
	sched := NewScheduler(db, runFn)
	agent.sched = sched

	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for range tick.C {
			for _, e := range cal.Due() {
				text := e.Title
				if strings.TrimSpace(e.Note) != "" {
					text += ": " + strings.TrimSpace(e.Note)
				}
				agent.deliver(e.Channel, "Hatırlatma: "+text)
				cal.MarkDone(e.ID)
				log.Info("reminder delivered", "id", e.ID)
			}
			cal.Prune()
		}
	}()

	srv := NewServer(cfg, agent, monitor, sched, log)
	srv.remote = newRemoteRuntime(log)
	srv.remote.messageCreds = func(platform string) (string, string) {
		switch platform {
		case "telegram":
			return cfg.TelegramBotToken, cfg.TelegramChatID
		case "slack":
			return cfg.SlackBotToken, cfg.SlackChannelID
		}
		return "", ""
	}
	if mainClient != nil {
		mainClient.control = srv.executeControlAction
	}
	handler := srv.Routes()
	httpSrv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	primary, primaryURL := listenPrimary(log, cfg.Bind, cfg.Port)
	srv.AddAccessURL(primaryURL)
	extra, extraURL := listenLoopbackExtra(cfg.Bind, cfg.Port, primary)
	if extraURL != "" {
		srv.AddAccessURL(extraURL)
	}

	go func() {
		log.Info("listening", "addr", primary.Addr().String())
		if err := httpSrv.Serve(primary); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			os.Exit(1)
		}
	}()
	if extra != nil {
		go func() {
			log.Info("listening", "addr", extra.Addr().String())
			if err := httpSrv.Serve(extra); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Warn("yerel dinleyici", "err", err)
			}
		}()
	}
	for _, u := range srv.AccessURLs() {
		log.Info("erisim adresi", "url", u)
	}
	if wantTailscale && strings.HasPrefix(primary.Addr().String(), "127.0.0.1:") {
		go attachTailscale(log, srv, httpSrv, cfg.Port)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		srv.bootstrapPhone(ctx)
	}()
	mainCtx, mainCancel := context.WithCancel(context.Background())
	defer mainCancel()
	if srv.remote != nil {
		srv.remote.start(mainCtx)
	}
	if mainClient != nil {
		go mainClient.Start(mainCtx)
	}

	guiClosed := make(chan struct{})

	if *openUI {
		url := fmt.Sprintf("http://127.0.0.1:%s/", cfg.Port)
		switch runtime.GOOS {
		case "windows":
			if *appMode {
				go func() {
					time.Sleep(1200 * time.Millisecond)
					if err := RunGUI(url); err != nil {
						log.Warn("masaustu pencere acilamadi, tarayici kullaniliyor", "err", err)
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						defer cancel()
						if _, oerr := browser.OpenURL(ctx, url, ""); oerr != nil {
							log.Warn("auto open failed", "url", url, "err", oerr)
						}
						return
					}
					log.Info("app window closed")
					close(guiClosed)
				}()
			}
		default:
			if *appMode {
				go func() {
					time.Sleep(1200 * time.Millisecond)
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					if _, err := browser.OpenURL(ctx, url, ""); err != nil {
						log.Warn("auto open failed", "url", url, "err", err)
					} else {
						log.Info("app opened", "url", url)
					}
				}()
			}
		}
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-stop:
	case <-guiClosed:
	}
	log.Info("shutting down")

	mainCancel()
	if srv.remote != nil {
		srv.remote.stop()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	browser.Close()
}
