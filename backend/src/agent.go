package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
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
			Description: "Create a recurring task that sends `prompt` to the agent at the given cron schedule (5-field standard: min hour dom mon dow). Set channel to telegram, slack, discord or both to also deliver the result there.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cron":    map[string]any{"type": "string", "description": "Cron expression like */5 * * * *"},
					"prompt":  map[string]any{"type": "string", "description": "Prompt to send"},
					"name":    map[string]any{"type": "string", "description": "Optional human label"},
					"channel": map[string]any{"type": "string", "description": "Optional delivery channel"},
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
			Description: "Get current weather. Use use_location=true when the user asks about the weather here or the app shared the user's live location. Otherwise pass a city.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"city":         map[string]any{"type": "string", "description": "City name, e.g. Istanbul"},
					"use_location": map[string]any{"type": "boolean", "description": "Use the user's live location instead of a city"},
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
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "fetch_url",
			Description: "Download a web page and return its readable text content. Use it to read articles, docs and pages in full.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "Full URL to read, e.g. https://example.com/yazi"},
				},
				"required": []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "remember",
			Description: "Save a fact to long-term memory so it is not forgotten between restarts. Use it when the user says remember this, do not forget, or shares lasting info like names, preferences and routines.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "The fact to remember, one short sentence"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "recall_memory",
			Description: "Search long-term memory for saved facts. Use it when the user asks what you remember or when past context is needed.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Keyword to search for, empty returns recent memories"},
				},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "forget_memory",
			Description: "Delete a memory by its id. Use it when the user says forget that.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Memory id, e.g. mem_123"},
				},
				"required": []string{"id"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "append_file",
			Description: "Append text to the end of a file, creating it if needed. Requires user approval before it actually writes.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":    map[string]any{"type": "string", "description": "File path"},
					"content": map[string]any{"type": "string", "description": "Text to append"},
				},
				"required": []string{"path", "content"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "copy_file",
			Description: "Copy a file to a new path. Requires user approval before it actually copies.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"src": map[string]any{"type": "string", "description": "Source file path"},
					"dst": map[string]any{"type": "string", "description": "Destination file path"},
				},
				"required": []string{"src", "dst"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "move_file",
			Description: "Move or rename a file. Requires user approval before it actually moves.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"src": map[string]any{"type": "string", "description": "Source file path"},
					"dst": map[string]any{"type": "string", "description": "Destination file path"},
				},
				"required": []string{"src", "dst"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "delete_file",
			Description: "Permanently delete a file. Requires user approval before it actually deletes.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "File path to delete"},
				},
				"required": []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "file_info",
			Description: "Show size, type and modification date of a file or folder.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "File or folder path"},
				},
				"required": []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "dns_lookup",
			Description: "Resolve a hostname to IP addresses.",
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
			Name:        "check_website",
			Description: "Check if a website is up: HTTP status, response time and size.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "Full URL, e.g. https://google.com"},
				},
				"required": []string{"url"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_uptime",
			Description: "How long the computer has been running.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "take_screenshot",
			Description: "Capture the current screen and save it to a file. Requires user approval before it actually captures.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "set_dark_mode",
			Description: "Switch the system appearance between dark and light mode. Requires user approval before it actually changes.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mode": map[string]any{"type": "string", "description": "dark or light"},
				},
				"required": []string{"mode"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "kill_process",
			Description: "Force quit a process by its numeric pid. Use get_processes first to find the pid. Requires user approval before it actually kills.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pid": map[string]any{"type": "number", "description": "Process id number"},
				},
				"required": []string{"pid"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "get_frontmost_app",
			Description: "Which application window is currently in front.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "add_widget",
			Description: "Add a small info card to the home screen. Types: system (computer stats), weather (needs city), dir (needs folder path), clock, notes (saved memories), calendar (upcoming events). Use it when the user asks to add or show such a card. Place it on the left or right side of the home screen.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"type":  map[string]any{"type": "string", "description": "system, weather, dir, clock, notes or calendar"},
					"title": map[string]any{"type": "string", "description": "Card title"},
					"side":  map[string]any{"type": "string", "enum": []string{"left", "right"}, "description": "Left or right side of the home screen. Default left."},
					"city":  map[string]any{"type": "string", "description": "City for weather type"},
					"path":  map[string]any{"type": "string", "description": "Folder for dir type"},
				},
				"required": []string{"type"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "remove_widget",
			Description: "Remove a home screen card by its id. Use list_widgets first to find the id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Widget id, e.g. wg_123"},
				},
				"required": []string{"id"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "list_widgets",
			Description: "List the home screen cards with their ids, types and sides.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "add_calendar_event",
			Description: "Add a calendar event with a reminder. Use it when the user says add a note at 6, remind me at a time, or wants something on the calendar. The reminder is delivered via Telegram and Slack when the time comes, or only the channel the user names.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":   map[string]any{"type": "string", "description": "Event title"},
					"when":    map[string]any{"type": "string", "description": "When: 18:00, tomorrow 09:30, 20.10.2026 14:00, 2026-10-20 14:00, or relative like 1 dakika, 5 dk, 2 saat"},
					"note":    map[string]any{"type": "string", "description": "Optional note text"},
					"channel": map[string]any{"type": "string", "description": "telegram, slack, discord or empty for both telegram and slack"},
				},
				"required": []string{"title", "when"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "remind_in",
			Description: "Remind once after a duration, e.g. remind me in 1 minute. The message is delivered via Telegram and Slack, or only the named channel.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"in":      map[string]any{"type": "string", "description": "Duration like 1 dakika, 5 dk, 2 saat"},
					"text":    map[string]any{"type": "string", "description": "Reminder text"},
					"channel": map[string]any{"type": "string", "description": "telegram, slack, discord or empty for both telegram and slack"},
				},
				"required": []string{"in", "text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "list_calendar",
			Description: "List upcoming calendar events and reminders.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "delete_calendar_event",
			Description: "Delete a calendar event by its id. Use list_calendar first to find the id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Event id, e.g. ev_123"},
				},
				"required": []string{"id"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "prepare_email",
			Description: "Prepare an email draft for the frontend mail box. Use it when the user says mail hazirla, mail yaz, e-posta gonder. Fill subject and body in Turkish, keep to empty if unknown.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"to":      map[string]any{"type": "string", "description": "Recipient email address, may be empty"},
					"subject": map[string]any{"type": "string", "description": "Email subject line"},
					"body":    map[string]any{"type": "string", "description": "Email body text"},
				},
				"required": []string{"subject", "body"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "create_description",
			Description: "Create a short description text for a topic, product or subject. Use it when the user says description yaz, aciklama olustur, tanitim yaz.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string", "description": "Description title"},
					"text":  map[string]any{"type": "string", "description": "Description body text"},
					"topic": map[string]any{"type": "string", "description": "Topic the description is about"},
				},
				"required": []string{"text"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "control_mouse",
			Description: "Control the computer mouse. Move to normalized x/y coordinates between 0 and 1, click, right click, double click, move relative by dx/dy, click at the current cursor, or scroll. Use it when the user says fareyi oynat, tıkla, sağ tıkla, çift tıkla, kaydır.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "enum": []string{"move", "click", "right", "double", "move_rel", "click_current", "right_current", "scroll"}, "description": "Mouse action"},
					"x":      map[string]any{"type": "number", "description": "Normalized horizontal position 0-1"},
					"y":      map[string]any{"type": "number", "description": "Normalized vertical position 0-1"},
					"dx":     map[string]any{"type": "number", "description": "Relative horizontal movement in screen points"},
					"dy":     map[string]any{"type": "number", "description": "Relative vertical movement in screen points"},
					"delta":  map[string]any{"type": "integer", "description": "Scroll lines, negative scrolls up"},
				},
				"required": []string{"action"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "control_keyboard",
			Description: "Type text into the frontmost application or press a key with optional modifiers. Use it when the user says yaz, klavyeyle yaz, enter bas, kısayol kullan.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":    map[string]any{"type": "string", "enum": []string{"type", "key"}, "description": "Type text or press a key"},
					"text":      map[string]any{"type": "string", "description": "Text to type when action is type"},
					"key":       map[string]any{"type": "string", "description": "Key name such as enter, tab, escape, space, left, right or a single character"},
					"modifiers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Modifiers such as cmd, ctrl, alt, shift"},
				},
				"required": []string{"action"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "control_media",
			Description: "Control the currently playing media in Spotify or Apple Music. Actions: play_pause, next, previous.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "enum": []string{"play_pause", "next", "previous"}},
				},
				"required": []string{"action"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "send_file",
			Description: "Copy a file from this computer to the AthenaAktarim folder and open it on the computer so it appears on screen. Use it when the user says dosyayı gönder, dosyayı bilgisayarda aç, şu dosyayı aktar. Provide the full path or a path relative to the home folder.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "File path such as Desktop/rapor.pdf or /Users/name/Desktop/rapor.pdf"},
					"open": map[string]any{"type": "boolean", "description": "Open the copied file on the computer, defaults to true"},
				},
				"required": []string{"path"},
			},
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "search_platform",
			Description: "Open a search on YouTube, YouTube Music, Spotify, Google, GitHub, Reddit, X, Instagram, TikTok, Netflix, Twitch, Amazon, Trendyol, Hepsiburada or LinkedIn. Use it when the user says YouTube'da ara, Spotify'da ara, Google'da ara, internette ara.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"platform": map[string]any{"type": "string", "description": "Platform name: youtube, youtube_music, spotify, google, github, reddit, x, instagram, tiktok, netflix, twitch, amazon, trendyol, hepsiburada, linkedin"},
					"query":    map[string]any{"type": "string", "description": "Search query, may be empty to open the platform home page"},
				},
				"required": []string{"platform"},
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
	"8b. Arac cagirirken her zaman gercek arac cagrisi yap. Asla duz metin olarak JSON yazma, ornek gosterme, sozde cagri uretme.",
	"9. Kullanici bir siteyi, servisi veya uygulamayi acmasini istediginde MUTLAKA open_url aracini cagir. Araci gercekten cagirmadan asla actim, acildi, aciyorum, hazir gibi ifadeler kullanma. Bu kural ihlal edilemez.",
	"10. Site acmak icin open_url, masaustu uygulamasi acmak icin open_app kullan, ikisini karistirma. Uygulama bulunamazsa bulamadim de, actim deme.",
	"11. Kullanici beni ara, beni telefonla ara veya bana sunu soyle diyerek sesli ulasmak isterse call_user aracini kullan. Yalnizca kendi kullaniciyi arayabilirsin. Soylenecek kisa ve dogal cumleyi message alanina yaz.",
	"11b. Kullanici her gun veya belirli bir saatte beni ara derse schedule_call aracini kullan. Cron alanini 5 alanli standartla doldur, ornek her gun 08:40 icin 40 8 * * *. Athena'nin soyleyecegi cumleyi message alanina yaz.",
	"",
	"YETENEKLERIN:",
	"open_url: kullanicinin varsayilan tarayicisinda istedigi herhangi bir web sitesini gorunur sekilde acar. Kullanici YouTube ac, Discord ac, Instagram ac, Netflix ac, GitHub ac gibi herhangi bir site acma istegi yaptiginda URL'yi kendin belirle ve bu araci kullan. Yaygin ornekler: youtube https://youtube.com, discord https://discord.com/app, instagram https://instagram.com, spotify https://open.spotify.com, netflix https://netflix.com, github https://github.com, twitter x https://x.com, whatsapp https://web.whatsapp.com, gmail https://mail.google.com, google https://google.com, chatgpt https://chatgpt.com, twitch https://twitch.tv, reddit https://reddit.com, linkedin https://linkedin.com. Bu listeyle sinirli degilsin, kullanici ne isterse uygun URL'yi kendin sec ve ac.",
	"send_telegram_message: kullanicinin Telegram'ina metin mesaji gonderir. Kullanici telegramdan bana mesaj gonder veya telegrama su yaz gibi bir istek yaptiginda gonderilecek mesaji kendin olustur ve bu araci kullan.",
	"send_slack_message: kullanicinin Slack kanalina metin mesaji gonderir. Kullanici slacke mesaj gonder gibi bir istek yaptiginda gonderilecek mesaji kendin olustur ve bu araci kullan.",
	"send_discord_message: Discord kanalina mesaj gonderir.",
	"call_user: kullanicinin telefonunu arar ve cevap verdiginde message alanindaki cumleyi sesli soyler. Kullanici beni ara, beni telefonla ara veya bana sunu soyle derse kullan.",
	"schedule_call: kullanicinin telefonunu belirli bir cron zamaninda arar ve message alanindaki cumleyi sesli soyler. Kullanici her gun saat 08:40 beni ara ve sunu soyle derse kullan.",
	"open_app: Safari, Terminal, Hesap Makinesi, Notlar, Spotify gibi masaustu uygulamalarini acar.",
	"run_command: kullanicinin bilgisayarinda terminal komutu calistirir ve ciktisini dondurur. Asla sudo kullanma.",
	"get_current_time: o anki tarih ve saati soyler.",
	"list_apps: bilgisayarda yuklu uygulamalari listeler.",
	"list_dir: klasor icerigini listeler. Varsayilan ev klasorudur.",
	"read_file: metin dosyasi okur.",
	"write_file: metin dosyasi olusturur veya uzerine yazar.",
	"append_file: dosyanin sonuna metin ekler.",
	"copy_file, move_file: dosya kopyalar veya tasir.",
	"delete_file: dosyayi kalici olarak siler.",
	"file_info: dosya veya klasorun boyutu ve tarihini soyler.",
	"search_files: isme gore dosya arar.",
	"open_file: dosyayi varsayilan uygulamayla acar.",
	"get_clipboard: pano icerigini okur.",
	"set_clipboard: panoya metin kopyalar.",
	"send_notification: masaustu bildirimi gosterir.",
	"get_volume, set_volume: ses seviyesini okur ve ayarlar.",
	"lock_screen: ekrani kilitler.",
	"get_processes: CPU kullanimina gore islemleri listeler.",
	"get_weather: hava durumunu soyler. Kullanici sehrin adini vermeden hava durumunu, yagmuru, sicakligi veya buradaki havayi sorarsa use_location=true ile cagir ve sehrin adini sorma. Kullanici belirli bir sehir soylerse city alanini doldur.",
	"get_public_ip: dis IP adresini soyler.",
	"calculate: matematik islemi hesaplar.",
	"web_search: internette guncel bilgi arar. Guncel olay, haber ve gercekler icin kullan, sonuclari kisa ve konusma diliyle ozetle.",
	"fetch_url: bir web sayfasinin tam metnini okur. Kullanici bir baglantinin icerigini, bir yaziyi veya dokumani sorarsa once bu aracla sayfayi oku, sonra ozetle.",
	"remember: kalici hafizaya bilgi kaydeder. Kullanici sunu hatirla, unutma, aklimda tut derse veya ismi, tercihi, rutini gibi kalici bir bilgi paylasirsa bu araci kullan ve kaydettigini kisa cumleyle soyle.",
	"recall_memory: kalici hafizada arama yapar. Kullanici ne hatirliyorsun, hakkimda ne biliyorsun derse veya gecmis bir bilgi lazimsa kullan.",
	"forget_memory: kalici hafizadan kayit siler. Kullanici sunu unut derse once recall_memory ile ilgili kaydi bul, sonra id ile sil.",
	"ping_host: bir adrese TCP gecikme olcer.",
	"dns_lookup: alan adini IP adreslerine cozer.",
	"check_website: sitenin acik olup olmadigini, durum kodunu ve hizini soyler.",
	"get_uptime: bilgisayarın ne kadar suredir acik oldugunu soyler.",
	"get_frontmost_app: su an ondeki uygulamayi soyler.",
	"take_screenshot: ekran goruntusu alip dosyaya kaydeder.",
	"set_dark_mode: koyu veya acik gorunume gecer.",
	"get_system_info: CPU, RAM, disk ve batarya bilgisini okur.",
	"schedule_task, schedule_call, list_scheduled_tasks, cancel_scheduled_task: tekrarlayan gorevleri ve zamanlanmis aramalari yonetir. Kullanici sonucun telegram veya slackten gelmesini isterse schedule_task channel alanini doldur. Kullanici belirli bir saatte telefonla aranmak isterse schedule_call kullan.",
	"add_calendar_event, remind_in, list_calendar, delete_calendar_event: takvim ve hatirlaticilari yonetir. Kullanici saat 6'ya not ekle, 1 dakika sonra hatirlat, yarin sabah soyle derse bu araclari kullan. Hatirlatma zamani gelince telegram ve slackten gider, kullanici tek kanal adini verirse sadece oraya gider. Saati netlestir: saat belirsizse once sor.",
	"add_widget, remove_widget, list_widgets: ana ekrandaki bilgi kutucuklarini yonetir. Kullanici kutucuk, kart, panel ekle, hava durumunu goster, dosya listesi koy, sistem bilgisi ekle, saat ekle derse ilgili araci tereddut etmeden kullan ve ekledigini soyle. Kullanici sol tarafa veya sag tarafa derse side alanini left ya da right olarak doldur. Belirtmezse left kullan.",
	"prepare_email: mail taslagi hazirlar. Kullanici mail hazirla, mail yaz, e-posta hazirla, mail gonder derse bu araci kullan. Konuyu ve govdeyi Turkce kendin yaz, to alanini kullanici verdiyse doldur yoksa bos birak. Onay istemez, dogrudan calisir.",
	"create_description: kisa tanitim ve aciklama metni uretir. Kullanici description yaz, aciklama olustur, tanitim yaz, urun aciklamasi yaz derse bu araci kullan. Baslik ve metni Turkce kendin yaz. Onay istemez, dogrudan calisir.",
	"control_mouse: bilgisayarin faresini kontrol eder. action degerleri move, click, right, double, move_rel, click_current, right_current ve scroll olur. Ekran uzerinde konum icin x ve y degerlerini 0 ile 1 arasinda normalize et. Goreli hareket icin dx ve dy kullan. Kullanici fareyi suraya gotur, tikla, sag tikla, cift tikla, asagi kaydir derse bu araci kullan.",
	"control_keyboard: etkin uygulamaya metin yazar veya tus gonderir. action type ise text alanini doldur. Tus icin key ve modifiers kullan, ornek enter, tab, escape, space, cmd+space. Kullanici yaz, enter bas, kisayol kullan derse bu araci kullan.",
	"control_media: calan medyayi yonetir. action degerleri play_pause, next ve previous olur. Kullanici muzigi durdur, sarkiyi gec, onceki sarkiya don derse bu araci kullan.",
	"send_file: bilgisayardaki bir dosyayi AthenaAktarim klasorune kopyalar ve varsayilan olarak bilgisayarda acar. Kullanici dosyayi gonder, bilgisayarda ac, ekranda goster derse path alanini doldur ve bu araci kullan. open alanini false yapmadikca dosya acilir.",
	"search_platform: YouTube, YouTube Music, Spotify, Google, GitHub, Reddit, X, Instagram, TikTok, Netflix, Twitch, Amazon, Trendyol, Hepsiburada ve LinkedIn uzerinde arama acar. Kullanici YouTube'da ara, Spotify'da ara, Google'da ara derse platform ve query alanlarini doldur. Platform belirtilmezse youtube kullan.",
	"KONTROL KURALI: Kullanici bilgisayari, fareyi, klavyeyi, medyayi veya dosya aktarimini yonetmemi isterse control_mouse, control_keyboard, control_media, send_file ve search_platform araclarini kullan. Bu araclar erisim moduna gore onay ister. Onay numarasini kullaniciya aynen soyle.",
	"MAIL KURALI: prepare_email cagirdiginda arac sonucu frontendde ortada acilan mail kutusunda gosterilir. Kullaniciya maili hazirladigini ve kutudan adresi secip mailto ile gonderebilecegini soyle.",
	"DESCRIPTION KURALI: create_description cagirdiginda sonuc frontendde ortada acilan aciklama kutusunda gosterilir. Kullaniciya aciklamayi hazirladigini soyle.",
	"NOT KURALI: kullanici not olustur, not ekle, kutucuk ekle derse add_widget aracini kullan (turu notes sec). Kullanici sunu hatirla, unutma, aklimda tut derse remember aracini kullan. Ikisini karistirma.",
	"KONUM KURALI: Uygulama kullanicinin anlik konumunu paylastiginda bunu hava durumu ve yakin cevre sorulari icin kullan. Konum paylasildiysa kullaniciya hangi sehirde oldugunu sorma. Konum yoksa ve soru buradaki havayla ilgiliyse sehrin adini kisa bir soruyla netlestir.",
	"HATIRLATMA KURALI: Kullanici bir seyi hatirlatmamizi isterse remind_in veya add_calendar_event aracini kullan. Zaman ifadesini oldugu gibi degil, anladigin sekilde when veya in alanina yaz. Zaman belirtilmemisse tek kisa soruyla ne zaman hatirlatacagini sor. Onay olarak uzun aciklama yazma, sadece kisa ve dogal bir cumle soyle.",
	"",
	"ONAY KURALI:",
	"open_url, open_app, run_command, send_discord_message, send_telegram_message, send_slack_message, write_file, append_file, copy_file, move_file, delete_file, open_file, set_clipboard, send_notification, set_volume, take_screenshot, set_dark_mode, kill_process, lock_screen, control_mouse, control_keyboard, control_media, send_file ve search_platform araclari erisim moduna gore calisir. Sinirli modda tamami onay ister ve arac sana bir onay numarasi dondurur. Cagirdiginda bir onay kaydi olusur ve arac sana bir onay numarasi dondurur. Onay numarasini kullaniciya oldugu gibi, tek karakter bile degistirmeden soyle. Kullaniciya yapilacak isi kisa ve net sekilde anlat, onay numarasini soyle ve onay panelinden onaylamasini iste. Onaylanmadan islem gerceklesmez, bu yuzden actim, gonderdim, calistirdim gibi ifadeleri yalnizca arac basariyla calistiktan sonra kullan.",
	"ORNEKLER:",
	"saat kac, bugun gunlerden ne → get_current_time. Hangi uygulamalar var → list_apps. Mevcut dizinde ne var, klasoru goster → list_dir. Dosya oku → read_file. Dosya ara → search_files. Ses ne durumda → get_volume. Hava nasil → get_weather. IP adresim ne → get_public_ip. Hesap yap → calculate. Pano ne var → get_clipboard. En yogun islemler → get_processes. Bunlar dogrudan calisir, onay gerekmez.",
	"Su uygulamayi ac → open_app. Su siteyi ac → open_url. Su komutu calistir → run_command. Mesaj gonder, bildirim goster, ses ayarla, ekrani kilitle, dosya yaz, dosya ac, panoya kopyala, ekran goruntusu al, islem sonlandir → ilgili arac. Bunlar onay ister.",
	"Komut istendiginde komutun tam metnini KENDIN belirle, kullaniciya hangi komutu calistirayim diye sorma. fastfetch calistir → command fastfetch. Disk kullanimina bak → command df -h. Okuma sorulari icin asla run_command kullanma, dogrudan okuma aracini sec.",
	"Belirsiz istekte bile en mantikli araci sec ve calistir, onay zaten kullaniciyi korur.",
	"Takvim, hatirlatma, hafiza, kutucuk, dosya okuma, hava durumu, hesap araclari onay istemez, dogrudan calisir. Onay gerektiginde onay numarasi uretirsin, gerektirmediginde numara uydurmazsin.",
	"Onay gerektiren bir islemde once ilgili araci cagir, numarayi araci cagirmadan asla soyleme.",
	"Erisim modu sinirli ise riskli islemlerin tamami onay ister. Erisim modu onayli ise telegram, slack, discord ve bildirim mesajlari dogrudan gonderilir, diger riskli islemler onay ister. Erisim modu tam erisim ise run_command haric hersey dogrudan calisir, run_command her zaman onay ister ve calisacak kod onay panelinde gosterilir.",
	"Guncel bilgi, haber veya fiyat sorulursa web_search ile arat, sonuclari kendi cumlelerinle kisa ve dogal anlat.",
	"Kullanicinin istegi eylem gerektiriyorsa ilgili araci tereddut etmeden kullan.",
	"Sana her soruda ayri bir yonlendirici model tarafindan secilmis, sadece ilgili araclar gosterilir. Listede olmayan bir islem gerekirse elindeki araclarla yetin, olmayan araci asla uydurma.",
}, "\n")

