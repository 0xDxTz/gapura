// Package registry persists the set of server specs this agent manages,
// so a restart can be replayed and the agent survives its own restart
// without losing track of what it's supposed to be running.
package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/0xDxTz/game-panel/agent/internal/supervisor"
)

type Registry struct {
	path string
	mu   sync.Mutex
	data map[string]supervisor.ServerSpec
}

func Open(path string) (*Registry, error) {
	r := &Registry{path: path, data: map[string]supervisor.ServerSpec{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return r, nil
		}
		return nil, fmt.Errorf("read registry: %w", err)
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &r.data); err != nil {
			return nil, fmt.Errorf("parse registry: %w", err)
		}
	}
	return r, nil
}

func (r *Registry) Put(spec supervisor.ServerSpec) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[spec.ID] = spec
	return r.saveLocked()
}

func (r *Registry) Get(id string) (supervisor.ServerSpec, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.data[id]
	return s, ok
}

func (r *Registry) List() []supervisor.ServerSpec {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]supervisor.ServerSpec, 0, len(r.data))
	for _, s := range r.data {
		out = append(out, s)
	}
	return out
}

func (r *Registry) Delete(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.data, id)
	return r.saveLocked()
}

func (r *Registry) saveLocked() error {
	b, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}
