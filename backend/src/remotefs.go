package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const remoteTransferChunk int64 = 4 << 20

type remoteTransferInfo struct {
	ID         string `json:"id"`
	DeviceID   string `json:"device_id"`
	Direction  string `json:"direction"`
	Name       string `json:"name"`
	MIME       string `json:"mime"`
	Size       int64  `json:"size"`
	Offset     int64  `json:"offset"`
	Target     string `json:"target"`
	ResultPath string `json:"result_path"`
	State      string `json:"state"`
	Error      string `json:"error"`
}

func remoteTransferFromMap(m map[string]any) remoteTransferInfo {
	info := remoteTransferInfo{}
	if m == nil {
		return info
	}
	info.ID, _ = m["id"].(string)
	info.DeviceID, _ = m["device_id"].(string)
	info.Direction, _ = m["direction"].(string)
	info.Name, _ = m["name"].(string)
	info.MIME, _ = m["mime"].(string)
	info.Target, _ = m["target"].(string)
	info.ResultPath, _ = m["result_path"].(string)
	info.State, _ = m["state"].(string)
	info.Error, _ = m["error"].(string)
	info.Size = remoteInt64(m["size"])
	info.Offset = remoteInt64(m["offset"])
	return info
}

func remoteInt64(v any) int64 {
	switch value := v.(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	case json.Number:
		n, _ := value.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		return n
	}
	return 0
}

func (r *remoteRuntime) transferStatus(ctx context.Context, token, id, state, message, path string) error {
	if id == "" {
		return fmt.Errorf("aktarım kimliği yok")
	}
	_, err := r.post(ctx, "/api/agent/transfers/"+id+"/status", map[string]any{
		"state": state,
		"error": message,
		"path":  path,
	}, token, 20*time.Second)
	return err
}

func (r *remoteRuntime) uploadTransfer(ctx context.Context, token, id, filePath string) (*remoteTransferInfo, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("klasör gönderilemez")
	}
	if st.Size() > maxRemoteTransferSize {
		return nil, fmt.Errorf("dosya 8 GB sınırını aşıyor")
	}
	var offset int64
	buf := make([]byte, remoteTransferChunk)
	for offset < st.Size() {
		want := int64(len(buf))
		if left := st.Size() - offset; left < want {
			want = left
		}
		n, readErr := io.ReadFull(f, buf[:want])
		if n <= 0 {
			if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
				break
			}
			return nil, readErr
		}
		chunk := append([]byte(nil), buf[:n]...)
		var lastErr error
		advanced := false
		for attempt := 0; attempt < 4; attempt++ {
			if attempt > 0 {
				sleepContext(ctx, time.Duration(attempt)*time.Second)
			}
			path := fmt.Sprintf("/api/agent/transfers/%s/chunk?offset=%d&size=%d", id, offset, st.Size())
			status, body, err := r.raw(ctx, http.MethodPost, path, token, bytes.NewReader(chunk), "application/octet-stream", 60*time.Second)
			if err != nil {
				lastErr = err
				continue
			}
			if status >= 200 && status < 300 {
				var out map[string]any
				_ = json.Unmarshal(body, &out)
				info := remoteTransferFromMap(out)
				if info.Offset > offset {
					offset = info.Offset
				} else {
					offset += int64(n)
				}
				advanced = true
				break
			}
			if status == http.StatusConflict {
				var out map[string]any
				_ = json.Unmarshal(body, &out)
				if next := remoteInt64(out["offset"]); next > offset && next <= st.Size() {
					if _, err := f.Seek(next, io.SeekStart); err != nil {
						return nil, err
					}
					offset = next
					advanced = true
					break
				}
				lastErr = fmt.Errorf("aktarım çakıştı: %s", strings.TrimSpace(string(body)))
				continue
			}
			lastErr = remoteHTTPError(status, strings.TrimSpace(string(body)))
			if status == http.StatusUnauthorized || status == http.StatusNotFound {
				break
			}
		}
		if !advanced {
			if lastErr == nil {
				lastErr = fmt.Errorf("dosya parçası gönderilemedi")
			}
			return nil, lastErr
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
	}
	if offset < st.Size() {
		// Files can grow or shrink while they are being read. Completing with
		// the actual bytes sent avoids a false "complete" on the relay.
		st, _ = f.Stat()
		if offset < st.Size() {
			return nil, fmt.Errorf("dosya tam gönderilemedi: %d/%d", offset, st.Size())
		}
	}
	out, err := r.post(ctx, "/api/agent/transfers/"+id+"/complete", map[string]any{"size": offset}, token, 30*time.Second)
	if err != nil {
		return nil, err
	}
	info := remoteTransferFromMap(out)
	return &info, nil
}

const maxRemoteTransferSize int64 = 8 << 30

