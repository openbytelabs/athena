package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxTransferSize  int64 = 8 << 30 // 8 GiB
	maxTransferChunk int64 = 16 << 20
	transferTTL            = 12 * time.Hour
)

const (
	transferCreated   = "created"
	transferUploading = "uploading"
	transferReady     = "ready"
	transferImporting = "importing"
	transferDone      = "done"
	transferError     = "error"
)

type Transfer struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	Direction  string    `json:"direction"` // to_phone | to_computer
	Name       string    `json:"name"`
	MIME       string    `json:"mime"`
	Size       int64     `json:"size"`
	Offset     int64     `json:"offset"`
	Target     string    `json:"target,omitempty"`
	ResultPath string    `json:"result_path,omitempty"`
	State      string    `json:"state"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	path string
	mu   sync.Mutex
}

type TransferStore struct {
	mu    sync.Mutex
	dir   string
	items map[string]*Transfer
}

func transferDir(dataPath string) string {
	if dir := strings.TrimSpace(os.Getenv("CARACAS_TRANSFER_DIR")); dir != "" {
		return dir
	}
	dir := filepath.Dir(strings.TrimSpace(dataPath))
	if dir == "." || dir == "" {
		return "transfers"
	}
	return filepath.Join(dir, "transfers")
}

func NewTransferStore(dir string) (*TransferStore, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "transfers"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &TransferStore{dir: dir, items: map[string]*Transfer{}}, nil
}

func cleanTransferName(raw string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "athena-dosya"
	}
	return name
}

func (t *TransferStore) Create(deviceID, direction, name string, size int64, mime, target string) (*Transfer, error) {
	if direction != "to_phone" && direction != "to_computer" {
		return nil, errors.New("geçersiz aktarım yönü")
	}
	if size < 0 || size > maxTransferSize {
		return nil, errors.New("dosya boyutu sınırı aşıldı")
	}
	name = cleanTransferName(name)
	now := time.Now().UTC()
	item := &Transfer{
		ID:        newID(),
		DeviceID:  deviceID,
		Direction: direction,
		Name:      name,
		MIME:      strings.TrimSpace(mime),
		Size:      size,
		Target:    strings.TrimSpace(target),
		State:     transferCreated,
		CreatedAt: now,
		UpdatedAt: now,
	}
	item.path = filepath.Join(t.dir, item.ID+".part")
	f, err := os.OpenFile(item.path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	t.mu.Lock()
	t.items[item.ID] = item
	t.mu.Unlock()
	return item.copy(), nil
}

// snapshot copies the record for JSON without touching the lock. Callers must
// already hold t.mu (or otherwise guarantee exclusive access).
func (t *Transfer) snapshot() *Transfer {
	return &Transfer{
		ID:         t.ID,
		DeviceID:   t.DeviceID,
		Direction:  t.Direction,
		Name:       t.Name,
		MIME:       t.MIME,
		Size:       t.Size,
		Offset:     t.Offset,
		Target:     t.Target,
		ResultPath: t.ResultPath,
		State:      t.State,
		Error:      t.Error,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
		path:       t.path,
	}
}

func (t *Transfer) copy() *Transfer {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshot()
}

func (t *TransferStore) get(id string) (*Transfer, bool) {
	t.mu.Lock()
	item, ok := t.items[id]
	t.mu.Unlock()
	return item, ok
}

func (t *TransferStore) Get(deviceID, id string) (*Transfer, bool) {
	item, ok := t.get(id)
	if !ok || item.DeviceID != deviceID {
		return nil, false
	}
	return item.copy(), true
}

func (t *TransferStore) List(deviceID string) []*Transfer {
	t.mu.Lock()
	items := make([]*Transfer, 0, len(t.items))
	for _, item := range t.items {
		if item.DeviceID == deviceID {
			items = append(items, item)
		}
	}
	t.mu.Unlock()
	out := make([]*Transfer, 0, len(items))
	for _, item := range items {
		out = append(out, item.copy())
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func (t *TransferStore) WriteAt(deviceID, id string, offset int64, r io.Reader, size int64) (*Transfer, error) {
	item, ok := t.get(id)
	if !ok || item.DeviceID != deviceID {
		return nil, os.ErrNotExist
	}
	item.mu.Lock()
	defer item.mu.Unlock()
	if item.State == transferReady || item.State == transferDone || item.State == transferImporting {
		return item.snapshot(), errors.New("aktarım zaten tamamlandı")
	}
	if offset != item.Offset {
		return item.snapshot(), fmt.Errorf("offset %d bekleniyordu, %d geldi", item.Offset, offset)
	}
	if size > 0 {
		if size > maxTransferSize {
			return item.snapshot(), errors.New("dosya boyutu sınırı aşıldı")
		}
		item.Size = size
	}
	if item.Size > 0 && offset > item.Size {
		return item.snapshot(), errors.New("offset dosya boyutunu aşıyor")
	}
	f, err := os.OpenFile(item.path, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return item.snapshot(), err
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		_ = f.Close()
		return item.snapshot(), err
	}
	limit := maxTransferChunk
	if item.Size > 0 {
		if left := item.Size - offset; left < limit {
			limit = left
		}
	}
	n, copyErr := io.Copy(f, io.LimitReader(r, limit))
	closeErr := f.Close()
	if copyErr != nil {
		return item.snapshot(), copyErr
	}
	if closeErr != nil {
		return item.snapshot(), closeErr
	}
	item.Offset += n
	if item.Size == 0 {
		item.Size = item.Offset
	}
	if item.Offset > 0 {
		item.State = transferUploading
	}
	item.UpdatedAt = time.Now().UTC()
	return item.snapshot(), nil
}

func (t *TransferStore) Complete(deviceID, id string, size int64) (*Transfer, error) {
	item, ok := t.get(id)
	if !ok || item.DeviceID != deviceID {
		return nil, os.ErrNotExist
	}
	item.mu.Lock()
	defer item.mu.Unlock()
	if item.State == transferReady || item.State == transferDone || item.State == transferImporting {
		return item.snapshot(), nil
	}
	if size > 0 {
		item.Size = size
	}
	if item.Size <= 0 {
		return item.snapshot(), errors.New("dosya boyutu bilinmiyor")
	}
	if item.Offset < item.Size {
		return item.snapshot(), fmt.Errorf("dosya eksik: %d/%d", item.Offset, item.Size)
	}
	item.State = transferReady
	item.Error = ""
	item.UpdatedAt = time.Now().UTC()
	return item.snapshot(), nil
}

func (t *TransferStore) SetState(id, state, message, resultPath string) {
	item, ok := t.get(id)
	if !ok {
		return
	}
	item.mu.Lock()
	item.State = state
	item.Error = message
	item.ResultPath = resultPath
	item.UpdatedAt = time.Now().UTC()
	item.mu.Unlock()
}

func (t *TransferStore) Open(deviceID, id string) (*os.File, *Transfer, error) {
	item, ok := t.get(id)
	if !ok || item.DeviceID != deviceID {
		return nil, nil, os.ErrNotExist
	}
	snapshot := item.copy()
	f, err := os.Open(snapshot.path)
	if err != nil {
		return nil, nil, err
	}
	return f, snapshot, nil
}

func (t *TransferStore) Delete(deviceID, id string) bool {
	item, ok := t.get(id)
	if !ok || item.DeviceID != deviceID {
		return false
	}
	t.mu.Lock()
	delete(t.items, id)
	t.mu.Unlock()
	_ = os.Remove(item.path)
	return true
}

func (t *TransferStore) Cleanup(maxAge time.Duration) {
	cutoff := time.Now().Add(-maxAge)
	var remove []*Transfer
	t.mu.Lock()
	for id, item := range t.items {
		snapshot := item.copy()
		if snapshot.UpdatedAt.Before(cutoff) {
			remove = append(remove, item)
			delete(t.items, id)
		}
	}
	t.mu.Unlock()
	for _, item := range remove {
		_ = os.Remove(item.path)
	}
}

func (t *TransferStore) CleanupLoop() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		t.Cleanup(transferTTL)
	}
}

func transferOffset(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("offset"))
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("geçersiz offset")
	}
	return n, nil
}

func transferSize(r *http.Request) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("size")), 10, 64)
	if n < 0 {
		return 0
	}
	return n
}

func (s *Server) transferCreate(w http.ResponseWriter, r *http.Request, deviceID string, direction string) {
	var in struct {
		Name      string `json:"name"`
		Size      int64  `json:"size"`
		MIME      string `json:"mime"`
		Direction string `json:"direction"`
		Target    string `json:"target"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if direction == "" {
		direction = strings.TrimSpace(in.Direction)
	}
	item, err := s.transfers.Create(deviceID, direction, in.Name, in.Size, in.MIME, in.Target)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, item)
}

