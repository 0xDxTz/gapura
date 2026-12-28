package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel"
	"github.com/0xDxTz/game-panel/internal/panel/auth"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

// openExisting opens the database of a panel that may be running. It insists
// on being the same user: files that root leaves behind would lock the panel out.
func openExisting(ctx context.Context, data string) (*store.Store, error) {
	info, err := os.Stat(filepath.Join(panel.Dir(data), "gapura.db"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("there is no panel in %s; point --data at its data directory", data)
	}
	if err != nil {
		return nil, err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Geteuid() {
		return nil, fmt.Errorf("%s belongs to user id %d; run this command as that user (sudo -u '#%d' gapura …)", data, st.Uid, st.Uid)
	}
	return panel.OpenStore(ctx, data)
}

func admin(args []string) error {
	if len(args) == 0 {
		return usageError("admin needs one of: create, reset-password, disable-2fa")
	}
	ctx := context.Background()
	f := newFlags("admin " + args[0])
	switch cmd, rest := args[0], args[1:]; cmd {
	case "create":
		username := f.String("username", "", "username (required)")
		email := f.String("email", "", "email address (required)")
		role := f.String("role", "admin", "admin or user")
		stdin := f.Bool("password-stdin", false, "read the password from standard input instead of generating one")
		if err := f.parse(rest, 0); err != nil {
			return err
		}
		password, generated, err := choosePassword(*stdin)
		if err != nil {
			return err
		}
		st, err := panelOrNew(ctx, f.data)
		if err != nil {
			return err
		}
		defer st.Close() //nolint:errcheck // every write is committed already
		u, err := auth.CreateUser(ctx, st, api.CreateUserRequest{Username: *username, Email: *email, Password: password, Role: *role})
		if err != nil {
			return plain(err)
		}
		fmt.Printf("Created %s %q.\n", u.Role, u.Username)
		showPassword(password, generated)
		return nil

	case "reset-password":
		stdin := f.Bool("password-stdin", false, "read the password from standard input instead of generating one")
		if err := f.parse(rest, 1); err != nil {
			return err
		}
		password, generated, err := choosePassword(*stdin)
		if err != nil {
			return err
		}
		return withUser(ctx, f, func(st *store.Store, u store.User) error {
			if err := auth.ResetPassword(ctx, st, u.ID, password); err != nil {
				return plain(err)
			}
			fmt.Printf("%s has a new password and is signed out everywhere.\n", u.Username)
			showPassword(password, generated)
			return nil
		})

	case "disable-2fa":
		if err := f.parse(rest, 1); err != nil {
			return err
		}
		return withUser(ctx, f, func(st *store.Store, u store.User) error {
			if err := auth.DisableTOTP(ctx, st, u.ID); err != nil {
				return err
			}
			fmt.Printf("%s can sign in with only the password now.\n", u.Username)
			return nil
		})
	}
	return usageError(fmt.Sprintf("unknown command admin %q; use create, reset-password or disable-2fa", args[0]))
}

// panelOrNew lets an installer create the admin before the first start.
func panelOrNew(ctx context.Context, data string) (*store.Store, error) {
	if _, err := os.Stat(filepath.Join(panel.Dir(data), "gapura.db")); errors.Is(err, fs.ErrNotExist) {
		return panel.OpenStore(ctx, data)
	}
	return openExisting(ctx, data)
}

func withUser(ctx context.Context, f *flags, fn func(*store.Store, store.User) error) error {
	st, err := openExisting(ctx, f.data)
	if err != nil {
		return err
	}
	defer st.Close() //nolint:errcheck // every write is committed already
	u, err := st.FindUser(ctx, f.Arg(0))
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("there is no account %q", f.Arg(0))
	}
	if err != nil {
		return err
	}
	return fn(st, u)
}

func choosePassword(stdin bool) (password string, generated bool, err error) {
	if !stdin {
		return strings.ToLower(rand.Text()[:20]), true, nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if line == "" && err != nil {
		return "", false, fmt.Errorf("no password on standard input: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), false, nil
}

func showPassword(password string, generated bool) {
	if generated {
		fmt.Printf("Password: %s\n", password)
	}
}

// plain lists the field messages of an API error, for people without a form.
func plain(err error) error {
	var e *httpx.Error
	if !errors.As(err, &e) || len(e.Body.Fields) == 0 {
		return err
	}
	lines := []string{}
	for _, k := range slices.Sorted(maps.Keys(e.Body.Fields)) {
		lines = append(lines, k+": "+e.Body.Fields[k])
	}
	return errors.New(strings.Join(lines, "\n"))
}

func backupDB(args []string) error {
	f := newFlags("backup-db")
	if err := f.parse(args, 1); err != nil {
		return err
	}
	ctx := context.Background()
	st, err := openExisting(ctx, f.data)
	if err != nil {
		return err
	}
	defer st.Close() //nolint:errcheck // nothing was written
	// Created here so that nobody else can read it; SQLite fills an empty file.
	out, err := os.OpenFile(f.Arg(0), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	out.Close()
	if err := st.Backup(ctx, f.Arg(0)); err != nil {
		os.Remove(f.Arg(0))
		return err
	}
	fmt.Printf("Database copied to %s. Keep %s with it: it unlocks two-factor and webhook secrets.\n",
		f.Arg(0), filepath.Join(panel.Dir(f.data), "instance.key"))
	return nil
}
