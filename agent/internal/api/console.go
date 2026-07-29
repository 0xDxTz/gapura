package api

import (
	"bufio"
	"context"
	"log"
	"net/http"
	"os/exec"

	"github.com/gorilla/websocket"

	"github.com/0xDxTz/game-panel/agent/internal/registry"
	"github.com/0xDxTz/game-panel/agent/internal/supervisor"
)

var upgrader = websocket.Upgrader{
	// This endpoint is only ever dialed by the panel (a server-to-server
	// hop, not a browser), so origin checks don't apply here.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// consoleStream tails `journalctl --user -u gp-<id> -f` and streams each
// line as a WS text message until the client disconnects.
func consoleStream(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !supervisor.ValidID(id) {
			http.Error(w, "invalid server id", http.StatusBadRequest)
			return
		}
		if _, ok := reg.Get(id); !ok {
			http.Error(w, "server not found", http.StatusNotFound)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("console upgrade failed: %v", err)
			return
		}
		defer conn.Close()

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		cmd := exec.CommandContext(ctx, "journalctl", "--user", "-u", "gp-"+id, "-f", "-n", "50", "-o", "cat")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("error: "+err.Error()))
			return
		}
		if err := cmd.Start(); err != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("error: "+err.Error()))
			return
		}
		defer cmd.Wait() //nolint:errcheck // best-effort reap; ctx cancel already kills the process

		// Detect client-initiated close so we can cancel journalctl promptly.
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					cancel()
					return
				}
			}
		}()

		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if err := conn.WriteMessage(websocket.TextMessage, scanner.Bytes()); err != nil {
				cancel()
				return
			}
		}
	}
}