func (s *Server) transferWrite(w http.ResponseWriter, r *http.Request, deviceID, id string) {
	offset, err := transferOffset(r)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTransferChunk+1024)
	item, err := s.transfers.WriteAt(deviceID, id, offset, r.Body, transferSize(r))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, 404, "aktarım bulunamadı")
			return
		}
		if strings.Contains(err.Error(), "offset") || strings.Contains(err.Error(), "tamamlandı") {
			status := http.StatusConflict
			if item != nil {
				writeJSON(w, status, map[string]any{"error": err.Error(), "offset": item.Offset, "size": item.Size, "state": item.State})
			} else {
				writeErr(w, status, err.Error())
			}
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, item)
}

func (s *Server) transferComplete(w http.ResponseWriter, r *http.Request, deviceID, id string) {
	var in struct {
		Size int64 `json:"size"`
	}
	_ = readJSON(w, r, &in)
	item, err := s.transfers.Complete(deviceID, id, in.Size)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, 404, "aktarım bulunamadı")
			return
		}
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, 200, item)
}

func (s *Server) transferGet(w http.ResponseWriter, deviceID, id string) {
	item, ok := s.transfers.Get(deviceID, id)
	if !ok {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	writeJSON(w, 200, item)
}

func (s *Server) transferContent(w http.ResponseWriter, r *http.Request, deviceID, id string) {
	f, item, err := s.transfers.Open(deviceID, id)
	if err != nil {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	defer f.Close()
	if item.State != transferReady && item.State != transferDone && item.State != transferImporting {
		writeErr(w, http.StatusConflict, "dosya henüz hazır değil")
		return
	}
	name := item.Name
	if name == "" {
		name = "athena-dosya"
	}
	safe := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(name)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+safe+"\"")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, item.UpdatedAt, f)
}

