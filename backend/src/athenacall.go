package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func init() {
	ToolDefs = append(ToolDefs, Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "call_user",
			Description: "Call your user's phone and speak a short message when the call is answered. Use this when the user says beni ara or asks to be reached by voice.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"message": map[string]any{"type": "string", "description": "Short sentence Athena should say when the call is answered."},
				},
				"required": []string{"message"},
			},
		},
	})
	ToolDefs = append(ToolDefs, Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "schedule_call",
			Description: "Schedule a phone call from Athena to the user. Use cron for recurring calls, or delay_seconds for a one-time call such as beni 5 dakika sonra ara. The message is an instruction describing what Athena should say at call time, so dynamic requests like mevcut sistem bilgilerini soyle are resolved when the call happens.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cron":          map[string]any{"type": "string", "description": "Cron expression like 40 8 * * * for recurring calls"},
					"delay_seconds": map[string]any{"type": "integer", "description": "One-time delay in seconds from now, for example 300 for five minutes"},
					"message":       map[string]any{"type": "string", "description": "Instruction or sentence Athena should say when the call is answered."},
					"name":          map[string]any{"type": "string", "description": "Optional human label"},
				},
				"required": []string{"message"},
			},
		},
	})
}

func (c *MainClient) RingOwner(ctx context.Context, message, source string) (map[string]any, error) {
	if c == nil {
		return nil, errors.New("main server disabled")
	}
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(truncateRunes(message, 500))
	if text == "" {
		text = "Merhaba, ben Athena. Seninle konusmak icin aradim."
	}
	cleanSource := strings.TrimSpace(truncateRunes(source, 24))
	if cleanSource == "" {
		cleanSource = "athena"
	}
	raw, err := c.call(ctx, http.MethodPost, "/api/v1/athena/call", map[string]any{
		"message": text,
		"source":  cleanSource,
	}, true, nil)
	if err != nil && mainErrorStatus(err) == http.StatusUnauthorized {
		if rerr := c.refreshSession(ctx); rerr == nil {
			raw, err = c.call(ctx, http.MethodPost, "/api/v1/athena/call", map[string]any{
				"message": text,
				"source":  cleanSource,
			}, true, nil)
		}
	}
	if err != nil {
		return nil, err
	}
	var out struct {
		Call struct {
			ID string `json:"call_id"`
		} `json:"call"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("invalid call response")
	}
	if strings.TrimSpace(out.Call.ID) == "" {
		return nil, errors.New("call was not created")
	}
	return map[string]any{
		"call_id":   out.Call.ID,
		"message":   text,
		"state":     "ringing",
		"transport": "poll",
		"source":    cleanSource,
	}, nil
}

func (a *Agent) callUser(ctx context.Context, message string) (string, error) {
	if a == nil || a.main == nil {
		return "", errors.New("main server disabled")
	}
	out, err := a.main.RingOwner(ctx, message, "athena")
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Server) handleAthenaCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	client := s.mainClient()
	if client == nil {
		writeErr(w, http.StatusNotFound, "main server disabled")
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, 8<<10, &req) {
		return
	}
	out, err := client.RingOwner(r.Context(), req.Message, "athena")
	if err != nil {
		writeErr(w, http.StatusBadGateway, truncateRunes(err.Error(), 200))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "call": out})
}
