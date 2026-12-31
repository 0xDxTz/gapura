package node

import (
	"context"
	"os"
	"path/filepath"
)

// systemVariables describe the machine and the user. Programs do not start, or
// do not find their own directories, without them.
var systemVariables = []string{
	"ALLUSERSPROFILE", "APPDATA", "COMMONPROGRAMFILES", "COMPUTERNAME", "COMSPEC", "LOCALAPPDATA", "NUMBER_OF_PROCESSORS", "OS",
	"PATHEXT", "PROCESSOR_ARCHITECTURE", "PROCESSOR_IDENTIFIER", "PROGRAMDATA", "PROGRAMFILES", "PUBLIC", "SYSTEMDRIVE", "SYSTEMROOT",
	"TEMP", "TMP", "USERNAME", "USERPROFILE", "WINDIR",
}

// basicEnv is what every process expects to find in its environment. HOME is
// for the scripts; Windows programs look at USERPROFILE.
func (s *server) basicEnv(ctx context.Context, home string) (map[string]string, error) {
	tools, err := s.n.runtimes.Shell(ctx, s.say)
	if err != nil {
		return nil, err
	}
	windir := os.Getenv("SYSTEMROOT")
	env := map[string]string{
		"HOME": home, "LANG": "C.UTF-8", "TERM": "xterm-256color",
		"PATH": tools + ";" + filepath.Join(windir, "System32") + ";" + windir,
	}
	for _, name := range systemVariables {
		if v, ok := os.LookupEnv(name); ok {
			env[name] = v
		}
	}
	return env, nil
}

// javaEnv: Java would write to a pipe in the character set of old Windows
// programs. Version 8 does not know the variable and is left as it is.
var javaEnv = map[string]string{
	"JDK_JAVA_OPTIONS": "-Dstdout.encoding=UTF-8 -Dstderr.encoding=UTF-8 -Dsun.stdout.encoding=UTF-8 -Dsun.stderr.encoding=UTF-8",
}

// shell is the command that runs a script of a template. The script is in a
// file, because Windows leaves it to each program to take a command line apart.
func (s *server) shell(script string, install bool) ([]string, error) {
	tools := s.n.runtimes.ShellDir()
	file := filepath.Join(s.runDir(), "start.sh")
	argv := []string{filepath.Join(tools, "sh.exe"), file}
	if install {
		file = filepath.Join(s.runDir(), "install.sh")
		argv = []string{filepath.Join(tools, "bash.exe"), "-euo", "pipefail", file}
	}
	return argv, writeFile(file, []byte(script+"\n"))
}