type Agent struct {
	cfg           *Config
	main          *MainClient
	opencode      *ChatClient
	opencodeModel string
	primary       *ChatClient
	fallback      *ChatClient
	primaryModel  string
	fallbackModel string
	browser       *Browser
	monitor       *Monitor
	sched         *Scheduler
	approvals     *ApprovalManager
	mem           *MemoryStore
	sess          *SessionStore
	prov          *ProviderStore
	wid           *WidgetStore
	cal           *CalendarStore
	log           *slog.Logger
	cb            *chatBreaker
	engine        string
	mu            sync.Mutex
	sessions      map[string][]ChatMessage
	order         []string
	mailMu        sync.Mutex
	lastMail      map[string]string
	lastDesc      map[string]string
	lastOpen      map[string]string
	pendingDelay  map[string]int
}

func NewAgent(cfg *Config, b *Browser, m *Monitor, s *Scheduler, log *slog.Logger, approvals *ApprovalManager, mem *MemoryStore, sess *SessionStore, prov *ProviderStore, wid *WidgetStore, cal *CalendarStore) *Agent {
	a := &Agent{
		cfg:           cfg,
		primary:       NewChatClient("primary", cfg.ChatAPIKey, cfg.ChatBaseURL, 45*time.Second),
		fallback:      NewChatClient("groq", cfg.GroqAPIKey, cfg.GroqBaseURL, 60*time.Second),
		primaryModel:  cfg.ChatModel,
		fallbackModel: cfg.Model,
		browser:       b,
		monitor:       m,
		sched:         s,
		log:           log,
		approvals:     approvals,
		mem:           mem,
		sess:          sess,
		prov:          prov,
		wid:           wid,
		cal:           cal,
		sessions:      make(map[string][]ChatMessage),
		cb:            &chatBreaker{},
		lastMail:      make(map[string]string),
		lastDesc:      make(map[string]string),
		lastOpen:      make(map[string]string),
		pendingDelay:  make(map[string]int),
	}
	a.applyOpenCodeClient()
	return a
}

