//go:build unix

package node

// shell is the command that runs a script of a template.
func (s *server) shell(script string, install bool) ([]string, error) {
	if install {
		return []string{"/bin/bash", "-euo", "pipefail", "-c", script}, nil
	}
	return []string{"/bin/sh", "-c", script}, nil
}

// javaEnv is what Java needs to be told here.
var javaEnv map[string]string
