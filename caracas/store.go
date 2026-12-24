package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const offlineAfter = 6 * time.Minute

type Device struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	OS           string    `json:"os"`
	TailscaleIP  string    `json:"tailscale_ip"`
	Token        string    `json:"token"`
	Paired       bool      `json:"paired"`
	Online       bool      `json:"online"`
	AudioDown    bool      `json:"audio_down"`
	AudioUp      bool      `json:"audio_up"`
	PairCode     string    `json:"pair_code,omitempty"`
	PairUntil    time.Time `json:"pair_until,omitempty"`
	E2EPub       string    `json:"e2e_pub,omitempty"`
	MobileE2EPub string    `json:"mobile_e2e_pub,omitempty"`
	MobileTokens []string  `json:"mobile_tokens,omitempty"`
	LastSeen     time.Time `json:"last_seen"`
	CreatedAt    time.Time `json:"created_at"`
}

type Notice struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Kind       string    `json:"kind"`
	Message    string    `json:"message"`
	CreatedAt  time.Time `json:"created_at"`
}

type PushToken struct {
	Token     string    `json:"token"`
	Platform  string    `json:"platform"`
	CreatedAt time.Time `json:"created_at"`
}

type Command struct {
	ID      string         `json:"id"`
	Action  string         `json:"action"`
	Params  map[string]any `json:"params"`
	Created time.Time      `json:"created_at"`
	done    chan Result
}

type Result struct {
	OK     bool   `json:"ok"`
	Output string `json:"output"`
	Data   string `json:"data"`
	Enc    bool   `json:"enc,omitempty"`
}

type AudioBuf struct {
	Seq    int      `json:"seq"`
	Chunks []string `json:"chunks"`
	Wake   chan struct{}
}

type FrameBuf struct {
	Seq      int
	Data     string
	At       time.Time
	LastPull time.Time
	Wake     chan struct{}
}

type Store struct {
	mu      sync.Mutex
	path    string
	Devices []*Device                `json:"devices"`
	Notices []Notice                 `json:"notices"`
	Tokens  []PushToken              `json:"push_tokens"`
	Audio   map[string]*AudioBuf     `json:"-"` // agent -> phone
	AudioUp map[string]*AudioBuf     `json:"-"` // phone -> agent
	Listen  map[string]time.Time     `json:"-"` // phone is pulling the mic stream
	Pending map[string][]*Command    `json:"-"`
	Active  map[string]*Command      `json:"-"`
	Wake    map[string]chan struct{} `json:"-"`
	Frames  map[string]*FrameBuf     `json:"-"`
	Stream  *streamHub               `json:"-"`
	Signal  *signalHub               `json:"-"`
}

func NewStore(path string) (*Store, error) {
	s := &Store{
		path:    path,
		Audio:   map[string]*AudioBuf{},
		AudioUp: map[string]*AudioBuf{},
		Listen:  map[string]time.Time{},
		Pending: map[string][]*Command{},
		Active:  map[string]*Command{},
		Wake:    map[string]chan struct{}{},
		Frames:  map[string]*FrameBuf{},
		Stream:  newStreamHub(),
	}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if s.Devices == nil {
		s.Devices = []*Device{}
	}
	if s.Notices == nil {
		s.Notices = []Notice{}
	}
	if s.Tokens == nil {
		s.Tokens = []PushToken{}
	}
	return s, nil
}

func newID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func newCode() string {
	b := make([]byte, 4)
	rand.Read(b)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(b)%1000000)
}

func (s *Store) Save() {
	s.mu.Lock()
	data, err := json.MarshalIndent(struct {
		Devices []*Device   `json:"devices"`
		Notices []Notice    `json:"notices"`
		Tokens  []PushToken `json:"push_tokens"`
	}{s.Devices, s.Notices, s.Tokens}, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	os.Rename(tmp, s.path)
}

func (s *Store) Get(id string) *Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Devices {
		if d.ID == id {
			c := *d
			c.Online = d.Paired && time.Since(d.LastSeen) < offlineAfter
			return &c
		}
	}
	return nil
}

func (s *Store) ByToken(token string) *Device {
	if token == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Devices {
		if d.Token == token && d.Token != "" {
			c := *d
			c.Online = d.Paired && time.Since(d.LastSeen) < offlineAfter
			return &c
		}
	}
	return nil
}

