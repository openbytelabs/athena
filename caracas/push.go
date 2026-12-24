package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

type Pusher struct {
	mu         sync.Mutex
	key        *ecdsa.PrivateKey
	keyID      string
	teamID     string
	topic      string
	production bool
	client     *http.Client
	token      string
	expires    time.Time
}

func newPusher() *Pusher {
	p := &Pusher{
		keyID:      os.Getenv("APNS_KEY_ID"),
		teamID:     os.Getenv("APNS_TEAM_ID"),
		topic:      env("APNS_BUNDLE_ID", "com.openbyte.Caracas"),
		production: os.Getenv("APNS_ENVIRONMENT") == "production",
		client:     &http.Client{Timeout: 12 * time.Second},
	}
	raw := os.Getenv("APNS_KEY")
	if raw == "" {
		return p
	}
	if data, err := os.ReadFile(raw); err == nil {
		raw = string(data)
	}
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		log.Printf("apns: invalid private key")
		return p
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		log.Printf("apns: %v", err)
		return p
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		log.Printf("apns: key is not ecdsa")
		return p
	}
	p.key = key
	return p
}

func (p *Pusher) jwt() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token != "" && time.Now().Before(p.expires) {
		return p.token, nil
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","kid":"` + p.keyID + `"}`))
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + p.teamID + `","iat":` + strconv.FormatInt(time.Now().Unix(), 10) + `}`))
	input := header + "." + claims
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	p.token = input + "." + base64.RawURLEncoding.EncodeToString(sig)
	p.expires = time.Now().Add(45 * time.Minute)
	return p.token, nil
}

func (p *Pusher) Send(n Notice, tokens []PushToken) {
	if p.key == nil || p.keyID == "" || p.teamID == "" || len(tokens) == 0 {
		return
	}
	token, err := p.jwt()
	if err != nil {
		log.Printf("apns: %v", err)
		return
	}
	host := "https://api.sandbox.push.apple.com"
	if p.production {
		host = "https://api.push.apple.com"
	}
	payload, _ := json.Marshal(map[string]any{
		"aps": map[string]any{
			"alert":             map[string]string{"title": "Caracas", "body": n.Message},
			"sound":             "default",
			"content-available": 1,
		},
		"device_id": n.DeviceID,
		"kind":      n.Kind,
	})
	for _, t := range tokens {
		req, err := http.NewRequest("POST", host+"/3/device/"+t.Token, bytes.NewReader(payload))
		if err != nil {
			continue
		}
		req.Header.Set("authorization", "bearer "+token)
		req.Header.Set("apns-topic", p.topic)
		req.Header.Set("apns-push-type", "alert")
		req.Header.Set("apns-priority", "10")
		resp, err := p.client.Do(req)
		if err != nil {
			log.Printf("apns: %v", err)
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			log.Printf("apns: status %d", resp.StatusCode)
		}
	}
}
