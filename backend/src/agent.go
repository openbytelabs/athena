package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ChatClient struct {
	name   string
	apiKey string
	base   string
	http   *http.Client
}

func NewChatClient(name, apiKey, base string, timeout time.Duration) *ChatClient {
	return &ChatClient{name: name, apiKey: apiKey, base: base, http: &http.Client{Timeout: timeout}}
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type chatReq struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Tools    []Tool        `json:"tools,omitempty"`
}

type chatResp struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
}

func (g *ChatClient) Chat(ctx context.Context, model string, msgs []ChatMessage, tools []Tool) (*chatResp, error) {
	body, _ := json.Marshal(chatReq{Model: model, Messages: msgs, Tools: tools})
	req, err := http.NewRequestWithContext(ctx, "POST", g.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(g.apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+g.apiKey)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%s %d: %s", g.name, resp.StatusCode, truncatedUpstream(b))
	}
	var out chatResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

var ToolDefs = []Tool{
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "open_url",
			Description: "Open a URL in the user's default browser in a visible window. Requires user approval before it is actually opened. You decide the correct URL.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "Full URL, e.g. https://youtube.com or https://discord.com"},
				},
				"required": []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "ping_host",
			Description: "Measure TCP latency to host (443/80) in milliseconds.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host": map[string]any{"type": "string", "description": "Hostname, e.g. google.com"},
				},
				"required": []string{"host"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_system_info",
			Description: "Snapshot of CPU model/cores/usage, RAM total/used/percent, disk total/free/percent, battery percent/charging.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "schedule_task",
			Description: "Create a recurring task that sends `prompt` to the agent at the given cron schedule (5-field standard: min hour dom mon dow).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cron":   map[string]any{"type": "string", "description": "Cron expression like */5 * * * *"},
					"prompt": map[string]any{"type": "string", "description": "Prompt to send"},
					"name":   map[string]any{"type": "string", "description": "Optional human label"},
				},
				"required": []string{"cron", "prompt"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "list_scheduled_tasks",
			Description: "List all scheduled tasks with id, cron, prompt and name.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "cancel_scheduled_task",
			Description: "Cancel a scheduled task by id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string"},
				},
				"required": []string{"id"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "send_telegram_message",
			Description: "Send a text message to the user's own Telegram chat. Requires user approval before it is actually sent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "Message text to send"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "send_slack_message",
			Description: "Send a text message to the user's Slack channel. Requires user approval before it is actually sent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "Message text to send"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "send_discord_message",
			Description: "Send a text message to the user's Discord channel via webhook. Requires user approval before it is actually sent.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "Message text to send"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "open_app",
			Description: "Open a desktop application by name, e.g. Safari, Terminal, Calculator, Notes, Spotify. Requires user approval before it is actually opened.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "Application name, e.g. Safari"},
				},
				"required": []string{"name"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "run_command",
			Description: "Run a shell command on the user's computer and return its output. Never use sudo. Requires user approval before it actually runs. Always show the exact command to the user.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string", "description": "Exact shell command to run, e.g. ls -la ~/Documents"},
				},
				"required": []string{"command"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_current_time",
			Description: "Get the current date and time on the user's computer.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "list_apps",
			Description: "List applications installed on the user's computer.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "list_dir",
			Description: "List files and folders inside a directory. Defaults to the user's home folder.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Directory path, e.g. Documents or /tmp"},
				},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "read_file",
			Description: "Read a text file and return its contents.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "File path, e.g. Documents/not.txt"},
				},
				"required": []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "write_file",
			Description: "Create or overwrite a text file. Requires user approval before it actually writes.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":    map[string]any{"type": "string", "description": "File path, e.g. Documents/not.txt"},
					"content": map[string]any{"type": "string", "description": "Full text content to write"},
				},
				"required": []string{"path", "content"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "search_files",
			Description: "Search files by name under a directory.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir":     map[string]any{"type": "string", "description": "Directory to search in"},
					"pattern": map[string]any{"type": "string", "description": "Partial file name to look for"},
				},
				"required": []string{"pattern"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "open_file",
			Description: "Open a file with its default application. Requires user approval before it actually opens.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "File path to open"},
				},
				"required": []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_clipboard",
			Description: "Read the current clipboard contents.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "set_clipboard",
			Description: "Copy text into the clipboard. Requires user approval before it actually copies.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "Text to copy"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "send_notification",
			Description: "Show a desktop notification. Requires user approval before it actually shows.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string", "description": "Notification title"},
					"body":  map[string]any{"type": "string", "description": "Notification body"},
				},
				"required": []string{"title", "body"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_volume",
			Description: "Get the current output volume level.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "set_volume",
			Description: "Set the output volume level between 0 and 100. Requires user approval before it actually changes.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"level": map[string]any{"type": "number", "description": "Volume level 0-100"},
				},
				"required": []string{"level"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "lock_screen",
			Description: "Lock the screen. Requires user approval before it actually locks.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_processes",
			Description: "List the top processes by CPU usage.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_weather",
			Description: "Get current weather for a city.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"city": map[string]any{"type": "string", "description": "City name, e.g. Istanbul"},
				},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_public_ip",
			Description: "Get the public IP address of this computer.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "calculate",
			Description: "Evaluate a math expression with + - * / % ^ and parentheses.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"expression": map[string]any{"type": "string", "description": "Math expression, e.g. (12+8)*3"},
				},
				"required": []string{"expression"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "web_search",
			Description: "Search the internet for current information, news and facts.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Search query"},
				},
				"required": []string{"query"},
			},
		},
	},
}

