package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/0xDxTz/game-panel/agent/internal/config"
	"github.com/0xDxTz/game-panel/agent/internal/daemon"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	d := daemon.New(cfg)

	log.Printf("agent starting, panel=%s node=%s", cfg.PanelURL, cfg.NodeID)
	if err := d.Run(ctx); err != nil {
		log.Fatalf("agent error: %v", err)
	}
}