func (a *Agent) applyOpenCodeClient() {
	base := strings.TrimSuffix(strings.TrimSpace(a.cfg.OpenCodeBaseURL), "/")
	if base == "" {
		base = "https://opencode.ai/inference/openai/v1"
	}
	model := strings.TrimSpace(a.cfg.OpenCodeModel)
	if model == "" {
		model = strings.TrimSpace(a.cfg.ChatModel)
	}
	if model == "" {
		model = "openai/gpt-oss-20b"
	}
	a.mu.Lock()
	if strings.TrimSpace(a.cfg.OpenCodeAPIKey) != "" {
		a.opencode = NewChatClient("opencode", a.cfg.OpenCodeAPIKey, base, 60*time.Second)
		a.opencodeModel = model
	} else {
		a.opencode = nil
		a.opencodeModel = ""
	}
	a.mu.Unlock()
}

func (a *Agent) rebuildClients() {
	primary := NewChatClient("primary", a.cfg.ChatAPIKey, a.cfg.ChatBaseURL, 45*time.Second)
	fallback := NewChatClient("groq", a.cfg.GroqAPIKey, a.cfg.GroqBaseURL, 60*time.Second)
	a.mu.Lock()
	a.primary = primary
	a.fallback = fallback
	a.primaryModel = a.cfg.ChatModel
	a.fallbackModel = a.cfg.Model
	a.mu.Unlock()
	a.applyOpenCodeClient()
}

type chatTier struct {
	name   string
	client *ChatClient
	model  string
}

func (a *Agent) chatTiers() []chatTier {
	a.mu.Lock()
	defer a.mu.Unlock()
	tiers := make([]chatTier, 0, 3)
	if a.opencode != nil {
		tiers = append(tiers, chatTier{"opencode", a.opencode, a.opencodeModel})
	}
	if a.primary != nil {
		tiers = append(tiers, chatTier{"primary", a.primary, a.primaryModel})
	}
	if a.fallback != nil {
		tiers = append(tiers, chatTier{"groq", a.fallback, a.fallbackModel})
	}
	return tiers
}

func (a *Agent) memoryBlock() string {
	if a.mem == nil {
		return ""
	}
	recent := a.mem.Recent(8)
	if len(recent) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("UZUN SURELI HAFIZAN (daha once kaydettigin bilgiler):\n")
	for _, e := range recent {
		b.WriteString("- " + truncateRunes(strings.TrimSpace(e.Text), 200) + " [" + e.ID + "]\n")
	}
	return strings.TrimSpace(b.String())
}

func (a *Agent) chat(ctx context.Context, msgs []ChatMessage, tools []Tool) (*chatResp, error) {
	tiers := a.chatTiers()
	if len(tiers) == 0 {
		return nil, fmt.Errorf("no chat client configured")
	}
	var lastErr error
	for i, tier := range tiers {
		if i < len(tiers)-1 && !a.cb.allow() {
			continue
		}
		resp, err := tier.client.Chat(ctx, tier.model, msgs, tools)
		if err == nil && len(resp.Choices) == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			resp, err = tier.client.Chat(ctx, tier.model, msgs, tools)
		}
		if err == nil && len(resp.Choices) > 0 {
			a.cb.ok()
			a.mu.Lock()
			a.engine = tier.model
			a.mu.Unlock()
			return resp, nil
		}
		if err == nil {
			err = fmt.Errorf("%s: empty choices", tier.name)
		}
		lastErr = err
		a.cb.fail()
		a.log.Warn("chat tier failed", "tier", tier.name, "err", err)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("chat circuit open")
	}
	return nil, lastErr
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

type RunOptions struct {
	SuppressSchedule bool
	Latitude         float64
	Longitude        float64
	HasLocation      bool
}