// Agent endpoints -----------------------------------------------------------

func (s *Server) agentTransferCreate(w http.ResponseWriter, r *http.Request, d *Device) {
	s.transferCreate(w, r, d.ID, "to_phone")
}

func (s *Server) agentTransferGet(w http.ResponseWriter, r *http.Request, d *Device) {
	s.transferGet(w, d.ID, r.PathValue("id"))
}

func (s *Server) agentTransferWrite(w http.ResponseWriter, r *http.Request, d *Device) {
	s.transferWrite(w, r, d.ID, r.PathValue("id"))
}

func (s *Server) agentTransferComplete(w http.ResponseWriter, r *http.Request, d *Device) {
	s.transferComplete(w, r, d.ID, r.PathValue("id"))
}

func (s *Server) agentTransferContent(w http.ResponseWriter, r *http.Request, d *Device) {
	s.transferContent(w, r, d.ID, r.PathValue("id"))
}

func (s *Server) agentTransferDelete(w http.ResponseWriter, r *http.Request, d *Device) {
	if !s.transfers.Delete(d.ID, r.PathValue("id")) {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentTransferStatus(w http.ResponseWriter, r *http.Request, d *Device) {
	item, ok := s.transfers.Get(d.ID, r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	var in struct {
		State string `json:"state"`
		Error string `json:"error"`
		Path  string `json:"path"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch in.State {
	case transferImporting, transferDone, transferError, transferReady:
	default:
		writeErr(w, 400, "geçersiz aktarım durumu")
		return
	}
	s.transfers.SetState(item.ID, in.State, strings.TrimSpace(in.Error), strings.TrimSpace(in.Path))
	updated, _ := s.transfers.Get(d.ID, item.ID)
	writeJSON(w, 200, updated)
}

// Mobile endpoints ----------------------------------------------------------

func (s *Server) deviceTransferCreate(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.deviceAllowed(r, d.ID) {
		writeErr(w, 403, "forbidden")
		return
	}
	if !d.Paired {
		writeErr(w, 409, "agent is not running on this device")
		return
	}
	if !d.Online {
		writeErr(w, 409, "device offline")
		return
	}
	s.transferCreate(w, r, d.ID, "")
}

func (s *Server) deviceTransferList(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	writeJSON(w, 200, map[string]any{"transfers": s.transfers.List(d.ID)})
}

func (s *Server) deviceTransferGet(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	s.transferGet(w, d.ID, r.PathValue("tid"))
}

func (s *Server) deviceTransferWrite(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	item, ok := s.transfers.Get(d.ID, r.PathValue("tid"))
	if !ok {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	if item.Direction != "to_computer" {
		writeErr(w, 409, "bu aktarım yüklemeye kapalı")
		return
	}
	s.transferWrite(w, r, d.ID, item.ID)
}

func (s *Server) deviceTransferComplete(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	item, ok := s.transfers.Get(d.ID, r.PathValue("tid"))
	if !ok {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	if item.Direction != "to_computer" {
		writeErr(w, 409, "bu aktarım yüklemeye kapalı")
		return
	}
	var in struct {
		Size int64 `json:"size"`
	}
	_ = readJSON(w, r, &in)
	done, err := s.transfers.Complete(d.ID, item.ID, in.Size)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.transfers.SetState(done.ID, transferImporting, "", "")
	s.store.Enqueue(d, "fs_import", map[string]any{
		"transfer_id": done.ID,
		"name":        done.Name,
		"size":        done.Size,
		"target":      done.Target,
	})
	writeJSON(w, 200, done)
}

func (s *Server) deviceTransferContent(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	s.transferContent(w, r, d.ID, r.PathValue("tid"))
}

func (s *Server) deviceTransferDelete(w http.ResponseWriter, r *http.Request) {
	d := s.store.Get(r.PathValue("id"))
	if d == nil || !s.deviceAllowed(r, d.ID) {
		writeErr(w, 404, "device not found")
		return
	}
	if !s.transfers.Delete(d.ID, r.PathValue("tid")) {
		writeErr(w, 404, "aktarım bulunamadı")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