func (r *remoteRuntime) raw(ctx context.Context, method, path, token string, body io.Reader, contentType string, timeout time.Duration) (int, []byte, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, method, r.server+path, body)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := r.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 400 {
		msg := strings.TrimSpace(string(raw))
		var fields map[string]any
		if json.Unmarshal(raw, &fields) == nil {
			if v, ok := fields["error"].(string); ok && strings.TrimSpace(v) != "" {
				msg = v
			}
		}
		if msg == "" {
			msg = http.StatusText(res.StatusCode)
		}
		return res.StatusCode, raw, remoteHTTPError(res.StatusCode, msg)
	}
	return res.StatusCode, raw, nil
}

func remoteExportMIME(name string) string {
	if ext := strings.TrimSpace(filepath.Ext(name)); ext != "" {
		if value := mime.TypeByExtension(ext); value != "" {
			return value
		}
	}
	return "application/octet-stream"
}

func remoteFileList(params map[string]any) (bool, string, string) {
	list, err := controlFilesList(remoteString(params, "path"))
	if err != nil {
		return false, "klasör okunamadı: " + truncateRunes(err.Error(), 200), ""
	}
	return true, "", remoteData(list)
}

func remoteFileExport(r *remoteRuntime, ctx context.Context, params map[string]any) (bool, string, string) {
	path := remoteString(params, "path")
	if path == "" {
		return false, "dosya yolu gerekli", ""
	}
	full, err := resolveSandbox(path)
	if err != nil {
		return false, err.Error(), ""
	}
	st, err := os.Stat(full)
	if err != nil {
		return false, "dosya bulunamadı", ""
	}
	if st.IsDir() {
		return false, "klasör gönderilemez", ""
	}
	token, _, _ := r.session()
	if token == "" {
		return false, "eşleştirme gerekli", ""
	}
	transferID := remoteString(params, "transfer_id")
	if transferID == "" {
		out, err := r.post(ctx, "/api/agent/transfers", map[string]any{
			"direction": "to_phone",
			"name":      filepath.Base(full),
			"size":      st.Size(),
			"mime":      remoteExportMIME(full),
		}, token, 20*time.Second)
		if err != nil {
			return false, err.Error(), ""
		}
		transferID, _ = out["id"].(string)
	}
	if transferID == "" {
		return false, "aktarım oluşturulamadı", ""
	}
	name := filepath.Base(full)
	size := st.Size()
	go func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		if _, err := r.uploadTransfer(runCtx, token, transferID, full); err != nil {
			_ = r.transferStatus(runCtx, token, transferID, "error", truncateRunes(err.Error(), 200), "")
			return
		}
		_ = r.transferStatus(runCtx, token, transferID, "done", "", "")
	}()
	return true, "", remoteData(map[string]any{
		"transfer_id": transferID,
		"name":        name,
		"size":        size,
		"state":       "uploading",
	})
}

func remoteFileImport(r *remoteRuntime, ctx context.Context, params map[string]any) (bool, string, string) {
	transferID := remoteString(params, "transfer_id")
	if transferID == "" {
		return false, "aktarım kimliği gerekli", ""
	}
	target := remoteString(params, "target")
	if target == "" {
		target = controlInbox()
	}
	dir, err := resolveSandbox(target)
	if err != nil {
		return false, "hedef klasör geçersiz: " + err.Error(), ""
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("hedef klasör değil")
		}
		return false, err.Error(), ""
	}
	token, _, _ := r.session()
	if token == "" {
		return false, "eşleştirme gerekli", ""
	}
	name := remoteString(params, "name")
	if name == "" {
		name = "athena-dosya"
	}
	go func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		_ = r.transferStatus(runCtx, token, transferID, "importing", "", "")
		path, err := r.downloadTransfer(runCtx, token, transferID, dir, name)
		if err != nil {
			_ = r.transferStatus(runCtx, token, transferID, "error", truncateRunes(err.Error(), 200), "")
			return
		}
		_ = r.transferStatus(runCtx, token, transferID, "done", "", path)
	}()
	return true, "", remoteData(map[string]any{"transfer_id": transferID, "state": "importing"})
}

func (r *remoteRuntime) downloadTransfer(ctx context.Context, token, id, dir, name string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, r.server+"/api/agent/transfers/"+id+"/content", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		return "", remoteHTTPError(res.StatusCode, strings.TrimSpace(string(raw)))
	}
	tmp, err := os.CreateTemp(dir, ".athena-import-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	written, copyErr := io.Copy(tmp, res.Body)
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return "", copyErr
		}
		return "", closeErr
	}
	if written == 0 {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("dosya boş")
	}
	safe := controlSafeFileName(name)
	if safe == "" {
		safe = "athena-dosya"
	}
	dst := controlUniquePath(dir, safe)
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return dst, nil
}

func remoteFileDelete(params map[string]any) (bool, string, string) {
	path := remoteString(params, "path")
	if path == "" {
		return false, "dosya yolu gerekli", ""
	}
	confirm := remoteBool(params, "confirm")
	recursive := remoteBool(params, "recursive")
	message, err := controlDeletePath(path, recursive, confirm)
	if err != nil {
		return false, err.Error(), ""
	}
	return true, message, ""
}