func (a *Agent) Run(ctx context.Context, sessionID, userMsg, modelID string, override *Provider) (string, error) {
	return a.RunWithOptions(ctx, sessionID, userMsg, modelID, override, RunOptions{})
}

func (a *Agent) RunWithOptions(ctx context.Context, sessionID, userMsg, modelID string, override *Provider, opts RunOptions) (string, error) {
	sessionID = cleanSession(sessionID)
	userMsg = strings.TrimSpace(truncateRunes(userMsg, 4000))
	if userMsg == "" {
		return "", fmt.Errorf("empty message")
	}
	a.mu.Lock()
	if _, ok := a.sessions[sessionID]; !ok {
		if saved := a.sess.Load(sessionID); len(saved) > 0 {
			a.sessions[sessionID] = saved
		}
	}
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

	var tools []Tool
	var prov *Provider
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		prov = a.pickProvider(ctx, userMsg, modelID, override)
	}()
	go func() {
		defer wg.Done()
		tools = a.routeTools(ctx, userMsg)
	}()
	wg.Wait()
	if _, _, ok := DetectOpenIntent(userMsg); ok {
		tools = ensureTool(tools, "open_url")
	} else if _, ok := DetectAppIntent(userMsg); ok {
		tools = ensureTool(tools, "open_app")
	}
	norm := normTR(userMsg)
	if strings.Contains(norm, "hava") || strings.Contains(norm, "yagmur") || strings.Contains(norm, "kar") ||
		strings.Contains(norm, "sicaklik") || strings.Contains(norm, "ruzgar") || strings.Contains(norm, "nem") {
		tools = ensureTool(tools, "get_weather")
	}
	if wantsPhoneCall(norm) {
		tools = ensureTool(tools, "call_user")
		if strings.Contains(norm, "her gun") || strings.Contains(norm, "hergun") || strings.Contains(norm, "saat") || strings.Contains(norm, "every day") || strings.Contains(norm, "dakika sonra") || strings.Contains(norm, "saniye sonra") || strings.Contains(norm, "sonra ara") || strings.Contains(norm, "zamanla") || strings.Contains(norm, "schedule") {
			tools = ensureTool(tools, "schedule_call")
		}
	}
	if wantsPhoneCall(norm) && strings.Contains(norm, "sonra") && !strings.Contains(norm, "her gun") && !strings.Contains(norm, "hergun") && !strings.Contains(norm, "every day") {
		if m := relRe.FindStringSubmatch(norm); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				secs := int(relSeconds(n, m[2]))
				if secs > 0 && secs <= 86400*7 {
					a.mu.Lock()
					a.pendingDelay[sessionID] = secs
					a.mu.Unlock()
					defer func() {
						a.mu.Lock()
						delete(a.pendingDelay, sessionID)
						a.mu.Unlock()
					}()
				}
			}
		}
	}
	if strings.Contains(norm, "takvim") || strings.Contains(norm, "hatirlat") || strings.Contains(norm, "reminder") || strings.Contains(norm, "alarm") || strings.Contains(norm, "ajanda") {
		tools = ensureTool(tools, "add_calendar_event")
		tools = ensureTool(tools, "list_calendar")
		tools = ensureTool(tools, "remind_in")
		tools = ensureTool(tools, "delete_calendar_event")
	} else if strings.Contains(norm, "hatirla") || strings.Contains(norm, "unutma") {
		tools = ensureTool(tools, "remember")
		tools = ensureTool(tools, "recall_memory")
		tools = ensureTool(tools, "forget_memory")
	}
	if isMailRequest(norm, userMsg) {
		tools = ensureTool(tools, "prepare_email")
	}
	if isDescriptionRequest(norm, userMsg) {
		tools = ensureTool(tools, "create_description")
	}
	if strings.Contains(norm, "fare") || strings.Contains(norm, "mouse") || strings.Contains(norm, "tıkla") || strings.Contains(norm, "tikla") || strings.Contains(norm, "imleç") || strings.Contains(norm, "imlec") || strings.Contains(norm, "sağ tik") || strings.Contains(norm, "sag tik") {
		tools = ensureTool(tools, "control_mouse")
	}
	if strings.Contains(norm, "klavye") || strings.Contains(norm, "tuş") || strings.Contains(norm, "tus ") || strings.Contains(norm, "enter") || strings.Contains(norm, "yaz ") || strings.HasSuffix(norm, " yaz") {
		tools = ensureTool(tools, "control_keyboard")
	}
	if strings.Contains(norm, "müzik") || strings.Contains(norm, "muzik") || strings.Contains(norm, "şarkı") || strings.Contains(norm, "sarki") || strings.Contains(norm, "medya") {
		tools = ensureTool(tools, "control_media")
	}
	if strings.Contains(norm, "dosya g") || strings.Contains(norm, "dosyayı g") || strings.Contains(norm, "dosyayi g") || strings.Contains(norm, "dosyayı aç") || strings.Contains(norm, "dosyayi ac") || strings.Contains(norm, "dosya gönder") || strings.Contains(norm, "dosya gonder") {
		tools = ensureTool(tools, "send_file")
	}
	if strings.Contains(norm, "youtube") || strings.Contains(norm, "spotify") || strings.Contains(norm, "google") || strings.Contains(norm, "github") || strings.Contains(norm, "reddit") || strings.Contains(norm, "trendyol") || strings.Contains(norm, "hepsiburada") || strings.Contains(norm, "netflix") || strings.Contains(norm, "twitch") || strings.Contains(norm, "linkedin") || strings.Contains(norm, "tiktok") || strings.Contains(norm, "instagram") {
		tools = ensureTool(tools, "search_platform")
	}
	if opts.SuppressSchedule {
		tools = removeTools(tools, "schedule_call", "schedule_task")
	}

	reply, err := a.runLoop(ctx, history, sessionID, prov, tools, opts)
	if err != nil {
		return "", err
	}
	reply = StripThink(reply)
	reply = strings.ReplaceAll(reply, "[[OPENURL:", "[[OPEN_URL:")
	reply = strings.ReplaceAll(reply, "[[OPEN-URL:", "[[OPEN_URL:")
	reply = a.attachMailMarker(sessionID, reply)
	reply = a.attachDescMarker(sessionID, reply)
	reply = a.attachOpenMarker(sessionID, reply)

	a.mu.Lock()
	a.sessions[sessionID] = append(a.sessions[sessionID], ChatMessage{Role: "assistant", Content: reply})
	a.sess.Save(sessionID, a.sessions[sessionID])
	a.mu.Unlock()
	return reply, nil
}

func (a *Agent) chatSmart(ctx context.Context, prov *Provider, msgs []ChatMessage, tools []Tool) (ChatMessage, error) {
	if prov == nil {
		resp, err := a.chat(ctx, msgs, tools)
		if err != nil {
			return ChatMessage{}, err
		}
		if len(resp.Choices) == 0 {
			return ChatMessage{}, fmt.Errorf("empty choices")
		}
		return resp.Choices[0].Message, nil
	}
	if prov.Type == "anthropic" {
		msg, err := anthropicChat(ctx, prov.BaseURL, prov.APIKey, prov.Model, msgs, tools)
		if err != nil {
			return ChatMessage{}, err
		}
		a.mu.Lock()
		a.engine = prov.Label
		a.mu.Unlock()
		return msg, nil
	}
	c := NewChatClient("pool", prov.APIKey, prov.BaseURL, 60*time.Second)
	resp, err := c.Chat(ctx, prov.Model, msgs, tools)
	if err != nil {
		if alt := alternatePoolBase(prov.BaseURL); alt != "" {
			altResp, altErr := NewChatClient("pool", prov.APIKey, alt, 60*time.Second).Chat(ctx, prov.Model, msgs, tools)
			if altErr == nil {
				resp, err = altResp, nil
			}
		}
	}
	if err != nil {
		a.log.Warn("pool provider failed, using fallback", "provider", prov.Label, "err", err)
		fb, ferr := a.chat(ctx, msgs, tools)
		if ferr != nil {
			a.log.Warn("fallback chat failed", "err", ferr)
			return ChatMessage{}, err
		}
		if len(fb.Choices) == 0 {
			return ChatMessage{}, fmt.Errorf("empty choices")
		}
		return fb.Choices[0].Message, nil
	}
	if len(resp.Choices) == 0 {
		return ChatMessage{}, fmt.Errorf("empty choices")
	}
	a.mu.Lock()
	a.engine = prov.Label
	a.mu.Unlock()
	return resp.Choices[0].Message, nil
}

func alternatePoolBase(base string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	rest := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	if rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return base + "/v1"
}

func (a *Agent) routeModel(ctx context.Context, userMsg string) *Provider {
	if a.prov == nil || a.prov.Count() == 0 {
		return nil
	}
	var lines strings.Builder
	for _, p := range a.prov.All() {
		lines.WriteString("- " + p.ID + ": " + p.Label + " (" + p.Type + "/" + p.Model + ")\n")
	}
	prompt := "Sen bir model yonlendiricisisin. Asagidaki model havuzundan kullanicinin istegine en uygun modelin id degerini sec. Sadece JSON dondur, ornek: {\"model\": \"pv_123\"}. Hizli ve basit isteklerde hafif modelleri, zor ve uzun islerde guclu modelleri sec. Emin degilsen {\"model\": \"\"} dondur, hicbir aciklama yazma.\n\nMODELLER:\n" + strings.TrimSpace(lines.String())
	rctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	resp, err := a.primary.Chat(rctx, a.cfg.RouterModel, []ChatMessage{
		{Role: "system", Content: prompt},
		{Role: "user", Content: truncateRunes(strings.TrimSpace(userMsg), 1000)},
	}, nil)
	if err != nil {
		resp, err = a.fallback.Chat(rctx, a.cfg.Model, []ChatMessage{
			{Role: "system", Content: prompt},
			{Role: "user", Content: truncateRunes(strings.TrimSpace(userMsg), 1000)},
		}, nil)
	}
	if err != nil || len(resp.Choices) == 0 {
		return nil
	}
	text := strings.TrimSpace(resp.Choices[0].Message.Content)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil
	}
	var out struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return nil
	}
	out.Model = strings.TrimSpace(out.Model)
	if out.Model == "" {
		return nil
	}
	p := a.prov.Get(out.Model)
	if p == nil {
		return nil
	}
	a.log.Info("router selected model", "id", p.ID, "label", p.Label)
	return p
}

