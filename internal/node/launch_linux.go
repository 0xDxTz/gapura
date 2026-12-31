package node

import "context"

const systemPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/games"

// basicEnv is what every process expects to find in its environment.
func (s *server) basicEnv(_ context.Context, home string) (map[string]string, error) {
	return map[string]string{
		"HOME": home, "USER": "game", "LOGNAME": "game", "SHELL": "/bin/sh", "PWD": home,
		"LANG": "C.UTF-8", "TERM": "xterm-256color", "PATH": systemPath,
	}, nil
}
