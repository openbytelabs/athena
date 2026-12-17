package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func (s *Server) executeControlAction(ctx context.Context, action string, payload json.RawMessage) (any, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		return nil, fmt.Errorf("control action required")
	}
	switch action {
	case "status":
		var req struct {
			Refresh bool `json:"refresh"`
		}
		_ = json.Unmarshal(payload, &req)
		resp := controlStatusResponse{
			OS:    runtime.GOOS,
			Home:  sandboxRoot(),
			Inbox: controlInbox(),
			At:    time.Now().Unix(),
		}
		volumeCtx, cancelVolume := context.WithTimeout(ctx, 1200*time.Millisecond)
		resp.Volume = controlVolumeRead(volumeCtx)
		cancelVolume()
		mediaTimeout := 1200 * time.Millisecond
		if runtime.GOOS == "windows" {
			mediaTimeout = 5 * time.Second
		}
		mediaCtx, cancelMedia := context.WithTimeout(ctx, mediaTimeout)
		if req.Refresh {
			resp.Media = controlMediaRead(mediaCtx)
		} else {
			resp.Media = controlMediaPlaceholder(mediaCtx)
		}
		cancelMedia()
		screenCtx, cancelScreen := context.WithTimeout(ctx, 1200*time.Millisecond)
		if info, err := macScreenInfo(screenCtx); err == nil {
			resp.Screen = info
		}
		cancelScreen()
		permCtx, cancelPerm := context.WithTimeout(ctx, 6*time.Second)
		resp.Permissions = controlPermissionsRead(permCtx, req.Refresh)
		cancelPerm()
		frontCtx, cancelFront := context.WithTimeout(ctx, 800*time.Millisecond)
		if name, err := controlFrontmost(frontCtx); err == nil {
			resp.Frontmost = name
		}
		cancelFront()
		return resp, nil
	case "screen":
		var req struct {
			Width   int `json:"width"`
			Quality int `json:"quality"`
		}
		_ = json.Unmarshal(payload, &req)
		frame, err := controlFrameCapture(ctx, req.Width, req.Quality, false)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"mime":         frame.MIME,
			"data":         base64.StdEncoding.EncodeToString(frame.Data),
			"screen_w":     frame.ScreenW,
			"screen_h":     frame.ScreenH,
			"frame_w":      frame.FrameW,
			"frame_h":      frame.FrameH,
			"screen_scale": frame.ScreenScale,
			"at":           frame.At,
		}, nil
	case "mouse":
		var req controlMouseRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlMouse(ctx, req)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "key":
		var req controlKeyRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlPressKey(ctx, req.Key, req.Modifiers)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "type":
		var req controlTypeRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlTypeText(ctx, req.Text)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "volume.read":
		return controlVolumeRead(ctx), nil
	case "volume.set":
		var req controlVolumeRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		if err := controlVolumeSet(ctx, req.Level, req.Muted); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "volume": controlVolumeRead(ctx)}, nil
	case "media.read":
		return controlMediaRead(ctx), nil
	case "media.action":
		var req controlMediaRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		media, err := controlMediaAction(ctx, req.Action)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "media": media}, nil
	case "power":
		var req controlPowerRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlPower(ctx, req.Action, req.Confirm)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "apps.read":
		appsCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		apps, front, err := controlApps(appsCtx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"apps": apps, "frontmost": front}, nil
	case "app":
		var req controlAppRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlOpenApp(ctx, req.Name)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message, "name": strings.TrimSpace(req.Name)}, nil
	case "open":
		var req controlPathRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlOpenPath(ctx, req.Path)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "reveal":
		var req controlPathRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		message, err := controlRevealPath(ctx, req.Path)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "message": message}, nil
	case "screenshot":
		shotCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		path, dir, err := controlScreenshot(shotCtx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "path": path, "dir": dir, "name": filepath.Base(path)}, nil
	case "clipboard.read":
		text, err := controlClipboardRead(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"text": text}, nil
	case "clipboard.set":
		var req controlClipboardRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		if err := controlClipboardWrite(ctx, req.Text); err != nil {
			return nil, err
		}
		text, _ := controlClipboardRead(ctx)
		return map[string]any{"ok": true, "text": text}, nil
	case "settings":
		var req controlSettingsRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		if err := controlOpenSettings(ctx, req.Section); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "youtube":
		var req controlYouTubeRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		target, err := s.controlYouTube(ctx, req.Query, req.Mode)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "url": target}, nil
	case "search":
		var req controlSearchRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		target, err := controlPlatformURL(req.Platform, req.Query)
		if err != nil {
			return nil, err
		}
		if s.agent == nil || s.agent.browser == nil {
			return nil, fmt.Errorf("tarayıcı hazır değil")
		}
		opened, err := s.agent.browser.OpenURL(ctx, target, "")
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "url": opened}, nil
	case "files.read":
		var req struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal(payload, &req)
		return controlFilesList(req.Path)
	case "files.send":
		var req controlPathRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		dst, size, err := controlSendFile(ctx, req.Path)
		if err != nil {
			return nil, err
		}
		opened := false
		openError := ""
		if req.Open {
			if _, err := controlOpenPath(ctx, dst); err != nil {
				openError = err.Error()
			} else {
				opened = true
			}
		}
		return map[string]any{"ok": true, "path": dst, "name": filepath.Base(dst), "size": size, "inbox": controlInbox(), "opened": opened, "open_error": openError}, nil
	case "files.upload":
		var req struct {
			Name string `json:"name"`
			Data string `json:"data"`
			Open bool   `json:"open"`
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, err
		}
		raw, err := base64.StdEncoding.DecodeString(req.Data)
		if err != nil {
			return nil, fmt.Errorf("dosya verisi okunamadı")
		}
		if len(raw) == 0 {
			return nil, fmt.Errorf("dosya boş")
		}
		inbox := controlInbox()
		if err := os.MkdirAll(inbox, 0755); err != nil {
			return nil, err
		}
		name := controlSafeFileName(req.Name)
		if name == "" {
			name = "athena-dosya"
		}
		dst := controlUniquePath(inbox, name)
		if err := os.WriteFile(dst, raw, 0644); err != nil {
			return nil, err
		}
		opened := false
		openError := ""
		if req.Open {
			if _, err := controlOpenPath(ctx, dst); err != nil {
				openError = err.Error()
			} else {
				opened = true
			}
		}
		return map[string]any{"ok": true, "path": dst, "name": filepath.Base(dst), "size": int64(len(raw)), "inbox": inbox, "opened": opened, "open_error": openError}, nil
	case "inbox":
		dir := controlInbox()
		_ = os.MkdirAll(dir, 0755)
		return map[string]any{"path": dir}, nil
	}
	return nil, fmt.Errorf("unsupported control action: %s", action)
}