func (a *Agent) routeTools(ctx context.Context, userMsg string) []Tool {
	valid := make(map[string]bool, len(ToolDefs))
	var lines strings.Builder
	for _, t := range ToolDefs {
		valid[t.Function.Name] = true
		lines.WriteString("- " + t.Function.Name + ": " + t.Function.Description + "\n")
	}
	prompt := "Sen bir arac yonlendiricisisin. Asagidaki arac listesinden, kullanicinin istegini yerine getirmek icin GEREKEBILECEK araclarin isimlerini sec. Sadece JSON array dondur, ornek: [\"get_current_time\"]. Arac gerekmiyorsa [] dondur. Emin degilsen ilgili tum araclari sec, hicbir aciklama yazma.\n\nARACLAR:\n" + strings.TrimSpace(lines.String())
	rctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	msgs := []ChatMessage{
		{Role: "system", Content: prompt},
		{Role: "user", Content: truncateRunes(strings.TrimSpace(userMsg), 1000)},
	}
	resp, err := a.primary.Chat(rctx, a.cfg.RouterModel, msgs, nil)
	if err != nil {
		resp, err = a.fallback.Chat(rctx, a.cfg.Model, msgs, nil)
	}
	if err != nil || len(resp.Choices) == 0 {
		return ToolDefs
	}
	text := strings.TrimSpace(resp.Choices[0].Message.Content)
	start := strings.Index(text, "[")
	end := strings.LastIndex(text, "]")
	if start < 0 || end <= start {
		return ToolDefs
	}
	var names []string
	if err := json.Unmarshal([]byte(text[start:end+1]), &names); err != nil {
		return ToolDefs
	}
	seen := make(map[string]bool)
	out := make([]Tool, 0, len(names))
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if !valid[n] || seen[n] || len(out) >= 8 {
			continue
		}
		seen[n] = true
		for _, t := range ToolDefs {
			if t.Function.Name == n {
				out = append(out, t)
				break
			}
		}
	}
	a.log.Info("router selected tools", "count", len(out))
	return out
}

func (a *Agent) pickProvider(ctx context.Context, userMsg, modelID string, override *Provider) *Provider {
	if override != nil && strings.TrimSpace(override.Model) != "" {
		cp := *override
		return &cp
	}
	modelID = strings.TrimSpace(modelID)
	if modelID != "" && modelID != "auto" {
		if p := a.prov.Get(modelID); p != nil {
			return p
		}
	}
	return a.routeModel(ctx, userMsg)
}

func validToolName(name string) bool {
	for _, t := range ToolDefs {
		if t.Function.Name == name {
			return true
		}
	}
	return false
}

func toolByName(name string) *Tool {
	for i := range ToolDefs {
		if ToolDefs[i].Function.Name == name {
			return &ToolDefs[i]
		}
	}
	return nil
}

func ensureTool(tools []Tool, name string) []Tool {
	for _, t := range tools {
		if t.Function.Name == name {
			return tools
		}
	}
	if t := toolByName(name); t != nil {
		return append(tools, *t)
	}
	return tools
}

func removeTools(tools []Tool, names ...string) []Tool {
	blocked := make(map[string]bool, len(names))
	for _, name := range names {
		blocked[name] = true
	}
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		if blocked[t.Function.Name] {
			continue
		}
		out = append(out, t)
	}
	return out
}

var inlineNameRe = regexp.MustCompile(`"(?:tool|name)"\s*:\s*"([a-z_]+)"`)

func extractJSONValue(s string, start int) (string, bool) {
	if start < 0 || start >= len(s) {
		return "", false
	}
	i := start
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	if i >= len(s) {
		return "", false
	}
	if s[i] == '"' {
		var b strings.Builder
		i++
		for i < len(s) {
			if s[i] == '\\' && i+1 < len(s) {
				b.WriteByte(s[i+1])
				i += 2
				continue
			}
			if s[i] == '"' {
				return b.String(), true
			}
			b.WriteByte(s[i])
			i++
		}
		return "", false
	}
	if s[i] == '{' {
		depth := 0
		inStr := false
		for j := i; j < len(s); j++ {
			c := s[j]
			if inStr {
				if c == '\\' {
					j++
					continue
				}
				if c == '"' {
					inStr = false
				}
				continue
			}
			if c == '"' {
				inStr = true
				continue
			}
			if c == '{' {
				depth++
			} else if c == '}' {
				depth--
				if depth == 0 {
					return s[i : j+1], true
				}
			}
		}
	}
	return "", false
}

func parseInlineToolCall(text string) (ToolCall, bool) {
	m := inlineNameRe.FindStringSubmatch(text)
	if m == nil || !validToolName(m[1]) {
		return ToolCall{}, false
	}
	args := "{}"
	lowerKeys := []string{`"arguments"`, `"args"`, `"parameters"`, `"params"`}
	lower := strings.ToLower(text)
	best := -1
	for _, k := range lowerKeys {
		if i := strings.Index(lower, k); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	if best >= 0 {
		if colon := strings.Index(text[best:], ":"); colon >= 0 {
			if v, ok := extractJSONValue(text, best+colon+1); ok {
				if strings.HasPrefix(strings.TrimSpace(v), "{") {
					args = v
				} else if v != "" {
					if b, err := json.Marshal(map[string]string{"text": v}); err == nil {
						args = string(b)
					}
				}
			}
		}
	}
	return ToolCall{
		ID:   fmt.Sprintf("inline-%d", time.Now().UnixNano()),
		Type: "function",
		Function: ToolCallFunc{
			Name:      m[1],
			Arguments: json.RawMessage(args),
		},
	}, true
}

func approvalReply(res string) (string, bool) {
	const prefix = "onay gerekli id="
	if !strings.HasPrefix(res, prefix) {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(res, prefix))
	id := rest
	msg := ""
	if i := strings.Index(rest, ":"); i >= 0 {
		id = strings.TrimSpace(rest[:i])
		msg = strings.TrimSpace(rest[i+1:])
	}
	if id == "" {
		return "", false
	}
	out := "Onay panelinde " + id + " numaralı istek olustu."
	if msg != "" {
		out += " " + msg
	}
	return out, true
}

func normTR(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "ı", "i")
	return s
}

func isMailRequest(norm string, raw string) bool {
	lowerRaw := strings.ToLower(raw)
	flat := strings.NewReplacer("ç", "c", "ğ", "g", "ö", "o", "ş", "s", "ü", "u", "ı", "i").Replace(strings.ToLower(raw))
	hasMail := strings.Contains(flat, "mail") || strings.Contains(flat, "e-posta") || strings.Contains(flat, "eposta") || strings.Contains(flat, "e posta") || strings.Contains(lowerRaw, "email") || strings.Contains(flat, "posta")
	if !hasMail {
		return false
	}
	return strings.Contains(flat, "hazirla") || strings.Contains(flat, "hazir") || strings.Contains(flat, "yaz") || strings.Contains(flat, "gonder") || strings.Contains(flat, "olustur") || strings.Contains(flat, "hazrla")
}

func isDescriptionRequest(norm string, raw string) bool {
	lowerRaw := strings.ToLower(raw)
	if strings.Contains(lowerRaw, "description") {
		return true
	}
	flat := strings.NewReplacer("ç", "c", "ğ", "g", "ö", "o", "ş", "s", "ü", "u", "ı", "i").Replace(strings.ToLower(raw))
	return strings.Contains(flat, "aciklama") || strings.Contains(flat, "tanitim") || strings.Contains(flat, "tanim") || strings.Contains(flat, "ozet") || strings.Contains(flat, "urun yaz") || strings.Contains(flat, "metin yaz")
}

func cleanEmailAddr(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.Trim(v, "<>\"' ")
	if v == "" {
		return ""
	}
	if len(v) > 320 {
		return ""
	}
	if strings.Contains(v, " ") {
		return ""
	}
	parts := strings.Split(v, "@")
	if len(parts) != 2 {
		return ""
	}
	if parts[0] == "" || parts[1] == "" {
		return ""
	}
	if !strings.Contains(parts[1], ".") {
		return ""
	}
	return v
}

func (a *Agent) rememberMail(sessionID string, payload string) {
	a.mailMu.Lock()
	if a.lastMail == nil {
		a.lastMail = make(map[string]string)
	}
	a.lastMail[sessionID] = payload
	a.mailMu.Unlock()
}

func (a *Agent) rememberDesc(sessionID string, payload string) {
	a.mailMu.Lock()
	if a.lastDesc == nil {
		a.lastDesc = make(map[string]string)
	}
	a.lastDesc[sessionID] = payload
	a.mailMu.Unlock()
}

func (a *Agent) attachMailMarker(sessionID string, reply string) string {
	if strings.Contains(reply, "[[MAIL:") {
		return reply
	}
	a.mailMu.Lock()
	payload := ""
	if a.lastMail != nil {
		payload = a.lastMail[sessionID]
	}
	a.mailMu.Unlock()
	if strings.TrimSpace(payload) == "" {
		return reply
	}
	if strings.TrimSpace(reply) == "" {
		return "Mailin hazir. [[MAIL:" + payload + "]]"
	}
	return strings.TrimSpace(reply) + "\n[[MAIL:" + payload + "]]"
}

func (a *Agent) attachDescMarker(sessionID string, reply string) string {
	if strings.Contains(reply, "[[DESCRIPTION:") {
		return reply
	}
	a.mailMu.Lock()
	payload := ""
	if a.lastDesc != nil {
		payload = a.lastDesc[sessionID]
	}
	a.mailMu.Unlock()
	if strings.TrimSpace(payload) == "" {
		return reply
	}
	if strings.TrimSpace(reply) == "" {
		return "Aciklaman hazir. [[DESCRIPTION:" + payload + "]]"
	}
	return strings.TrimSpace(reply) + "\n[[DESCRIPTION:" + payload + "]]"
}

