package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/node/shim"
)

// stopGames ends what outlived the panel, for an uninstaller on systems where
// no service manager knows the games. A running node would only start them again.
func stopGames(args []string) error {
	f := newFlags("stop-games")
	wait := f.Duration("wait", 5*time.Minute, "how long the servers may take to save")
	if err := f.parse(args, 0); err != nil {
		return err
	}
	runs, err := filepath.Glob(filepath.Join(f.data, "node", "run", "*"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *wait)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed error
	for _, dir := range runs {
		if shim.PID(dir) == 0 {
			continue
		}
		id := filepath.Base(dir)
		fmt.Printf("Stopping %s.\n", id)
		wg.Go(func() {
			err := shim.Do(ctx, dir, shim.Request{Op: "stop"})
			for shim.PID(dir) != 0 && ctx.Err() == nil {
				time.Sleep(100 * time.Millisecond)
			}
			if shim.PID(dir) != 0 {
				mu.Lock()
				defer mu.Unlock()
				failed = errors.Join(failed, fmt.Errorf("the server %s is still running", id), err)
			}
		})
	}
	wg.Wait()
	if failed == nil {
		fmt.Fprintln(os.Stdout, "No game server is running.")
	}
	return failed
}