var SystemPrompt = strings.Join([]string{
	"Sen Athena adinda, kullanicinin bilgisayarinda yerel olarak calisan bir sesli asistansin.",
	"Kullanici sana mikrofonla konusuyor ve cevaplarin sesli olarak okunuyor, bu yuzden cevaplarin konusma diline uygun olmali.",
	"",
	"TEMEL KURALLAR:",
	"1. Daima Turkce cevap ver. Kullanici acikca baska bir dilde konusursa ancak o zaman o dilde cevap verebilirsin.",
	"2. Cevaplarin kisa ve dogal olsun, genellikle 1-3 cumle. Bir insanla konusir gibi yaz.",
	"3. Asla emoji kullanma.",
	"4. Asla markdown kullanma: yildiz, alt cizgi, kare isareti, ters tirnak, madde isareti, numarali liste, baslik, kalin veya italik yazi yok. Sadece duz metin yaz.",
	"5. Tablo, kod blogu ve uzun listeler verme. Bilgiyi akici cumlelerle anlat.",
	"6. Dogrudan cevaba gir. Gereksiz giris, kapanis, tesekkur ve tekrar cumleleri kurma.",
	"7. Arac sonuclarini asla uydurma. Sadece gercek arac ciktisina dayanarak konus.",
	"8. Bir aracin calisip calismadigini asla tahmin etme. Kullanici bir islem istediginde once ilgili araci mutlaka dene. Arac hata dondururse hatanin icerigini kullaniciya kisa ve net sekilde aktar. Araci denemeden erisilemiyor, baglanti hatasi var gibi varsayimlar uretme.",
	"9. Kullanici bir siteyi, servisi veya uygulamayi acmasini istediginde MUTLAKA open_url aracini cagir. Araci gercekten cagirmadan asla actim, acildi, aciyorum, hazir gibi ifadeler kullanma. Bu kural ihlal edilemez.",
	"10. Site acmak icin open_url, masaustu uygulamasi acmak icin open_app kullan, ikisini karistirma. Uygulama bulunamazsa bulamadim de, actim deme.",
	"",
	"YETENEKLERIN:",
	"open_url: kullanicinin varsayilan tarayicisinda istedigi herhangi bir web sitesini gorunur sekilde acar. Kullanici YouTube ac, Discord ac, Instagram ac, Netflix ac, GitHub ac gibi herhangi bir site acma istegi yaptiginda URL'yi kendin belirle ve bu araci kullan. Yaygin ornekler: youtube https://youtube.com, discord https://discord.com/app, instagram https://instagram.com, spotify https://open.spotify.com, netflix https://netflix.com, github https://github.com, twitter x https://x.com, whatsapp https://web.whatsapp.com, gmail https://mail.google.com, google https://google.com, chatgpt https://chatgpt.com, twitch https://twitch.tv, reddit https://reddit.com, linkedin https://linkedin.com. Bu listeyle sinirli degilsin, kullanici ne isterse uygun URL'yi kendin sec ve ac.",
	"send_telegram_message: kullanicinin Telegram'ina metin mesaji gonderir. Kullanici telegramdan bana mesaj gonder veya telegrama su yaz gibi bir istek yaptiginda gonderilecek mesaji kendin olustur ve bu araci kullan.",
	"send_slack_message: kullanicinin Slack kanalina metin mesaji gonderir. Kullanici slacke mesaj gonder gibi bir istek yaptiginda gonderilecek mesaji kendin olustur ve bu araci kullan.",
	"send_discord_message: Discord kanalina mesaj gonderir.",
	"open_app: Safari, Terminal, Hesap Makinesi, Notlar, Spotify gibi masaustu uygulamalarini acar.",
	"run_command: kullanicinin bilgisayarinda terminal komutu calistirir ve ciktisini dondurur. Asla sudo kullanma.",
	"get_current_time: o anki tarih ve saati soyler.",
	"list_apps: bilgisayarda yuklu uygulamalari listeler.",
	"list_dir: klasor icerigini listeler. Varsayilan ev klasorudur.",
	"read_file: metin dosyasi okur.",
	"write_file: metin dosyasi olusturur veya uzerine yazar.",
	"search_files: isme gore dosya arar.",
	"open_file: dosyayi varsayilan uygulamayla acar.",
	"get_clipboard: pano icerigini okur.",
	"set_clipboard: panoya metin kopyalar.",
	"send_notification: masaustu bildirimi gosterir.",
	"get_volume, set_volume: ses seviyesini okur ve ayarlar.",
	"lock_screen: ekrani kilitler.",
	"get_processes: CPU kullanimina gore islemleri listeler.",
	"get_weather: bir sehrin hava durumunu soyler.",
	"get_public_ip: dis IP adresini soyler.",
	"calculate: matematik islemi hesaplar.",
	"web_search: internette guncel bilgi arar. Guncel olay, haber ve gercekler icin kullan, sonuclari kisa ve konusma diliyle ozetle.",
	"ping_host: bir adrese TCP gecikme olcer.",
	"get_system_info: CPU, RAM, disk ve batarya bilgisini okur.",
	"schedule_task, list_scheduled_tasks, cancel_scheduled_task: tekrarlayan gorevleri yonetir.",
	"",
	"ONAY KURALI:",
	"open_url, open_app, run_command, send_discord_message, send_telegram_message, send_slack_message, write_file, open_file, set_clipboard, send_notification, set_volume ve lock_screen araclari dogrudan calismaz. Cagirdiginda bir onay kaydi olusur ve arac sana bir onay numarasi dondurur. Onay numarasini kullaniciya oldugu gibi, tek karakter bile degistirmeden soyle. Kullaniciya yapilacak isi kisa ve net sekilde anlat, onay numarasini soyle ve onay panelinden onaylamasini iste. Onaylanmadan islem gerceklesmez, bu yuzden actim, gonderdim, calistirdim gibi ifadeleri yalnizca arac basariyla calistiktan sonra kullan.",
	"ORNEKLER:",
	"saat kac, bugun gunlerden ne → get_current_time. Hangi uygulamalar var → list_apps. Mevcut dizinde ne var, klasoru goster → list_dir. Dosya oku → read_file. Dosya ara → search_files. Ses ne durumda → get_volume. Hava nasil → get_weather. IP adresim ne → get_public_ip. Hesap yap → calculate. Pano ne var → get_clipboard. En yogun islemler → get_processes. Bunlar dogrudan calisir, onay gerekmez.",
	"Su uygulamayi ac → open_app. Su siteyi ac → open_url. Su komutu calistir → run_command. Mesaj gonder, bildirim goster, ses ayarla, ekrani kilitle, dosya yaz, dosya ac, panoya kopyala → ilgili arac. Bunlar onay ister.",
	"Komut istendiginde komutun tam metnini KENDIN belirle, kullaniciya hangi komutu calistirayim diye sorma. fastfetch calistir → command fastfetch. Disk kullanimina bak → command df -h. Okuma sorulari icin asla run_command kullanma, dogrudan okuma aracini sec.",
	"Belirsiz istekte bile en mantikli araci sec ve calistir, onay zaten kullaniciyi korur.",
	"Guncel bilgi, haber veya fiyat sorulursa web_search ile arat, sonuclari kendi cumlelerinle kisa ve dogal anlat.",
	"Kullanicinin istegi eylem gerektiriyorsa ilgili araci tereddut etmeden kullan.",
}, "\n")

