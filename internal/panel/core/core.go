// Package core holds the contracts between the panel's parts, so that feature
// packages (schedules, webhooks, sftp, templates) never import the server that
// wires them together.
package core

import (
	"context"
	"io"
	"net/http"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

// Actor is who performs an action. System actors have an empty UserID and act
// with every permission.
type Actor struct {
	UserID string
	Name   string // username, "schedule: Nightly", "system"
	Admin  bool
	IP     string
	// Credential is set for connections that outlive a request (SFTP): what
	// Accounts.Refresh needs to see whether they may still go on. Opaque.
	Credential string
}

func (a Actor) System() bool { return a.UserID == "" }

type actorKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the authenticated actor. The auth middleware guarantees
// one on every route except those listed as public in docs/architecture.md.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// RequireAdmin returns the actor of an admin-only route, or the error to send.
func RequireAdmin(ctx context.Context) (Actor, error) {
	a, ok := ActorFrom(ctx)
	if !ok {
		return Actor{}, httpx.Unauthorized()
	}
	if !a.Admin && !a.System() {
		return Actor{}, httpx.Forbidden("Only an admin can do this.")
	}
	return a, nil
}

// ServerRef is the little that feature packages need to know about a server.
type ServerRef struct {
	ID, Name, NodeID, OwnerID string
	State                     api.ServerState
}

// Servers is implemented by internal/panel/servers.
type Servers interface {
	// Authorize resolves the server and checks that the actor holds perm on it
	// ("" = any access). A caller with no access at all gets NotFound, so ids
	// cannot be probed.
	Authorize(ctx context.Context, a Actor, serverID, perm string) (ServerRef, error)
	Power(ctx context.Context, a Actor, serverID, action string) error
	Command(ctx context.Context, a Actor, serverID, command string) error
	// CreateBackup starts a backup and returns at once. When keep > 0, older
	// unlocked backups with the same scheduleID beyond keep are deleted after success.
	CreateBackup(ctx context.Context, a Actor, serverID, name, scheduleID string, keep int) (api.Backup, error)
	// OpenSFTP opens a raw SFTP byte stream to the server's directory on its node.
	OpenSFTP(ctx context.Context, serverID string, readOnly bool) (io.ReadWriteCloser, error)
}

// Accounts is implemented by internal/panel/auth.
type Accounts interface {
	// Login checks a password without creating a session (SFTP). It applies the
	// same rate limit as the web login. Accounts with TOTP must append the
	// six digits to the password.
	Login(ctx context.Context, login, password, ip string) (Actor, error)
	// Refresh returns the actor with its present name and role, or an error
	// when the account was suspended or deleted, or the password or key it
	// signed in with is no longer valid. Long connections call it.
	Refresh(ctx context.Context, a Actor) (Actor, error)
}

// Recorder is implemented by internal/panel/activity: it stores the entry and
// fans it out to webhooks. It never blocks and never fails the caller.
type Recorder interface {
	Record(ctx context.Context, a Actor, event string, server *ServerRef, data map[string]any)
}

// Sealer encrypts small secrets at rest with the instance key.
type Sealer interface {
	Seal(plain string) (string, error)
	Open(sealed string) (string, error)
}

// Router registers routes using Go 1.22 patterns ("GET /api/servers/{id}").
type Router interface {
	Handle(pattern string, h http.Handler)
}

// Actions a schedule or webhook may name are listed in docs/events.md.
var PowerActions = []string{"start", "stop", "restart", "kill"}
