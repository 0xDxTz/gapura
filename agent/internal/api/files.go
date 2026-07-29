package api

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/0xDxTz/game-panel/agent/internal/files"
	"github.com/0xDxTz/game-panel/agent/internal/registry"
)

func serverWorkdir(reg *registry.Registry, w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	spec, ok := reg.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "server not found")
		return "", false
	}
	return spec.WorkDir, true
}

func fileErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, files.ErrOutsideRoot):
		writeErr(w, http.StatusBadRequest, "path escapes server working directory")
	case errors.Is(err, os.ErrNotExist):
		writeErr(w, http.StatusNotFound, "not found")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func listFiles(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		entries, err := files.List(root, r.URL.Query().Get("path"))
		if err != nil {
			fileErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

func readFile(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		f, err := files.Read(root, r.URL.Query().Get("path"))
		if err != nil {
			fileErr(w, err)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.Copy(w, f)
	}
}

func writeFile(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		defer r.Body.Close()
		if err := files.Write(root, r.URL.Query().Get("path"), r.Body); err != nil {
			fileErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func deleteFile(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		if err := files.Delete(root, r.URL.Query().Get("path")); err != nil {
			fileErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func mkdirFile(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		if err := files.Mkdir(root, r.URL.Query().Get("path")); err != nil {
			fileErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func unzipFile(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, ok := serverWorkdir(reg, w, r)
		if !ok {
			return
		}
		path := r.URL.Query().Get("path")
		dest := r.URL.Query().Get("dest")
		if dest == "" {
			dest = filepath.Dir(path)
		}
		if err := files.Unzip(root, path, dest); err != nil {
			fileErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