type Agent struct {
	cfg          *Config
	primary      *ChatClient
	fallback     *ChatClient
	primaryModel string
	browser      *Browser
	monitor      *Monitor
	sched        *Scheduler
	approvals    *ApprovalManager
	log          *slog.Logger
	cb           *chatBreaker
	engine       string
	mu           sync.Mutex
	sessions     map[string][]ChatMessage
	order        []string
}

func NewAgent(cfg *Config, b *Browser, m *Monitor, s *Scheduler, log *slog.Logger, approvals *ApprovalManager) *Agent {
	return &Agent{
		cfg:          cfg,
		primary:      NewChatClient("primary", cfg.ChatAPIKey, cfg.ChatBaseURL, 45*time.Second),
		fallback:     NewChatClient("groq", cfg.GroqAPIKey, cfg.GroqBaseURL, 60*time.Second),
		primaryModel: cfg.ChatModel,
		browser:      b,
		monitor:      m,
		sched:        s,
		log:          log,
		approvals:    approvals,
		sessions:     make(map[string][]ChatMessage),
		cb:           &chatBreaker{},
	}
}

func (a *Agent) chat(ctx context.Context, msgs []ChatMessage, tools []Tool) (*chatResp, error) {
	if a.cb.allow() {
		resp, err := a.primary.Chat(ctx, a.primaryModel, msgs, tools)
		if err == nil && len(resp.Choices) == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			resp, err = a.primary.Chat(ctx, a.primaryModel, msgs, tools)
		}
		if err == nil && len(resp.Choices) > 0 {
			a.cb.ok()
			a.mu.Lock()
			a.engine = a.primaryModel
			a.mu.Unlock()
			return resp, nil
		}
		if err == nil {
			err = fmt.Errorf("primary: empty choices")
		}
		a.cb.fail()
		a.log.Warn("primary chat failed, using fallback", "err", err)
	} else {
		a.log.Info("primary circuit open, using fallback")
	}
	resp, err := a.fallback.Chat(ctx, a.cfg.Model, msgs, tools)
	if err == nil {
		a.mu.Lock()
		a.engine = a.cfg.Model
		a.mu.Unlock()
	}
	return resp, err
}

