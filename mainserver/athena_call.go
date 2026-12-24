package main

import (
	"context"
	"net/http"
)

const athenaCallGreeting = "Merhaba, ben Athena. Seninle konuşmak için aradım."

func (a *App) handleAthenaCall(w http.ResponseWriter, r *http.Request) {
	client, ok := a.auth.RequireClient(w, r, "calls")
	if !ok {
		return
	}
	user, _, ok := a.auth.RequireUser(w, r)
	if !ok {
		return
	}
	if ok, wait := a.auth.limiter.allow("athena-calls|"+user.ID, 30); !ok {
		w.Header().Set("Retry-After", intString(wait))
		writeErr(w, http.StatusTooManyRequests, "call rate limit exceeded")
		return
	}
	var req struct {
		Message  string `json:"message"`
		Source   string `json:"source"`
		DeviceID string `json:"device_id"`
	}
	if !decodeJSON(w, r, 16<<10, &req, true) {
		return
	}
	message := cleanText(req.Message, 500)
	if message == "" {
		message = athenaCallGreeting
	}
	source := cleanText(req.Source, 24)
	if source == "" {
		source = "web"
	}
	call, err := a.createAthenaCall(r.Context(), user.ID, message, source, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create call")
		return
	}
	a.log.Info("athena call created", "call_id", call.ID, "source", source)
	writeJSON(w, http.StatusCreated, map[string]any{
		"call":      toCallView(call),
		"client_id": client.ID,
	})
}

func (a *App) createAthenaCall(ctx context.Context, userID, message, source, taskID string) (*Call, error) {
	message = cleanText(message, 500)
	if message == "" {
		message = athenaCallGreeting
	}
	source = cleanText(source, 24)
	if source == "" {
		source = "web"
	}
	metadata := map[string]string{
		"mode":      "athena",
		"from_name": "Athena",
		"message":   message,
		"source":    source,
	}
	if taskID = cleanText(taskID, 96); taskID != "" {
		metadata["task_id"] = taskID
	}
	call := &Call{
		ID: newID("call_", 12), FromUserID: userID, ToUserID: userID,
		State: "ringing", NodeID: a.store.SelfServerID(), Transport: "poll",
		Encryption: CallEncryption{Mode: "webrtc", Algorithm: "DTLS-SRTP"},
		Metadata:   metadata,
		CreatedAt:  nowUnix(), UpdatedAt: nowUnix(), ExpiresAt: nowUnix() + 120,
	}
	if err := a.store.CreateCall(call); err != nil {
		return nil, err
	}
	return call, nil
}