func (s *Store) ByPairCode(code string) *Device {
	if code == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, d := range s.Devices {
		if d.PairCode == code && now.Before(d.PairUntil) {
			c := *d
			return &c
		}
	}
	return nil
}

func (s *Store) ByMobileToken(token string) *Device {
	if token == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Devices {
		if !d.Paired {
			continue
		}
		for _, t := range d.MobileTokens {
			if t == token {
				c := *d
				c.Online = time.Since(d.LastSeen) < offlineAfter
				return &c
			}
		}
	}
	return nil
}

func (s *Store) ByIP(ip string) *Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.Devices {
		if d.TailscaleIP == ip {
			c := *d
			c.Online = d.Paired && time.Since(d.LastSeen) < offlineAfter
			return &c
		}
	}
	return nil
}

func (s *Store) Mutate(id string, fn func(*Device)) *Device {
	s.mu.Lock()
	var copy *Device
	for _, d := range s.Devices {
		if d.ID == id {
			fn(d)
			c := *d
			c.Online = d.Paired && time.Since(d.LastSeen) < offlineAfter
			copy = &c
			break
		}
	}
	s.mu.Unlock()
	if copy != nil {
		s.Save()
	}
	return copy
}

func (s *Store) Add(d *Device) {
	s.mu.Lock()
	s.Devices = append(s.Devices, d)
	s.mu.Unlock()
	s.Save()
}

func (s *Store) Update(d *Device) {
	s.mu.Lock()
	for i, x := range s.Devices {
		if x.ID == d.ID {
			s.Devices[i] = d
		}
	}
	s.mu.Unlock()
	s.Save()
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	removed := false
	for i, d := range s.Devices {
		if d.ID == id {
			s.Devices = append(s.Devices[:i], s.Devices[i+1:]...)
			removed = true
			break
		}
	}
	delete(s.Pending, id)
	delete(s.Audio, id)
	delete(s.AudioUp, id)
	delete(s.Listen, id)
	delete(s.Frames, id)
	s.mu.Unlock()
	if removed {
		s.Save()
	}
	return removed
}

func (s *Store) List() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.Devices))
	now := time.Now()
	for _, d := range s.Devices {
		c := *d
		c.Online = d.Paired && now.Sub(d.LastSeen) < offlineAfter
		out = append(out, c)
	}
	return out
}

func (s *Store) Touch(id string) {
	s.mu.Lock()
	for _, d := range s.Devices {
		if d.ID == id {
			d.Online = true
			d.LastSeen = time.Now().UTC()
			break
		}
	}
	s.mu.Unlock()
}

func (s *Store) AddNotice(d *Device, kind, message string) Notice {
	n := Notice{ID: newID(), DeviceID: d.ID, DeviceName: d.Name, Kind: kind, Message: message, CreatedAt: time.Now().UTC()}
	s.mu.Lock()
	s.Notices = append(s.Notices, n)
	if len(s.Notices) > 200 {
		s.Notices = s.Notices[len(s.Notices)-200:]
	}
	s.mu.Unlock()
	s.Save()
	return n
}

func (s *Store) NoticesList() []Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Notice, len(s.Notices))
	copy(out, s.Notices)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

func (s *Store) AddPush(t PushToken) {
	s.mu.Lock()
	for i, x := range s.Tokens {
		if x.Token == t.Token {
			s.Tokens[i] = t
			s.mu.Unlock()
			s.Save()
			return
		}
	}
	s.Tokens = append(s.Tokens, t)
	s.mu.Unlock()
	s.Save()
}

func (s *Store) PushTokens() []PushToken {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]PushToken, len(s.Tokens))
	copy(out, s.Tokens)
	return out
}

func coalescableMove(action string, params map[string]any) bool {
	if action != "mouse" {
		return false
	}
	switch v := params["click"].(type) {
	case bool:
		if v {
			return false
		}
	case string:
		if v == "1" || strings.EqualFold(v, "true") {
			return false
		}
	}
	sub, _ := params["action"].(string)
	switch strings.ToLower(strings.TrimSpace(sub)) {
	case "", "move":
		return true
	}
	return false
}