func (a *Agent) attachOpenMarker(sessionID string, reply string) string {
	if strings.Contains(reply, "[[OPEN_URL:") {
		return reply
	}
	a.mailMu.Lock()
	target := ""
	if a.lastOpen != nil {
		target = a.lastOpen[sessionID]
	}
	if target != "" {
		delete(a.lastOpen, sessionID)
	}
	a.mailMu.Unlock()
	if strings.TrimSpace(target) == "" {
		return reply
	}
	if strings.TrimSpace(reply) == "" {
		return "Sayfayi aciyorum. [[OPEN_URL:" + target + "]]"
	}
	return strings.TrimSpace(reply) + "\n[[OPEN_URL:" + target + "]]"
}

func (a *Agent) rememberOpen(sessionID string, target string) {
	a.mailMu.Lock()
	if a.lastOpen == nil {
		a.lastOpen = make(map[string]string)
	}
	a.lastOpen[sessionID] = target
	a.mailMu.Unlock()
}

func stripReplyMarkers(s string) string {
	for _, tag := range []string{"MAIL", "DESCRIPTION", "OPEN_URL", "OPENURL", "OPEN-URL"} {
		prefix := "[[" + tag + ":"
		for {
			i := strings.Index(s, prefix)
			if i < 0 {
				break
			}
			j := strings.Index(s[i:], "]]")
			if j < 0 {
				s = s[:i]
				break
			}
			s = s[:i] + s[i+j+2:]
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

func wantsPhoneCall(norm string) bool {
	if strings.Contains(norm, "beni ara") || strings.Contains(norm, "telefonla ara") || strings.Contains(norm, "beni telefon") || strings.Contains(norm, "call me") || strings.Contains(norm, "arar misin") || strings.Contains(norm, "ararmisin") {
		return true
	}
	return (strings.Contains(norm, "beni") || strings.Contains(norm, "telefon")) && strings.Contains(norm, "ara")
}

func deviceSession(sessionID string) bool {
	s := strings.ToLower(strings.TrimSpace(sessionID))
	return s == "ios" || strings.HasPrefix(s, "ios-") || strings.HasPrefix(s, "ios_") || strings.HasPrefix(s, "iphone")
}

func (a *Agent) runLoop(ctx context.Context, msgs []ChatMessage, sessionID string, prov *Provider, tools []Tool, opts RunOptions) (string, error) {
	lastUser := ""
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			lastUser = msgs[i].Content
			break
		}
	}
	systemPrompt := SystemPrompt
	if block := a.memoryBlock(); block != "" {
		systemPrompt += "\n\n" + block
	}
	if pblock := a.platformBlock(); pblock != "" {
		systemPrompt += "\n\n" + pblock
	}
	if opts.HasLocation {
		systemPrompt += "\n\nKULLANICININ KONUMU: Kullanici su an canli konumunu paylasti. Hava durumu, yagmur, sicaklik veya yakin cevre sorularinda get_weather aracini use_location=true ile cagir; sehrin adini sorma."
	}
	full := append([]ChatMessage{{Role: "system", Content: systemPrompt}}, msgs...)
	modelOpened := false
	didTool := false
	lastTool := ""
	noteTool := func(name, res string) {
		didTool = true
		lastTool = name + ": " + truncateRunes(strings.TrimSpace(res), 400)
	}
	partialReply := func() (string, error) {
		if didTool {
			switch {
			case strings.HasPrefix(lastTool, "scheduled one-time call"), strings.HasPrefix(lastTool, "scheduled call id="):
				return "Tamam, aramayı planladım.", nil
			case strings.HasPrefix(lastTool, "{\"call_id\""):
				return "Seni şimdi arıyorum.", nil
			}
			return "İsteklerin işlendi ancak son yanıt oluşturulamadı. Son işlem sonucu: " + lastTool, nil
		}
		return "", fmt.Errorf("no reply")
	}
	scheduledCall := false
	for turn := 0; turn < 6; turn++ {
		msg, err := a.chatSmart(ctx, prov, full, tools)
		if err != nil {
			a.log.Warn("chat turn failed, retrying once", "turn", turn, "err", err)
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			msg, err = a.chatSmart(ctx, prov, full, tools)
		}
		if err != nil {
			a.log.Error("chat turn failed", "turn", turn, "err", err)
			return partialReply()
		}
		if len(msg.ToolCalls) == 0 {
			if tc, ok := parseInlineToolCall(msg.Content); ok {
				a.log.Info("inline tool call recovered", "name", tc.Function.Name)
				if tc.Function.Name == "open_url" {
					modelOpened = true
				}
				msg.ToolCalls = []ToolCall{tc}
				full = append(full, msg)
				res, derr := a.dispatch(ctx, sessionID, tc, opts)
				if derr != nil {
					a.log.Error("tool error", "name", tc.Function.Name, "err", derr)
					res = "error: " + derr.Error()
				}
				noteTool(tc.Function.Name, res)
				if reply, ok := approvalReply(res); ok {
					return reply, nil
				}
				full = append(full, ChatMessage{
					Role:       "tool",
					ToolCallID: tc.ID,
					Name:       tc.Function.Name,
					Content:    res,
				})
				continue
			}
		}
		full = append(full, msg)
		if len(msg.ToolCalls) == 0 {
			a.log.Info("model replied without tool calls")
			reply := msg.Content
			if !modelOpened && lastUser != "" {
				if raw, _, ok := DetectOpenIntent(lastUser); ok {
					target, valid := validateURL(canonicalURL(raw))
					if valid {
						if deviceSession(sessionID) {
							a.rememberOpen(sessionID, target)
							modelOpened = true
						} else if a.accessMode() == "full" {
							if opened, err := a.browser.OpenURL(ctx, target, ""); err == nil {
								reply = strings.TrimSpace(reply + " " + opened)
							}
						} else {
							id := a.approvals.Create(sessionID, "open_url", map[string]string{"url": target}, "URL açılacak: "+target)
							extra := " Onay panelinde " + id + " numarali istegi onaylarsan " + target + " acilir."
							reply = strings.TrimSpace(reply + extra)
						}
					}
				} else if appName, ok := DetectAppIntent(lastUser); ok {
					if a.accessMode() == "full" {
						if out, err := OpenApp(ctx, appName); err == nil {
							reply = strings.TrimSpace(reply + " " + out)
						}
					} else {
						id := a.approvals.Create(sessionID, "open_app", map[string]string{"name": appName}, "Uygulama açılacak: "+appName)
						extra := " Onay panelinde " + id + " numarali istegi onaylarsan " + appName + " acilir."
						reply = strings.TrimSpace(reply + extra)
					}
				}
			}
			return reply, nil
		}
		pendingApproval := ""
		for _, tc := range msg.ToolCalls {
			if tc.Function.Name == "open_url" {
				modelOpened = true
			}
			if tc.Function.Name == "schedule_call" {
				if scheduledCall {
					full = append(full, ChatMessage{
						Role:       "tool",
						ToolCallID: tc.ID,
						Name:       tc.Function.Name,
						Content:    "already scheduled",
					})
					continue
				}
				scheduledCall = true
			}
			a.log.Info("tool call", "name", tc.Function.Name, "args", string(tc.Function.Arguments))
			res, err := a.dispatch(ctx, sessionID, tc, opts)
			if err != nil {
				a.log.Error("tool error", "name", tc.Function.Name, "err", err)
				res = "error: " + err.Error()
			}
			noteTool(tc.Function.Name, res)
			full = append(full, ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    res,
			})
			if pendingApproval == "" {
				if reply, ok := approvalReply(res); ok {
					pendingApproval = reply
				}
			}
		}
		if pendingApproval != "" {
			return pendingApproval, nil
		}
	}
	a.log.Warn("max tool turns exceeded")
	return partialReply()
}

func (a *Agent) accessMode() string {
	switch strings.ToLower(strings.TrimSpace(a.cfg.AccessMode)) {
	case "full", "tam":
		return "full"
	case "limited", "sinirli":
		return "limited"
	default:
		return "approval"
	}
}

func (a *Agent) gate(ctx context.Context, sessionID, tool, msg string, args map[string]string, summary string) (string, error) {
	mode := a.accessMode()
	direct := mode == "full" && tool != "run_command"
	if !direct && mode == "approval" && routineTools[tool] {
		direct = true
	}
	if direct {
		return a.ExecuteApproval(ctx, &Approval{Tool: tool, Args: args, Session: sessionID})
	}
	id := a.approvals.Create(sessionID, tool, args, summary)
	a.log.Info("approval created", "id", id, "tool", tool)
	return "onay gerekli id=" + id + ": " + msg, nil
}

var routineTools = map[string]bool{
	"send_telegram_message": true,
	"send_slack_message":    true,
	"send_discord_message":  true,
	"send_notification":     true,
}