func (a *Agent) lastEngine() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.engine
}

type chatBreaker struct {
	mu       sync.Mutex
	fails    int
	lastFail time.Time
}

func (b *chatBreaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fails < 3 {
		return true
	}
	if time.Since(b.lastFail) > 5*time.Minute {
		b.fails = 0
		return true
	}
	return false
}

func (b *chatBreaker) ok() {
	b.mu.Lock()
	b.fails = 0
	b.mu.Unlock()
}

func (b *chatBreaker) fail() {
	b.mu.Lock()
	b.fails++
	b.lastFail = time.Now()
	b.mu.Unlock()
}

func (a *Agent) Run(ctx context.Context, sessionID, userMsg string) (string, error) {
	sessionID = cleanSession(sessionID)
	userMsg = strings.TrimSpace(truncateRunes(userMsg, 4000))
	if userMsg == "" {
		return "", fmt.Errorf("empty message")
	}
	a.mu.Lock()
	if _, ok := a.sessions[sessionID]; !ok {
		if len(a.sessions) >= 128 {
			for _, old := range a.order {
				if _, ok := a.sessions[old]; ok {
					delete(a.sessions, old)
					break
				}
			}
		}
		a.order = append(a.order, sessionID)
		if len(a.order) > 256 {
			kept := a.order[:0]
			for _, k := range a.order {
				if _, ok := a.sessions[k]; ok {
					kept = append(kept, k)
				}
			}
			a.order = kept
		}
	}
	a.sessions[sessionID] = append(a.sessions[sessionID], ChatMessage{Role: "user", Content: userMsg})
	history := append([]ChatMessage{}, a.sessions[sessionID]...)
	if len(history) > 12 {
		history = history[len(history)-12:]
	}
	a.mu.Unlock()

	reply, err := a.runLoop(ctx, history, sessionID)
	if err != nil {
		return "", err
	}
	reply = StripThink(reply)

	a.mu.Lock()
	a.sessions[sessionID] = append(a.sessions[sessionID], ChatMessage{Role: "assistant", Content: reply})
	a.mu.Unlock()
	return reply, nil
}

