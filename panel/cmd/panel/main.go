package main

import (
	"log"

	"github.com/0xDxTz/game-panel/panel/internal/config"
	"github.com/0xDxTz/game-panel/panel/internal/events"
	httpserver "github.com/0xDxTz/game-panel/panel/internal/http"
	"github.com/0xDxTz/game-panel/panel/internal/store"
)

func main() {
	cfg := config.Load()

	s, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer s.Close()

	disp := events.NewDispatcher(s)
	app := httpserver.New(s, disp)

	log.Printf("panel listening on %s", cfg.ListenAddr)
	if err := app.Listen(cfg.ListenAddr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