func (s *Store) Enqueue(d *Device, action string, params map[string]any) *Command {
	if params == nil {
		params = map[string]any{}
	}
	c := &Command{ID: newID(), Action: action, Params: params, Created: time.Now().UTC(), done: make(chan Result, 1)}
	s.mu.Lock()
	if coalescableMove(action, params) {
		kept := s.Pending[d.ID][:0]
		for _, pending := range s.Pending[d.ID] {
			if coalescableMove(pending.Action, pending.Params) {
				select {
				case pending.done <- Result{OK: true, Output: "superseded"}:
				default:
				}
				continue
			}
			kept = append(kept, pending)
		}
		s.Pending[d.ID] = kept
	}
	s.Pending[d.ID] = append(s.Pending[d.ID], c)
	s.Active[c.ID] = c
	for id, old := range s.Active {
		if time.Since(old.Created) > 10*time.Minute {
			delete(s.Active, id)
		}
	}
	wake := s.Wake[d.ID]
	if wake == nil {
		wake = make(chan struct{}, 1)
		s.Wake[d.ID] = wake
	}
	s.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
	return c
}

func commandPriority(action string) int {
	switch action {
	case "mouse", "click", "scroll":
		return 0
	case "screen":
		return 2
	default:
		return 1
	}
}

func (s *Store) TakeCommands(deviceID string) []*Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	cmds := s.Pending[deviceID]
	if len(cmds) == 0 {
		return nil
	}
	delete(s.Pending, deviceID)
	sort.SliceStable(cmds, func(i, j int) bool {
		return commandPriority(cmds[i].Action) < commandPriority(cmds[j].Action)
	})
	return cmds
}

func (s *Store) WakeChan(deviceID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Wake[deviceID] == nil {
		s.Wake[deviceID] = make(chan struct{}, 1)
	}
	return s.Wake[deviceID]
}

func (s *Store) Finish(id string, r Result) bool {
	s.mu.Lock()
	c := s.Active[id]
	s.mu.Unlock()
	if c == nil {
		return false
	}
	select {
	case c.done <- r:
	default:
	}
	return true
}

func (s *Store) Wait(id string, timeout time.Duration) (*Result, bool) {
	s.mu.Lock()
	c := s.Active[id]
	s.mu.Unlock()
	if c == nil {
		return nil, false
	}
	if timeout <= 0 {
		select {
		case r := <-c.done:
			return &r, true
		default:
			return nil, true
		}
	}
	select {
	case r := <-c.done:
		return &r, true
	case <-time.After(timeout):
		return nil, true
	}
}