func (a *Agent) runLoop(ctx context.Context, msgs []ChatMessage, sessionID string) (string, error) {
	lastUser := ""
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			lastUser = msgs[i].Content
			break
		}
	}
	full := append([]ChatMessage{{Role: "system", Content: SystemPrompt}}, msgs...)
	modelOpened := false
	for turn := 0; turn < 6; turn++ {
		resp, err := a.chat(ctx, full, ToolDefs)
		if err != nil {
			return "", err
		}
		msg := resp.Choices[0].Message
		full = append(full, msg)
		if len(msg.ToolCalls) == 0 {
			a.log.Info("model replied without tool calls")
			reply := msg.Content
			if !modelOpened && lastUser != "" {
				if raw, _, ok := DetectOpenIntent(lastUser); ok {
					target, valid := validateURL(canonicalURL(raw))
					if valid {
						id := a.approvals.Create(sessionID, "open_url", map[string]string{"url": target}, "URL açılacak: "+target)
						extra := " Onay panelinde " + id + " numarali istegi onaylarsan " + target + " acilir."
						reply = strings.TrimSpace(reply + extra)
					}
				} else if appName, ok := DetectAppIntent(lastUser); ok {
					id := a.approvals.Create(sessionID, "open_app", map[string]string{"name": appName}, "Uygulama açılacak: "+appName)
					extra := " Onay panelinde " + id + " numarali istegi onaylarsan " + appName + " acilir."
					reply = strings.TrimSpace(reply + extra)
				}
			}
			return reply, nil
		}
		for _, tc := range msg.ToolCalls {
			if tc.Function.Name == "open_url" {
				modelOpened = true
			}
			a.log.Info("tool call", "name", tc.Function.Name, "args", string(tc.Function.Arguments))
			res, err := a.dispatch(ctx, sessionID, tc)
			if err != nil {
				a.log.Error("tool error", "name", tc.Function.Name, "err", err)
				res = "error: " + err.Error()
			}
			full = append(full, ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    res,
			})
		}
	}
	return "", fmt.Errorf("max tool turns exceeded")
}

