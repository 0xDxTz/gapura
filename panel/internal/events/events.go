// Package events dispatches panel activity to registered plugin webhooks —
// the extension mechanism: a plugin is any HTTP endpoint, in any language,
// that receives signed JSON POSTs. No in-process code, no Go plugin ABI.
package events

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/0xDxTz/game-panel/panel/internal/store"
)

type Dispatcher struct {
	store  *store.Store
	client *http.Client
}

func NewDispatcher(s *store.Store) *Dispatcher {
	return &Dispatcher{
		store:  s,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

type envelope struct {
	Event     string `json:"event"`
	Data      any    `json:"data"`
	Timestamp string `json:"timestamp"`
}

// Emit fans the event out to every enabled plugin subscribed to eventType
// (or "*"), each as an independent goroutine so a slow or dead webhook
// can't block the request that triggered the event.
func (d *Dispatcher) Emit(eventType string, data any) {
	plugins, err := d.store.PluginsForEvent(eventType)
	if err != nil {
		log.Printf("events: lookup plugins for %s: %v", eventType, err)
		return
	}
	if len(plugins) == 0 {
		return
	}

	body, err := json.Marshal(envelope{
		Event:     eventType,
		Data:      data,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		log.Printf("events: marshal %s payload: %v", eventType, err)
		return
	}

	for _, p := range plugins {
		go d.deliver(p, body)
	}
}

func (d *Dispatcher) deliver(p store.Plugin, body []byte) {
	mac := hmac.New(sha256.New, []byte(p.Secret))
	mac.Write(body)
	signature := hex.EncodeToString(mac.Sum(nil))

	req, err := http.NewRequest(http.MethodPost, p.WebhookURL, bytes.NewReader(body))
	if err != nil {
		log.Printf("events: build request for plugin %q: %v", p.Name, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature-256", "sha256="+signature)

	resp, err := d.client.Do(req)
	if err != nil {
		log.Printf("events: deliver to plugin %q (%s): %v", p.Name, p.WebhookURL, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Printf("events: plugin %q returned %s", p.Name, resp.Status)
	}
}
