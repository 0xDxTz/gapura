package node

import (
	"context"
	"os"
)

// basicEnv is what every process expects to find in its environment.
func (s *server) basicEnv(_ context.Context, home string) (map[string]string, error) {
	tools, err := s.n.runtimes.Tools()
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"HOME": home, "USER": "game", "LOGNAME": "game", "SHELL": "/bin/sh", "PWD": home, "TMPDIR": os.TempDir(),
		"LANG": "en_US.UTF-8", "TERM": "xterm-256color", "PATH": tools + ":/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin",
	}, nil
}