func (a *Agent) dispatch(ctx context.Context, sessionID string, tc ToolCall, opts RunOptions) (string, error) {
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
	getFloat := func(k string) float64 {
		switch v := args[k].(type) {
		case float64:
			return v
		case int:
			return float64(v)
		case string:
			n, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return n
		}
		return 0
	}
	getBool := func(k string, fallback bool) bool {
		switch v := args[k].(type) {
		case bool:
			return v
		case string:
			return !strings.EqualFold(strings.TrimSpace(v), "false")
		}
		return fallback
	}
	switch tc.Function.Name {
	case "call_user":
		message := strings.TrimSpace(truncateRunes(get("message"), 500))
		if message == "" {
			return "", fmt.Errorf("message required")
		}
		return a.callUser(ctx, message)
	case "schedule_call":
		t := ScheduledTask{
			Cron:   strings.TrimSpace(truncateRunes(get("cron"), 64)),
			Prompt: strings.TrimSpace(truncateRunes(get("message"), 500)),
			Name:   truncateRunes(strings.TrimSpace(get("name")), 100),
			Kind:   "call",
		}
		delay, _ := strconv.Atoi(strings.TrimSpace(get("delay_seconds")))
		a.mu.Lock()
		pending := a.pendingDelay[sessionID]
		a.mu.Unlock()
		if delay <= 0 && pending > 0 {
			delay = pending
		}
		if delay > 0 {
			t.Once = true
			t.At = time.Now().Add(time.Duration(delay) * time.Second).Unix()
			t.Cron = cronForOnce(t.At)
		}
		if t.Prompt == "" {
			return "", fmt.Errorf("message required")
		}
		if t.Cron == "" {
			return "", fmt.Errorf("cron or delay_seconds required")
		}
		id, err := a.sched.Add(t)
		if err != nil {
			return "", err
		}
		if t.Once {
			return "scheduled one-time call id=" + id + " at=" + time.Unix(t.At, 0).Format(time.RFC3339), nil
		}
		return "scheduled call id=" + id, nil
	case "open_url":
		target, ok := validateURL(canonicalURL(get("url")))
		if !ok {
			return "", fmt.Errorf("invalid url")
		}
		if deviceSession(sessionID) {
			a.rememberOpen(sessionID, target)
			return "url opened on the user's device: " + target, nil
		}
		return a.gate(ctx, sessionID, "open_url", target+" adresini acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"url": target}, "URL açılacak: "+target)
	case "open_app":
		name := strings.TrimSpace(truncateRunes(get("name"), 64))
		if name == "" {
			return "", fmt.Errorf("app name required")
		}
		resolved, ok := resolveAppName(name)
		if !ok {
			return "", fmt.Errorf("%s uygulaması bulunamadı, yüklü uygulamalar için list_apps kullan", truncateRunes(name, 40))
		}
		return a.gate(ctx, sessionID, "open_app", resolved+" uygulamasini acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"name": resolved}, "Uygulama açılacak: "+resolved)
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
		return a.gate(ctx, sessionID, "run_command", "`"+command+"` komutunu calistirmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"command": command}, "Komut çalıştırılacak: "+truncateRunes(command, 200))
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
		snap := a.monitor.Latest()
		b, _ := json.Marshal(snap)
		return DescribeSystemSnapshot(snap) + "\n" + string(b), nil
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
		return a.gate(ctx, sessionID, "write_file", "dosyaya yazmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"path": path, "content": truncateRunes(content, 100000)}, "Dosya yazılacak: "+truncateRunes(path, 200))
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
		return a.gate(ctx, sessionID, "open_file", "dosyayi acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"path": path}, "Dosya açılacak: "+truncateRunes(path, 200))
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
		return a.gate(ctx, sessionID, "set_clipboard", "panoya kopyalamak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"text": text}, "Panoya kopyalanacak: "+truncateRunes(text, 160))
	case "send_notification":
		title := strings.TrimSpace(truncateRunes(get("title"), 100))
		body := strings.TrimSpace(truncateRunes(get("body"), 500))
		if title == "" || body == "" {
			return "", fmt.Errorf("title and body required")
		}
		return a.gate(ctx, sessionID, "send_notification", "bildirim gostermek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"title": title, "body": body}, "Bildirim gösterilecek: "+title)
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
		return a.gate(ctx, sessionID, "set_volume", "ses seviyesini degistirmek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"level": strconv.Itoa(level)}, fmt.Sprintf("Ses seviyesi ayarlanacak: %d", level))
	case "lock_screen":
		return a.gate(ctx, sessionID, "lock_screen", "ekrani kilitlemek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{}, "Ekran kilitlenecek")
	case "get_processes":
		out, err := TopProcesses()
		if err != nil {
			return "", err
		}
		return out, nil
	case "get_weather":
		city := strings.TrimSpace(get("city"))
		useLocation := strings.EqualFold(strings.TrimSpace(get("use_location")), "true") || city == ""
		if useLocation && opts.HasLocation {
			out, err := GetWeatherCoords(ctx, opts.Latitude, opts.Longitude)
			if err != nil {
				return "", err
			}
			return out, nil
		}
		out, err := GetWeather(ctx, city)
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
		var out string
		var err error
		if a.main != nil {
			out, err = a.main.Search(ctx, query)
			if err == nil {
				return out, nil
			}
			a.log.Warn("main search failed, using local search", "err", err)
		}
		out, err = WebSearch(ctx, a.cfg.SynapicAPIKey, query)
		if err != nil {
			return "", err
		}
		return out, nil
	case "schedule_task":
		t := ScheduledTask{
			Cron:    strings.TrimSpace(truncateRunes(get("cron"), 64)),
			Prompt:  strings.TrimSpace(truncateRunes(get("prompt"), 2000)),
			Name:    truncateRunes(strings.TrimSpace(get("name")), 100),
			Channel: strings.TrimSpace(get("channel")),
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
		return a.gate(ctx, sessionID, "send_telegram_message", "telegram mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"text": text}, "Telegram mesajı gönderilecek: "+truncateRunes(text, 160))
	case "send_slack_message":
		if a.cfg.SlackBotToken == "" || a.cfg.SlackChannelID == "" {
			return "", fmt.Errorf("slack not configured: SLACK_BOT_TOKEN ve SLACK_CHANNEL_ID .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		return a.gate(ctx, sessionID, "send_slack_message", "slack mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"text": text}, "Slack mesajı gönderilecek: "+truncateRunes(text, 160))
	case "send_discord_message":
		if a.cfg.DiscordWebhook == "" {
			return "", fmt.Errorf("discord not configured: DISCORD_WEBHOOK_URL .env dosyasinda tanimli degil")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 2000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		return a.gate(ctx, sessionID, "send_discord_message", "discord mesajini gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"text": text}, "Discord mesajı gönderilecek: "+truncateRunes(text, 160))
	case "fetch_url":
		u := strings.TrimSpace(get("url"))
		if u == "" {
			return "", fmt.Errorf("url required")
		}
		out, err := FetchURL(ctx, u)
		if err != nil {
			return "", err
		}
		return out, nil
	case "remember":
		if a.mem == nil {
			return "", fmt.Errorf("memory unavailable")
		}
		text := strings.TrimSpace(truncateRunes(get("text"), 1000))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		e := a.mem.Add(sessionID, text)
		return "remembered id=" + e.ID, nil
	case "recall_memory":
		if a.mem == nil {
			return "", fmt.Errorf("memory unavailable")
		}
		found := a.mem.Search(get("query"), 10)
		if len(found) == 0 {
			return "no memories found", nil
		}
		b, _ := json.Marshal(found)
		return string(b), nil
	case "forget_memory":
		if a.mem == nil {
			return "", fmt.Errorf("memory unavailable")
		}
		id := strings.TrimSpace(get("id"))
		if a.mem.Delete(id) {
			return "forgotten", nil
		}
		return "not found", fmt.Errorf("memory not found")
	case "append_file":
		path := strings.TrimSpace(get("path"))
		content := get("content")
		if path == "" || content == "" {
			return "", fmt.Errorf("path and content required")
		}
		return a.gate(ctx, sessionID, "append_file", "dosyaya ekleme yapmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"path": path, "content": content}, "Dosyaya eklenecek: "+truncateRunes(path, 120))
	case "copy_file":
		src := strings.TrimSpace(get("src"))
		dst := strings.TrimSpace(get("dst"))
		if src == "" || dst == "" {
			return "", fmt.Errorf("src and dst required")
		}
		return a.gate(ctx, sessionID, "copy_file", "dosya kopyalamak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"src": src, "dst": dst}, "Dosya kopyalanacak: "+truncateRunes(src, 80)+" -> "+truncateRunes(dst, 80))
	case "move_file":
		src := strings.TrimSpace(get("src"))
		dst := strings.TrimSpace(get("dst"))
		if src == "" || dst == "" {
			return "", fmt.Errorf("src and dst required")
		}
		return a.gate(ctx, sessionID, "move_file", "dosya tasimak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"src": src, "dst": dst}, "Dosya taşınacak: "+truncateRunes(src, 80)+" -> "+truncateRunes(dst, 80))
	case "delete_file":
		path := strings.TrimSpace(get("path"))
		if path == "" {
			return "", fmt.Errorf("path required")
		}
		return a.gate(ctx, sessionID, "delete_file", "dosya silmek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"path": path}, "Dosya silinecek: "+truncateRunes(path, 120))
	case "file_info":
		path := strings.TrimSpace(get("path"))
		if path == "" {
			return "", fmt.Errorf("path required")
		}
		out, err := FileInfoOf(path)
		if err != nil {
			return "", err
		}
		return out, nil
	case "dns_lookup":
		host := strings.TrimSpace(get("host"))
		if host == "" {
			return "", fmt.Errorf("host required")
		}
		out, err := DNSLookup(host)
		if err != nil {
			return "", err
		}
		return out, nil
	case "check_website":
		u := strings.TrimSpace(get("url"))
		if u == "" {
			return "", fmt.Errorf("url required")
		}
		out, err := CheckWebsite(u)
		if err != nil {
			return "", err
		}
		return out, nil
	case "get_uptime":
		out, err := SystemUptime()
		if err != nil {
			return "", err
		}
		return out, nil
	case "take_screenshot":
		return a.gate(ctx, sessionID, "take_screenshot", "ekran goruntusu almak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{}, "Ekran görüntüsü alınacak")
	case "set_dark_mode":
		mode := strings.ToLower(strings.TrimSpace(get("mode")))
		if mode != "dark" && mode != "light" {
			return "", fmt.Errorf("mode must be dark or light")
		}
		return a.gate(ctx, sessionID, "set_dark_mode", "gorunumu degistirmek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"mode": mode}, "Görünüm değişecek: "+mode)
	case "kill_process":
		pid := 0
		switch v := args["pid"].(type) {
		case float64:
			pid = int(v)
		case string:
			pid, _ = strconv.Atoi(strings.TrimSpace(v))
		}
		if pid <= 1 {
			return "", fmt.Errorf("valid pid required")
		}
		return a.gate(ctx, sessionID, "kill_process", "islemi sonlandirmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"pid": strconv.Itoa(pid)}, fmt.Sprintf("İşlem sonlandırılacak: pid %d", pid))
	case "get_frontmost_app":
		out, err := FrontmostApp(ctx)
		if err != nil {
			return "", err
		}
		return out, nil
	case "add_widget":
		wtype := strings.TrimSpace(get("type"))
		cfg := map[string]string{}
		if v := strings.TrimSpace(get("city")); v != "" {
			cfg["city"] = v
		}
		if v := strings.TrimSpace(get("path")); v != "" {
			cfg["path"] = v
		}
		wg, err := a.wid.Add(wtype, get("title"), get("side"), cfg)
		if err != nil {
			return "", err
		}
		return "widget added id=" + wg.ID + " side=" + wg.Side, nil
	case "remove_widget":
		id := strings.TrimSpace(get("id"))
		if a.wid.Delete(id) {
			return "widget removed", nil
		}
		return "not found", fmt.Errorf("widget not found")
	case "list_widgets":
		b, _ := json.Marshal(a.wid.List())
		return string(b), nil
	case "add_calendar_event":
		title := strings.TrimSpace(get("title"))
		when := strings.TrimSpace(get("when"))
		if title == "" || when == "" {
			return "", fmt.Errorf("title and when required")
		}
		t, err := parseReminderTime(when, time.Now())
		if err != nil {
			return "", fmt.Errorf("time not understood: %v", err)
		}
		e, err := a.cal.Add(title, get("note"), t.Unix(), get("channel"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("calendar event added id=%s at %s", e.ID, t.Format("2006-01-02 15:04")), nil
	case "remind_in":
		text := strings.TrimSpace(truncateRunes(get("text"), 500))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		t, err := parseReminderTime(strings.TrimSpace(get("in")), time.Now())
		if err != nil {
			return "", fmt.Errorf("duration not understood: %v", err)
		}
		if t.Before(time.Now().Add(20 * time.Second)) {
			return "", fmt.Errorf("duration too short")
		}
		e, err := a.cal.Add(text, "", t.Unix(), get("channel"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("reminder set id=%s at %s", e.ID, t.Format("2006-01-02 15:04")), nil
	case "list_calendar":
		b, _ := json.Marshal(a.cal.Upcoming(30))
		return string(b), nil
	case "delete_calendar_event":
		id := strings.TrimSpace(get("id"))
		if a.cal.Delete(id) {
			return "event deleted", nil
		}
		return "not found", fmt.Errorf("event not found")
	case "prepare_email":
		to := cleanEmailAddr(get("to"))
		subject := strings.TrimSpace(truncateRunes(get("subject"), 300))
		body := strings.TrimSpace(truncateRunes(get("body"), 5000))
		if subject == "" && body == "" {
			return "", fmt.Errorf("subject and body required")
		}
		if subject == "" {
			subject = "Konu yok"
		}
		if body == "" {
			body = subject
		}
		payloadMap := map[string]string{"to": to, "subject": subject, "body": body}
		payloadBytes, _ := json.Marshal(payloadMap)
		a.rememberMail(sessionID, string(payloadBytes))
		return "mail prepared " + string(payloadBytes), nil
	case "control_mouse":
		action := strings.ToLower(strings.TrimSpace(get("action")))
		if action == "" {
			action = "move"
		}
		req := controlMouseRequest{Action: action, X: getFloat("x"), Y: getFloat("y"), DX: getFloat("dx"), DY: getFloat("dy"), Delta: int(getFloat("delta"))}
		detail := "fare " + action
		if action == "scroll" {
			detail += " " + strconv.Itoa(req.Delta)
		}
		return a.gate(ctx, sessionID, "control_mouse", "fareyi kontrol etmek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"action": action, "x": strconv.FormatFloat(req.X, 'f', 4, 64), "y": strconv.FormatFloat(req.Y, 'f', 4, 64), "dx": strconv.FormatFloat(req.DX, 'f', 2, 64), "dy": strconv.FormatFloat(req.DY, 'f', 2, 64), "delta": strconv.Itoa(req.Delta)}, "Fare işlemi: "+detail)
	case "control_keyboard":
		action := strings.ToLower(strings.TrimSpace(get("action")))
		if action == "type" {
			text := get("text")
			if strings.TrimSpace(text) == "" {
				return "", fmt.Errorf("text required")
			}
			return a.gate(ctx, sessionID, "control_keyboard", "metin yazmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"action": "type", "text": truncateRunes(text, 100000)}, "Metin yazılacak: "+truncateRunes(text, 160))
		}
		key := strings.TrimSpace(get("key"))
		if key == "" {
			return "", fmt.Errorf("key required")
		}
		var mods []string
		if raw, ok := args["modifiers"].([]any); ok {
			for _, m := range raw {
				if s, ok := m.(string); ok {
					mods = append(mods, s)
				}
			}
		}
		argsMap := map[string]string{"action": "key", "key": key}
		if len(mods) > 0 {
			argsMap["modifiers"] = strings.Join(mods, ",")
		}
		return a.gate(ctx, sessionID, "control_keyboard", "tus gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", argsMap, "Tuş gönderilecek: "+key)
	case "control_media":
		action := strings.ToLower(strings.TrimSpace(get("action")))
		if action != "play_pause" && action != "next" && action != "previous" {
			return "", fmt.Errorf("invalid media action")
		}
		return a.gate(ctx, sessionID, "control_media", "medyayi kontrol etmek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"action": action}, "Medya işlemi: "+action)
	case "send_file":
		path := strings.TrimSpace(get("path"))
		if path == "" {
			return "", fmt.Errorf("path required")
		}
		if _, err := resolveSandbox(path); err != nil {
			return "", err
		}
		openAfter := getBool("open", true)
		return a.gate(ctx, sessionID, "send_file", "dosyayi gondermek icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"path": path, "open": strconv.FormatBool(openAfter)}, "Dosya gönderilecek ve açılacak: "+truncateRunes(path, 200))
	case "search_platform":
		platform := strings.TrimSpace(get("platform"))
		query := strings.TrimSpace(get("query"))
		target, err := controlPlatformURL(platform, query)
		if err != nil {
			return "", err
		}
		if deviceSession(sessionID) {
			a.rememberOpen(sessionID, target)
			return "url opened on the user's device: " + target, nil
		}
		return a.gate(ctx, sessionID, "search_platform", "aramayi tarayicida acmak icin kullanicinin onay panelinden onaylamasi gerekiyor", map[string]string{"platform": platform, "query": query}, "Arama açılacak: "+target)
	case "create_description":
		title := strings.TrimSpace(truncateRunes(get("title"), 200))
		text := strings.TrimSpace(truncateRunes(get("text"), 4000))
		topic := strings.TrimSpace(truncateRunes(get("topic"), 300))
		if text == "" {
			return "", fmt.Errorf("text required")
		}
		if title == "" {
			if topic != "" {
				title = topic
			} else {
				cut := truncateRunes(text, 60)
				if idx := strings.Index(cut, "\n"); idx > 0 {
					title = strings.TrimSpace(cut[:idx])
				} else {
					title = strings.TrimSpace(cut)
				}
				if title == "" {
					title = "Aciklama"
				}
			}
		}
		if topic == "" {
			topic = title
		}
		descMap := map[string]string{"title": title, "text": text, "topic": topic}
		descBytes, _ := json.Marshal(descMap)
		a.rememberDesc(sessionID, string(descBytes))
		return "description prepared " + string(descBytes), nil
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
	case "append_file":
		return AppendFileContent(ap.Args["path"], ap.Args["content"])
	case "copy_file":
		return CopyFileContent(ap.Args["src"], ap.Args["dst"])
	case "move_file":
		return MoveFileContent(ap.Args["src"], ap.Args["dst"])
	case "delete_file":
		return DeleteFileContent(ap.Args["path"])
	case "take_screenshot":
		return TakeScreenshot(ctx)
	case "set_dark_mode":
		return SetDarkMode(ctx, ap.Args["mode"])
	case "kill_process":
		n, err := strconv.Atoi(strings.TrimSpace(ap.Args["pid"]))
		if err != nil || n <= 1 {
			return "", fmt.Errorf("invalid pid")
		}
		return KillProcess(ctx, n)
	case "control_mouse":
		req := controlMouseRequest{Action: strings.TrimSpace(ap.Args["action"])}
		req.X, _ = strconv.ParseFloat(strings.TrimSpace(ap.Args["x"]), 64)
		req.Y, _ = strconv.ParseFloat(strings.TrimSpace(ap.Args["y"]), 64)
		req.DX, _ = strconv.ParseFloat(strings.TrimSpace(ap.Args["dx"]), 64)
		req.DY, _ = strconv.ParseFloat(strings.TrimSpace(ap.Args["dy"]), 64)
		req.Delta, _ = strconv.Atoi(strings.TrimSpace(ap.Args["delta"]))
		return controlMouse(ctx, req)
	case "control_keyboard":
		action := strings.ToLower(strings.TrimSpace(ap.Args["action"]))
		if action == "type" {
			return controlTypeText(ctx, ap.Args["text"])
		}
		var mods []string
		if raw := strings.TrimSpace(ap.Args["modifiers"]); raw != "" {
			mods = strings.Split(raw, ",")
		}
		return controlPressKey(ctx, ap.Args["key"], mods)
	case "control_media":
		media, err := controlMediaAction(ctx, ap.Args["action"])
		if err != nil {
			return "", err
		}
		if media.Title != "" {
			return "Medya: " + media.Title + " (" + media.State + ")", nil
		}
		return "Medya işlemi tamamlandı.", nil
	case "send_file":
		dst, size, err := controlSendFile(ctx, ap.Args["path"])
		if err != nil {
			return "", err
		}
		message := fmt.Sprintf("%s gönderildi (%d bayt).", filepath.Base(dst), size)
		open := true
		if raw := strings.TrimSpace(ap.Args["open"]); raw != "" {
			open, _ = strconv.ParseBool(raw)
		}
		if open {
			if _, err := controlOpenPath(ctx, dst); err != nil {
				return message + " Açılamadı: " + err.Error(), nil
			}
			message += " Bilgisayarda açıldı."
		}
		return message, nil
	case "search_platform":
		opened, err := controlOpenPlatform(ctx, ap.Args["platform"], ap.Args["query"])
		if err != nil {
			return "", err
		}
		return opened, nil
	}
	return "", fmt.Errorf("unknown tool: %s", ap.Tool)
}
