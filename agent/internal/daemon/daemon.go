package daemon

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/0xDxTz/game-panel/agent/internal/config"
)

type Daemon struct {
	cfg    config.Config
	client *http.Client
}

func New(cfg config.Config) *Daemon {
	return &Daemon{
		cfg:    cfg,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// Run blocks, sending periodic heartbeats to the panel until ctx is cancelled.
func (d *Daemon) Run(ctx context.Context) error {
	interval, err := time.ParseDuration(d.cfg.HeartbeatInterval)
	if err != nil {
		return fmt.Errorf("parse heartbeat interval: %w", err)
	}
	if d.cfg.NodeID == "" || d.cfg.NodeToken == "" {
		return fmt.Errorf("AGENT_NODE_ID and AGENT_NODE_TOKEN must be set")
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	if err := d.heartbeat(ctx); err != nil {
		log.Printf("initial heartbeat failed: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := d.heartbeat(ctx); err != nil {
				log.Printf("heartbeat failed: %v", err)
			}
		}
	}
}

func (d *Daemon) heartbeat(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/nodes/%s/heartbeat", d.cfg.PanelURL, d.cfg.NodeID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Node-Token", d.cfg.NodeToken)

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("panel returned %s", resp.Status)
	}
	log.Printf("heartbeat ok")
	return nil
}