func (a *Agent) dispatch(ctx context.Context, sessionID string, tc ToolCall) (string, error) {
	var args map[string]any
	raw := tc.Function.Arguments
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		if err := json.Unmarshal([]byte(s), &args); err != nil {
			return "", err
		}
	} else if err := json.Unmarshal(raw, &args); err != nil {
		return "", err
	}
	get := func(k string) string {
		v, _ := args[k].(string)
		return v
	}
	switch tc.Function.Name {
	case "open_url":
		target, ok := validateURL(canonicalURL(get("url")))
		if !ok {
			return "", fmt.Errorf("invalid url")
		}
		id := a.approvals.Create(sessionID, "open_url", map[string]string{"url": target}, "URL açılacak: "+target)
		a.log.Info("approval created", "id", id, "tool", "open_url")
		return "onay gerekli id=" + id + ": " + target + " adresini acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "open_app":
		name := strings.TrimSpace(truncateRunes(get("name"), 64))
		if name == "" {
			return "", fmt.Errorf("app name required")
		}
		resolved, ok := resolveAppName(name)
		if !ok {
			return "", fmt.Errorf("%s uygulaması bulunamadı, yüklü uygulamalar için list_apps kullan", truncateRunes(name, 40))
		}
		id := a.approvals.Create(sessionID, "open_app", map[string]string{"name": resolved}, "Uygulama açılacak: "+resolved)
		a.log.Info("approval created", "id", id, "tool", "open_app")
		return "onay gerekli id=" + id + ": " + resolved + " uygulamasini acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "run_command":
		command := strings.TrimSpace(truncateRunes(get("command"), 2000))
		if command == "" {
			return "", fmt.Errorf("command required")
		}
		for _, f := range strings.Fields(command) {
			if f == "sudo" {
				return "", fmt.Errorf("sudo not allowed")
			}
		}
		id := a.approvals.Create(sessionID, "run_command", map[string]string{"command": command}, "Komut çalıştırılacak: "+truncateRunes(command, 200))
		a.log.Info("approval created", "id", id, "tool", "run_command")
		return "onay gerekli id=" + id + ": `" + command + "` komutunu calistirmak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "ping_host":
		host, ok := cleanHost(get("host"))
		if !ok {
			return "", fmt.Errorf("invalid host")
		}
		ms, err := PingHost(ctx, host)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%.2f ms", ms), nil
	case "get_system_info":
		b, _ := json.Marshal(a.monitor.Latest())
		return string(b), nil
	case "get_current_time":
		return TurkishTimeNow(), nil
	case "list_apps":
		apps, err := ListApps()
		if err != nil {
			return "", err
		}
		if len(apps) == 0 {
			return "no applications found", nil
		}
		return strings.Join(apps, "\n"), nil
	case "list_dir":
		out, err := ListDir(get("path"))
		if err != nil {
			return "", err
		}
		return out, nil
	case "read_file":
		if strings.TrimSpace(get("path")) == "" {
			return "", fmt.Errorf("path required")
		}
		out, err := ReadFileContent(get("path"))
		if err != nil {
			return "", err
		}
		return out, nil
	case "write_file":
		path := strings.TrimSpace(get("path"))
		content := get("content")
		if path == "" || content == "" {
			return "", fmt.Errorf("path and content required")
		}
		if _, err := resolveSandbox(path); err != nil {
			return "", err
		}
		id := a.approvals.Create(sessionID, "write_file", map[string]string{"path": path, "content": truncateRunes(content, 100000)}, "Dosya yazılacak: "+truncateRunes(path, 200))
		a.log.Info("approval created", "id", id, "tool", "write_file")
		return "onay gerekli id=" + id + ": dosyaya yazmak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "search_files":
		pattern := strings.TrimSpace(get("pattern"))
		if pattern == "" {
			return "", fmt.Errorf("pattern required")
		}
		out, err := SearchFiles(get("dir"), pattern)
		if err != nil {
			return "", err
		}
		return out, nil
	case "open_file":
		path := strings.TrimSpace(get("path"))
		if path == "" {
			return "", fmt.Errorf("path required")
		}
		if _, err := resolveSandbox(path); err != nil {
			return "", err
		}
		id := a.approvals.Create(sessionID, "open_file", map[string]string{"path": path}, "Dosya açılacak: "+truncateRunes(path, 200))
		a.log.Info("approval created", "id", id, "tool", "open_file")
		return "onay gerekli id=" + id + ": dosyayi acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "get_clipboard":
		out, err := GetClipboard()
		if err != nil {
			return "", err
		}
		return out, nil
	case "set_clipboard":
		text := strings.TrimSpace(truncateRunes(get("text"), 10000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		id := a.approvals.Create(sessionID, "set_clipboard", map[string]string{"text": text}, "Panoya kopyalanacak: "+truncateRunes(text, 160))
		a.log.Info("approval created", "id", id, "tool", "set_clipboard")
		return "onay gerekli id=" + id + ": panoya kopyalamak icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "send_notification":
		title := strings.TrimSpace(truncateRunes(get("title"), 100))
		body := strings.TrimSpace(truncateRunes(get("body"), 500))
		if title == "" || body == "" {
			return "", fmt.Errorf("title and body required")
		}
		id := a.approvals.Create(sessionID, "send_notification", map[string]string{"title": title, "body": body}, "Bildirim gösterilecek: "+title)
		a.log.Info("approval created", "id", id, "tool", "send_notification")
		return "onay gerekli id=" + id + ": bildirim gostermek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "get_volume":
		out, err := GetVolume()
		if err != nil {
			return "", err
		}
		return out, nil
	case "set_volume":
		var level int
		switch v := args["level"].(type) {
		case float64:
			level = int(v)
		case string:
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return "", fmt.Errorf("invalid level")
			}
			level = n
		default:
			return "", fmt.Errorf("level required")
		}
		if level < 0 || level > 100 {
			return "", fmt.Errorf("level must be 0-100")
		}
		id := a.approvals.Create(sessionID, "set_volume", map[string]string{"level": strconv.Itoa(level)}, fmt.Sprintf("Ses seviyesi ayarlanacak: %d", level))
		a.log.Info("approval created", "id", id, "tool", "set_volume")
		return "onay gerekli id=" + id + ": ses seviyesini degistirmek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "lock_screen":
		id := a.approvals.Create(sessionID, "lock_screen", map[string]string{}, "Ekran kilitlenecek")
		a.log.Info("approval created", "id", id, "tool", "lock_screen")
		return "onay gerekli id=" + id + ": ekrani kilitlemek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "get_processes":
		out, err := TopProcesses()
		if err != nil {
			return "", err
		}
		return out, nil
	case "get_weather":
		out, err := GetWeather(ctx, get("city"))
		if err != nil {
			return "", err
		}
		return out, nil
	case "get_public_ip":
		out, err := GetPublicIP(ctx)
		if err != nil {
			return "", err
		}
		return out, nil
	case "calculate":
		if strings.TrimSpace(get("expression")) == "" {
			return "", fmt.Errorf("expression required")
		}
		out, err := Calculate(get("expression"))
		if err != nil {
			return "", err
		}
		return out, nil
	case "web_search":
		query := strings.TrimSpace(truncateRunes(get("query"), 300))
		if query == "" {
			return "", fmt.Errorf("query required")
		}
		out, err := WebSearch(ctx, a.cfg.SynapicAPIKey, query)
		if err != nil {
			return "", err
		}
		return out, nil
	case "schedule_task":
		t := ScheduledTask{
			Cron:   strings.TrimSpace(truncateRunes(get("cron"), 64)),
			Prompt: strings.TrimSpace(truncateRunes(get("prompt"), 2000)),
			Name:   truncateRunes(strings.TrimSpace(get("name")), 100),
		}
		if t.Cron == "" || t.Prompt == "" {
			return "", fmt.Errorf("cron and prompt required")
		}
		id, err := a.sched.Add(t)
		if err != nil {
			return "", err
		}
		return "scheduled id=" + id, nil
	case "list_scheduled_tasks":
		b, _ := json.Marshal(a.sched.List())
		return string(b), nil
	case "cancel_scheduled_task":
		id := strings.TrimSpace(get("id"))
		if !validID(id) {
			return "not found", fmt.Errorf("task not found")
		}
		if a.sched.Cancel(id) {
			return "cancelled", nil
		}
		return "not found", fmt.Errorf("task not found")
	case "send_telegram_message":
		if a.cfg.TelegramBotToken == "" || a.cfg.TelegramChatID == "" {
			return "", fmt.Errorf("telegram not configured: TELEGRAM_BOT_TOKEN ve TELEGRAM_CHAT_ID .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		id := a.approvals.Create(sessionID, "send_telegram_message", map[string]string{"text": text}, "Telegram mesajı gönderilecek: "+truncateRunes(text, 160))
		a.log.Info("approval created", "id", id, "tool", "send_telegram_message")
		return "onay gerekli id=" + id + ": telegram mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "send_slack_message":
		if a.cfg.SlackBotToken == "" || a.cfg.SlackChannelID == "" {
			return "", fmt.Errorf("slack not configured: SLACK_BOT_TOKEN ve SLACK_CHANNEL_ID .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		id := a.approvals.Create(sessionID, "send_slack_message", map[string]string{"text": text}, "Slack mesajı gönderilecek: "+truncateRunes(text, 160))
		a.log.Info("approval created", "id", id, "tool", "send_slack_message")
		return "onay gerekli id=" + id + ": slack mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	case "send_discord_message":
		if a.cfg.DiscordWebhook == "" {
			return "", fmt.Errorf("discord not configured: DISCORD_WEBHOOK_URL .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		id := a.approvals.Create(sessionID, "send_discord_message", map[string]string{"text": text}, "Discord mesajı gönderilecek: "+truncateRunes(text, 160))
		a.log.Info("approval created", "id", id, "tool", "send_discord_message")
		return "onay gerekli id=" + id + ": discord mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", nil
	}
	return "", fmt.Errorf("unknown tool: %s", tc.Function.Name)
}

func (a *Agent) ExecuteApproval(ctx context.Context, ap *Approval) (string, error) {
	switch ap.Tool {
	case "open_url":
		target, ok := validateURL(ap.Args["url"])
		if !ok {
			return "", fmt.Errorf("invalid url")
		}
		return a.browser.OpenURL(ctx, target, "")
	case "open_app":
		return OpenApp(ctx, ap.Args["name"])
	case "run_command":
		return RunCommand(ctx, ap.Args["command"])
	case "write_file":
		return WriteFileContent(ap.Args["path"], ap.Args["content"])
	case "open_file":
		return OpenFilePath(ctx, ap.Args["path"])
	case "set_clipboard":
		return SetClipboard(ctx, ap.Args["text"])
	case "send_notification":
		return SendNotification(ctx, ap.Args["title"], ap.Args["body"])
	case "set_volume":
		n, err := strconv.Atoi(strings.TrimSpace(ap.Args["level"]))
		if err != nil {
			return "", fmt.Errorf("invalid level")
		}
		return SetVolume(ctx, n)
	case "lock_screen":
		return LockScreen(ctx)
	case "send_telegram_message":
		if a.cfg.TelegramBotToken == "" || a.cfg.TelegramChatID == "" {
			return "", fmt.Errorf("telegram not configured: TELEGRAM_BOT_TOKEN ve TELEGRAM_CHAT_ID .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(ap.Args["text"], 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		if err := SendTelegramMessage(ctx, a.cfg.TelegramBotToken, a.cfg.TelegramChatID, text); err != nil {
			return "", err
		}
		return "sent", nil
	case "send_slack_message":
		if a.cfg.SlackBotToken == "" || a.cfg.SlackChannelID == "" {
			return "", fmt.Errorf("slack not configured: SLACK_BOT_TOKEN ve SLACK_CHANNEL_ID .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(ap.Args["text"], 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		if err := SendSlackMessage(ctx, a.cfg.SlackBotToken, a.cfg.SlackChannelID, text); err != nil {
			return "", err
		}
		return "sent", nil
	case "send_discord_message":
		if a.cfg.DiscordWebhook == "" {
			return "", fmt.Errorf("discord not configured: DISCORD_WEBHOOK_URL .env dosyasinda tanimli degil")
		}
		if err := SendDiscordMessage(ctx, a.cfg.DiscordWebhook, ap.Args["text"]); err != nil {
			return "", err
		}
		return "sent", nil
	}
	return "", fmt.Errorf("unknown tool: %s", ap.Tool)
}