func (s *Store) pushAudio(bufs map[string]*AudioBuf, deviceID, chunk string) {
	s.mu.Lock()
	b := bufs[deviceID]
	if b == nil {
		b = &AudioBuf{Wake: make(chan struct{}, 1)}
		bufs[deviceID] = b
	}
	b.Seq++
	b.Chunks = append(b.Chunks, chunk)
	if len(b.Chunks) > 40 {
		b.Chunks = b.Chunks[len(b.Chunks)-40:]
	}
	wake := b.Wake
	s.mu.Unlock()
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

func (s *Store) audioSince(bufs map[string]*AudioBuf, deviceID string, after int) (int, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := bufs[deviceID]
	if b == nil {
		return 0, nil
	}
	start := after - (b.Seq - len(b.Chunks))
	if start < 0 {
		start = 0
	}
	if start > len(b.Chunks) {
		start = len(b.Chunks)
	}
	out := make([]string, len(b.Chunks)-start)
	copy(out, b.Chunks[start:])
	return b.Seq, out
}

func (s *Store) audioWake(bufs map[string]*AudioBuf, deviceID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := bufs[deviceID]
	if b == nil {
		b = &AudioBuf{Wake: make(chan struct{}, 1)}
		bufs[deviceID] = b
	}
	if b.Wake == nil {
		b.Wake = make(chan struct{}, 1)
	}
	return b.Wake
}

func (s *Store) PushAudio(deviceID, chunk string) {
	s.pushAudio(s.Audio, deviceID, chunk)
}

func (s *Store) PushAudioUp(deviceID, chunk string) {
	s.pushAudio(s.AudioUp, deviceID, chunk)
}

func (s *Store) AudioSince(deviceID string, after int) (int, []string) {
	return s.audioSince(s.Audio, deviceID, after)
}

func (s *Store) AudioUpSince(deviceID string, after int) (int, []string) {
	return s.audioSince(s.AudioUp, deviceID, after)
}

func (s *Store) waitAudio(bufs map[string]*AudioBuf, deviceID string, after int, timeout time.Duration) (int, []string) {
	if timeout <= 0 {
		return s.audioSince(bufs, deviceID, after)
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		seq, chunks := s.audioSince(bufs, deviceID, after)
		if len(chunks) > 0 {
			return seq, chunks
		}
		wake := s.audioWake(bufs, deviceID)
		// Re-check after grabbing the wake channel to close the add/read race.
		if seq, chunks = s.audioSince(bufs, deviceID, after); len(chunks) > 0 {
			return seq, chunks
		}
		select {
		case <-wake:
		case <-deadline.C:
			return s.audioSince(bufs, deviceID, after)
		}
	}
}

func (s *Store) WaitAudio(deviceID string, after int, timeout time.Duration) (int, []string) {
	return s.waitAudio(s.Audio, deviceID, after, timeout)
}

func (s *Store) TouchAudioListener(deviceID string) {
	s.mu.Lock()
	s.Listen[deviceID] = time.Now()
	s.mu.Unlock()
}

func (s *Store) AudioListenerActive(deviceID string, window time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.Listen[deviceID]
	return !at.IsZero() && time.Since(at) < window
}

func (s *Store) WaitAudioUp(deviceID string, after int, timeout time.Duration) (int, []string) {
	return s.waitAudio(s.AudioUp, deviceID, after, timeout)
}

func (s *Store) ensureHub() *streamHub {
	s.mu.Lock()
	if s.Stream == nil {
		s.Stream = newStreamHub()
	}
	hub := s.Stream
	s.mu.Unlock()
	return hub
}

func (s *Store) relayFrame(deviceID string, data []byte) {
	s.TouchFramePull(deviceID)
	s.PushFrame(deviceID, base64.StdEncoding.EncodeToString(data))
	s.ensureHub().relay(deviceID, data)
}

func (s *Store) frameBufLocked(deviceID string) *FrameBuf {
	b := s.Frames[deviceID]
	if b == nil {
		b = &FrameBuf{Wake: make(chan struct{}, 1)}
		s.Frames[deviceID] = b
	}
	if b.Wake == nil {
		b.Wake = make(chan struct{}, 1)
	}
	return b
}

func (s *Store) PushFrame(deviceID, data string) int {
	s.mu.Lock()
	b := s.frameBufLocked(deviceID)
	b.Seq++
	b.Data = data
	b.At = time.Now()
	wake := b.Wake
	seq := b.Seq
	s.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
	return seq
}

func (s *Store) frameSince(deviceID string, after int) (int, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.Frames[deviceID]
	if b == nil || b.Seq <= after || b.Data == "" {
		return 0, "", false
	}
	return b.Seq, b.Data, true
}

func (s *Store) LatestFrame(deviceID string, after int, timeout time.Duration) (int, string, bool) {
	if seq, data, ok := s.frameSince(deviceID, after); ok {
		return seq, data, true
	}
	if timeout <= 0 {
		return 0, "", false
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		s.mu.Lock()
		wake := s.frameBufLocked(deviceID).Wake
		s.mu.Unlock()
		if seq, data, ok := s.frameSince(deviceID, after); ok {
			return seq, data, true
		}
		select {
		case <-wake:
		case <-deadline.C:
			return s.frameSince(deviceID, after)
		}
	}
}

func (s *Store) HasFreshFrame(deviceID string, maxAge time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.Frames[deviceID]
	return b != nil && b.Seq > 0 && b.Data != "" && time.Since(b.At) < maxAge
}

func (s *Store) TouchFramePull(deviceID string) {
	s.mu.Lock()
	s.frameBufLocked(deviceID).LastPull = time.Now()
	s.mu.Unlock()
}

func (s *Store) FrameWatching(deviceID string, within time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.Frames[deviceID]
	return b != nil && !b.LastPull.IsZero() && time.Since(b.LastPull) < within
}

func (s *Store) FrameSeq(deviceID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.Frames[deviceID]; b != nil {
		return b.Seq
	}
	return 0
}

func (s *Store) SweepOffline() []*Device {
	s.mu.Lock()
	var lost []*Device
	now := time.Now()
	for _, d := range s.Devices {
		if d.Online && now.Sub(d.LastSeen) >= offlineAfter {
			d.Online = false
			lost = append(lost, d)
		}
	}
	s.mu.Unlock()
	if len(lost) > 0 {
		s.Save()
	}
	return lost
}
