package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/0xDxTz/game-panel/agent/internal/registry"
	"github.com/0xDxTz/game-panel/agent/internal/supervisor"
)

type server struct {
	supervisor.ServerSpec
	supervisor.ServerStatus
}

func New(nodeToken, dataDir string, reg *registry.Registry, sup supervisor.Supervisor) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /servers", createServer(reg, sup, dataDir))
	mux.HandleFunc("GET /servers", listServers(reg, sup))
	mux.HandleFunc("GET /servers/{id}", getServer(reg, sup))
	mux.HandleFunc("POST /servers/{id}/start", startServer(reg, sup))
	mux.HandleFunc("POST /servers/{id}/stop", stopServer(sup))
	mux.HandleFunc("POST /servers/{id}/restart", restartServer(reg, sup))
	mux.HandleFunc("GET /servers/{id}/console", consoleStream(reg))

	mux.HandleFunc("GET /servers/{id}/files", listFiles(reg))
	mux.HandleFunc("GET /servers/{id}/files/content", readFile(reg))
	mux.HandleFunc("PUT /servers/{id}/files/content", writeFile(reg))
	mux.HandleFunc("DELETE /servers/{id}/files", deleteFile(reg))
	mux.HandleFunc("POST /servers/{id}/files/mkdir", mkdirFile(reg))
	mux.HandleFunc("POST /servers/{id}/files/unzip", unzipFile(reg))

	return authMiddleware(nodeToken, mux)
}

func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Node-Token") != token {
			writeErr(w, http.StatusUnauthorized, "invalid node token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func createServer(reg *registry.Registry, sup supervisor.Supervisor, dataDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var spec supervisor.ServerSpec
		if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid body")
			return
		}
		if !supervisor.ValidID(spec.ID) {
			writeErr(w, http.StatusBadRequest, "id must match ^[a-zA-Z0-9_-]+$")
			return
		}
		if len(spec.Command) == 0 {
			writeErr(w, http.StatusBadRequest, "command required")
			return
		}
		if spec.WorkDir == "" {
			spec.WorkDir = filepath.Join(dataDir, spec.ID)
		}
		if err := os.MkdirAll(spec.WorkDir, 0o755); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("create workdir: %v", err))
			return
		}

		if err := reg.Put(spec); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := sup.Start(r.Context(), spec); err != nil {
			log.Printf("start %s failed: %v", spec.ID, err)
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeStatus(w, r.Context(), http.StatusCreated, sup, spec)
	}
}

func listServers(reg *registry.Registry, sup supervisor.Supervisor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		specs := reg.List()
		out := make([]server, 0, len(specs))
		for _, spec := range specs {
			st, _ := sup.Status(r.Context(), spec.ID)
			out = append(out, server{ServerSpec: spec, ServerStatus: st})
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func getServer(reg *registry.Registry, sup supervisor.Supervisor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		spec, ok := reg.Get(id)
		if !ok {
			writeErr(w, http.StatusNotFound, "server not found")
			return
		}
		writeStatus(w, r.Context(), http.StatusOK, sup, spec)
	}
}

func startServer(reg *registry.Registry, sup supervisor.Supervisor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		spec, ok := reg.Get(id)
		if !ok {
			writeErr(w, http.StatusNotFound, "server not found")
			return
		}
		if err := sup.Start(r.Context(), spec); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeStatus(w, r.Context(), http.StatusOK, sup, spec)
	}
}

func stopServer(sup supervisor.Supervisor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := sup.Stop(r.Context(), id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		st, _ := sup.Status(r.Context(), id)
		writeJSON(w, http.StatusOK, st)
	}
}

func restartServer(reg *registry.Registry, sup supervisor.Supervisor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		spec, ok := reg.Get(id)
		if !ok {
			writeErr(w, http.StatusNotFound, "server not found")
			return
		}
		if err := sup.Stop(r.Context(), id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := sup.Start(r.Context(), spec); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeStatus(w, r.Context(), http.StatusOK, sup, spec)
	}
}

func writeStatus(w http.ResponseWriter, ctx context.Context, code int, sup supervisor.Supervisor, spec supervisor.ServerSpec) {
	st, _ := sup.Status(ctx, spec.ID)
	writeJSON(w, code, server{ServerSpec: spec, ServerStatus: st})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
