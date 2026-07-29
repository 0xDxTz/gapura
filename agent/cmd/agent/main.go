package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/0xDxTz/game-panel/agent/internal/api"
	"github.com/0xDxTz/game-panel/agent/internal/config"
	"github.com/0xDxTz/game-panel/agent/internal/daemon"
	"github.com/0xDxTz/game-panel/agent/internal/registry"
	"github.com/0xDxTz/game-panel/agent/internal/supervisor"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	reg, err := registry.Open(cfg.StateFile)
	if err != nil {
		log.Fatalf("open registry: %v", err)
	}
	sup := supervisor.NewSystemd()

	httpSrv := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: api.New(cfg.NodeToken, cfg.DataDir, reg, sup),
	}

	go func() {
		log.Printf("agent API listening on %s", cfg.ListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("agent API error: %v", err)
		}
	}()

	d := daemon.New(cfg)
	go func() {
		log.Printf("agent starting, panel=%s node=%s", cfg.PanelURL, cfg.NodeID)
		if err := d.Run(ctx); err != nil {
			log.Fatalf("agent error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
}
