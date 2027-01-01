package servers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/nodeapi"
	"github.com/0xDxTz/gapura/internal/panel/core"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
	"github.com/0xDxTz/gapura/internal/panel/nodes"
	"github.com/0xDxTz/gapura/internal/panel/store"
	"github.com/0xDxTz/gapura/internal/platform"
	"github.com/0xDxTz/gapura/internal/template"
)

// A server moves to another node in steps that each leave it complete and
// usable where it was:
//
//  1. ports are reserved on the new node and the server is marked as moving,
//     which both nodes learn with its settings: it cannot start, and nobody
//     but the transfer can change its files;
//  2. the old node packs it, the panel streams the archive and the backups
//     that are on the node to the new one, which verifies their checksums;
//  3. one transaction makes the new node the server's node;
//  4. the old node deletes its copy.
//
// Whatever goes wrong before step 3, a restart of the panel included, undoes
// steps 1 and 2. After it the server is on the new node, and a deletion that
// could not be done waits for the old node to connect.

const (
	packPoll     = 2 * time.Second
	archiveType  = "application/zstd"
	panelStopped = "The panel was restarted during the transfer. The server stayed where it was."
)

// moves are the transfers this process carries out, by server id.
type moves struct {
	mu   sync.Mutex
	list map[string]*move
}

type move struct {
	srv    store.Server
	to     store.Node
	actor  core.Actor
	cancel context.CancelCauseFunc
	done   chan struct{}
	packed chan nodeapi.BackupResult // what the old node reports about the archive

	mu     sync.Mutex
	view   api.Transfer
	copied int64
	total  int64
	final  bool // too late to cancel
}

var errCancelled = errors.New("the transfer was cancelled")

func (m *moves) get(serverID string) *move {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.list[serverID]
}

// transferOf returns how far a transfer is.
func (s *Service) transferOf(ctx context.Context, serverID string) (*api.Transfer, error) {
	if m := s.moves.get(serverID); m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		v := m.view
		return &v, nil
	}
	t, err := s.Store.GetTransfer(ctx, serverID)
	if errors.Is(err, store.ErrNotFound) { // it just ended
		return nil, nil
	}
	return &t, err
}

// stopTransfers cleans up after a panel that ended during a transfer. The
// nodes learn with the next sync that the server is not moving any more.
func (s *Service) stopTransfers() {
	list, err := s.Store.StopTransfers(s.ctx, panelStopped)
	if err != nil {
		slog.Error("cleaning up interrupted transfers failed", "err", err)
		return
	}
	for _, t := range list {
		if srv, err := s.Store.GetServer(s.ctx, t.ServerID, ""); err == nil {
			s.record(s.ctx, system, "server.transfer_failed", srv, map[string]any{"to_node_id": t.ToNodeID, "error": panelStopped})
		}
	}
}

func (s *Service) startTransfer(w http.ResponseWriter, c call) error {
	if !c.actor.Admin {
		return httpx.Forbidden("Only an admin can move a server to another node.")
	}
	var req api.TransferRequest
	if err := httpx.Decode(c.Request, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	to, err := s.Store.GetNode(c.Context(), req.NodeID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		fields["node_id"] = "This node does not exist."
	case err != nil:
		return err
	case to.ID == c.srv.NodeID:
		fields["node_id"] = "The server is on this node already."
	default:
		var t template.Template
		if err := json.Unmarshal(c.srv.TemplateJSON, &t); err != nil {
			return err
		}
		old, err := s.Store.GetNode(c.Context(), c.srv.NodeID)
		if err != nil {
			return err
		}
		// What is installed is for one system, even when the game has it for others.
		if from, there := s.Nodes.View(old).System, s.Nodes.View(to).System; !t.RunsOn(there) {
			fields["node_id"] = t.WhyNot(there)
		} else if from != there {
			fields["node_id"] = fmt.Sprintf("The server is installed for %s and this node has %s. Create it there and copy the world over.",
				platform.Title(from), platform.Title(there))
		}
	}
	for name, port := range req.Ports {
		if !slices.ContainsFunc(c.srv.Ports, func(p api.ServerPort) bool { return p.Name == name }) {
			fields["ports."+name] = "This server has no such port."
		} else if port < 0 || port > 65535 { // 0 = automatic
			fields["ports."+name] = "A port is a number from 1 to 65535."
		}
	}
	if len(fields) > 0 {
		return httpx.Invalid("Check the highlighted fields.", fields)
	}
	for _, n := range []struct{ id, name string }{{c.srv.NodeID, c.srv.NodeName}, {to.ID, to.Name}} {
		if _, err := s.Nodes.Client(n.id, n.name); err != nil {
			return err
		}
	}
	state, _, node := s.view(c.srv)
	switch {
	case state == "install_failed":
		return httpx.Conflict("The server is not installed, so there is nothing to move. Delete it and create it on the other node.")
	case state != "offline" && state != "crashed":
		return httpx.Conflict("Stop the server before moving it.")
	case node.Busy == "restore":
		return httpx.Conflict("A backup is being restored. Wait until that is done.")
	}

	// Taken before the database, so that there is never a transfer under way
	// that nobody carries out.
	ctx, cancel := context.WithCancelCause(s.ctx)
	m := &move{srv: c.srv, to: to, actor: c.actor, cancel: cancel, done: make(chan struct{}), packed: make(chan nodeapi.BackupResult, 1),
		view: api.Transfer{ToNodeID: to.ID, ToNodeName: to.Name, State: "packing", Percent: -1, StartedAt: time.Now().UTC().Truncate(time.Millisecond)}}
	s.moves.mu.Lock()
	busy := s.moves.list[c.srv.ID] != nil
	if !busy {
		s.moves.list[c.srv.ID] = m
	}
	s.moves.mu.Unlock()
	if !busy {
		err = s.Store.StartTransfer(c.Context(), c.srv.ID, to.ID, req.Ports)
	}
	if busy || err != nil {
		if !busy {
			s.endMove(m)
		}
		cancel(nil)
		switch {
		case busy || errors.Is(err, store.ErrMoving):
			return httpx.Conflict("The server is already on its way to another node.")
		case errors.Is(err, store.ErrLimit):
			return httpx.Conflict("A backup of this server is running. Wait until it is done.")
		case errors.Is(err, store.ErrNotFound):
			return httpx.NotFound("Server")
		}
		return explain(err, c.srv.Limits)
	}
	s.record1(c, "server.transfer", map[string]any{"from_node_id": c.srv.NodeID, "from": c.srv.NodeName, "to_node_id": to.ID, "to": to.Name})
	s.refreshState(c.srv.ID)
	s.publishMove(m)
	go func() {
		defer cancel(nil)
		s.carryOut(ctx, m)
	}()
	return accepted(w)
}

func (s *Service) endMove(m *move) {
	s.moves.mu.Lock()
	delete(s.moves.list, m.srv.ID)
	s.moves.mu.Unlock()
	close(m.done)
}

// stopTransfer cancels a transfer, or dismisses one that failed.
func (s *Service) stopTransfer(w http.ResponseWriter, c call) error {
	if !c.actor.Admin {
		return httpx.Forbidden("Only an admin can do this.")
	}
	if m := s.moves.get(c.srv.ID); m != nil {
		m.mu.Lock()
		final := m.final
		if !final {
			m.cancel(errCancelled)
		}
		m.mu.Unlock()
		if final {
			return httpx.Conflict("The server has arrived on the other node, so it is too late to cancel.")
		}
		select {
		case <-m.done:
		case <-time.After(10 * time.Second): // cleaning up a node that hangs goes on without us
		case <-c.Context().Done():
			return c.Context().Err()
		}
		return httpx.NoContent(w)
	}
	switch err := s.Store.EndTransfer(c.Context(), c.srv.ID); {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("Transfer")
	case err != nil:
		return err
	}
	return httpx.NoContent(w)
}

func (s *Service) publishMove(m *move) {
	m.mu.Lock()
	v := m.view
	m.mu.Unlock()
	s.hub.server(api.Frame{Type: "transfer", ServerID: m.srv.ID, Transfer: &v})
}

// progress sets state and percent and tells open pages when either changed.
func (s *Service) progress(m *move, state string, percent int) error {
	m.mu.Lock()
	old := m.view
	m.view.State, m.view.Percent = state, percent
	changed := old != m.view
	m.mu.Unlock()
	if !changed {
		return nil
	}
	s.publishMove(m)
	if old.State == state {
		return nil
	}
	return s.Store.SetTransfer(s.ctx, m.srv.ID, state, "")
}

func (s *Service) carryOut(ctx context.Context, m *move) {
	kept, err := s.transfer(ctx, m)
	if s.ctx.Err() != nil {
		s.endMove(m)
		return // the panel stops; stopTransfers undoes everything when it is back
	}
	id := m.srv.ID
	if err == nil {
		s.refreshState(id)
		s.hub.server(api.Frame{Type: "transfer", ServerID: id})
		if srv, err := s.Store.GetServer(s.ctx, id, ""); err == nil {
			s.record(s.ctx, m.actor, "server.transfer_done", srv, map[string]any{"from_node_id": m.srv.NodeID, "from": m.srv.NodeName,
				"to_node_id": m.to.ID, "to": m.to.Name, "ports": srv.Ports, "backups": kept.moved, "backups_lost": kept.lost})
		}
		s.cleanNode(s.ctx, id, m.srv.NodeID, m.srv.NodeName)
		s.endMove(m) // only now may it move again, perhaps back to where it was
		return
	}

	cancelled := errors.Is(context.Cause(ctx), errCancelled)
	m.mu.Lock()
	m.view.State, m.view.Percent, m.view.Error = "failed", -1, ""
	if cancelled {
		m.view.State = "cancelled" // only ever in the frame
	} else {
		m.view.Error = reason(err)
	}
	v := m.view
	m.mu.Unlock()
	if cancelled {
		err = s.Store.EndTransfer(s.ctx, id)
	} else {
		slog.Warn("transfer failed", "server", id, "from", m.srv.NodeName, "to", m.to.Name, "err", err)
		err = s.Store.SetTransfer(s.ctx, id, "failed", v.Error)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) { // not found: the server or the node was deleted
		slog.Error("saving the end of a transfer failed", "server", id, "err", err)
	}
	s.undo(m)
	s.endMove(m)
	s.refreshState(id)
	s.publishMove(m)
	event, data := "server.transfer_cancel", map[string]any{"to_node_id": m.to.ID, "to": m.to.Name}
	if !cancelled {
		event = "server.transfer_failed"
		data["error"] = v.Error
	}
	s.record(s.ctx, m.actor, event, m.srv, data)
}

// undo frees the server on its old node and removes it from the new one.
func (s *Service) undo(m *move) {
	id := m.srv.ID
	if srv, err := s.Store.GetServer(s.ctx, id, ""); err == nil {
		if srv.NodeID == m.to.ID {
			return // it did move, and only the answer of the database got lost: never delete it there
		}
		if err := s.apply(s.ctx, srv, false); err != nil {
			slog.Warn("a server may stay locked until its node connects again", "server", id, "node", srv.NodeName, "err", err)
		}
	}
	if err := s.Store.NoteDeletion(s.ctx, id, m.to.ID); err != nil {
		if _, gone := s.Store.GetNode(s.ctx, m.to.ID); !errors.Is(gone, store.ErrNotFound) {
			slog.Error("saving a deletion failed", "server", id, "err", err)
		}
		return
	}
	s.cleanNode(s.ctx, id, m.to.ID, m.to.Name)
}

// cleanNode carries out a noted deletion if the node is there.
func (s *Service) cleanNode(ctx context.Context, id, nodeID, nodeName string) {
	c, err := s.Nodes.Client(nodeID, nodeName)
	if err == nil {
		err = s.remove(ctx, c, id)
	}
	if err == nil {
		err = s.Store.ForgetDeletion(ctx, id, nodeID)
	}
	if err != nil {
		slog.Warn("the files of a moved server are deleted when the node connects the next time", "server", id, "node", nodeName, "err", err)
	}
}

// kept tells what became of the backups that were on the old node.
type kept struct {
	moved, lost int
	damaged     []string // ids
}

func (s *Service) transfer(ctx context.Context, m *move) (kept, error) {
	var out kept
	id := m.srv.ID
	from, err := s.Nodes.Client(m.srv.NodeID, m.srv.NodeName)
	if err != nil {
		return out, err
	}
	to, err := s.Nodes.Client(m.to.ID, m.to.Name)
	if err != nil {
		return out, err
	}
	// What an earlier attempt or an earlier stay left there.
	if err := s.remove(ctx, to, id); err != nil {
		return out, err
	}
	if err := s.Store.ForgetDeletion(ctx, id, m.to.ID); err != nil {
		return out, err
	}
	if err := s.freeze(ctx, m); err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}

	// The new node cannot see what happened to the world of the server here.
	know, err := worldOn(ctx, from, id)
	if err != nil {
		return out, err
	}
	world, err := json.Marshal(know)
	if err != nil {
		return out, err
	}
	archive := nodePath(id) + "/backups/" + nodeapi.MoveID
	size, sum, err := s.pack(ctx, m, from, archive)
	if err != nil {
		return out, err
	}
	list, err := s.Store.ListBackups(ctx, id)
	if err != nil {
		return out, err
	}
	list = slices.DeleteFunc(list, func(b store.Backup) bool { return b.Location != "node" || b.State != "ready" })
	m.total = size
	for _, b := range list {
		m.total += b.SizeBytes
	}
	if err := s.progress(m, "copying", 0); err != nil {
		return out, err
	}
	copied := func(n int) {
		m.copied += int64(n)
		if m.total > 0 {
			s.progress(m, "copying", int(min(m.copied*100/m.total, 100))) //nolint:errcheck // the state stays the same
		}
	}
	for _, b := range list {
		err := from.CopyTo(ctx, backupPath(b), to, "PUT", backupPath(b)+"?sha256="+url.QueryEscape(b.SHA256), archiveType, copied)
		switch {
		case err == nil:
			out.moved++
		case ctx.Err() != nil || nodes.IsOffline(err) || !refusal(err):
			return out, err
		default: // missing or damaged already on the old node, which must not hold the server there
			slog.Warn("a backup cannot move along", "server", id, "backup", b.ID, "err", err)
			out.lost++
			out.damaged = append(out.damaged, b.ID)
		}
	}
	err = from.CopyTo(ctx, archive, to, "POST", nodePath(id)+"/restore?sha256="+url.QueryEscape(sum)+"&world="+url.QueryEscape(string(world)), archiveType, func(n int) {
		if copied(n); n == 0 {
			s.progress(m, "unpacking", -1) //nolint:errcheck // checked again below
		}
	})
	if err != nil {
		return out, err
	}

	// The point of no return: from now on the server is over there.
	m.mu.Lock()
	err = ctx.Err()
	m.final = err == nil
	m.mu.Unlock()
	if err != nil {
		return out, err
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.Store.FinishTransfer(ctx, id); err != nil {
		m.mu.Lock()
		m.final = false
		m.mu.Unlock()
		return out, err
	}
	s.Nodes.RecheckRelay() // the old node has no say in it any more
	for _, b := range out.damaged {
		if err := s.Store.LoseBackup(ctx, b, "The file was missing or damaged when the server moved to another node."); err != nil {
			slog.Error("saving that a backup is lost failed", "backup", b, "err", err)
		}
	}
	s.mu.Lock()
	s.status[id] = &status{nodeID: m.to.ID}
	s.mu.Unlock()
	if srv, err := s.Store.GetServer(ctx, id, ""); err == nil {
		if err := s.apply(ctx, srv, false); err != nil {
			slog.Warn("a moved server stays locked until its node connects again", "server", id, "node", srv.NodeName, "err", err)
		}
	}
	return out, nil
}

// refusal reports a complete "no" from a node, as opposed to a broken connection.
func refusal(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Status < 500
}

// freeze tells both nodes that the server is moving. The old one answers when
// nobody uses the files any more.
func (s *Service) freeze(ctx context.Context, m *move) error {
	id := m.srv.ID
	put := func(nodeID, name string, ports []api.ServerPort) error {
		return s.Nodes.Push(ctx, nodeID, name, callTimeout, func(ctx context.Context, c *nodes.Client) error {
			srv, err := s.Store.GetServer(ctx, id, "")
			if err != nil {
				return err
			}
			sp, err := s.spec(srv)
			if err != nil {
				return err
			}
			if ports != nil {
				sp.Ports = ports
			}
			var res nodeapi.ServerStatus
			if err := c.Do(ctx, "PUT", nodePath(id), sp, &res); err != nil {
				return err
			}
			switch {
			case res.Busy != "transfer":
				return httpx.Conflict("Node %q is too old to move servers. Update it first.", name)
			case ports == nil && res.State != "offline" && res.State != "crashed":
				return httpx.Conflict("The server was started meanwhile.")
			}
			return nil
		})
	}
	if err := put(m.srv.NodeID, m.srv.NodeName, nil); err != nil {
		return err
	}
	ports, err := s.Store.TransferPorts(ctx, m.srv)
	if err != nil {
		return err
	}
	return put(m.to.ID, m.to.Name, ports)
}

// pack has the old node write the archive and waits for it.
func (s *Service) pack(ctx context.Context, m *move, from *nodes.Client, archive string) (size int64, sum string, err error) {
	start := func(method, path string, body any) error {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		return from.Do(ctx, method, path, body, nil)
	}
	if err := start("DELETE", archive, nil); err != nil && !isNotFound(err) {
		return 0, "", err
	}
	if err := start("POST", nodePath(m.srv.ID)+"/backups", nodeapi.BackupRequest{BackupID: nodeapi.MoveID}); err != nil {
		return 0, "", err
	}
	poll := time.NewTicker(packPoll) // in case the event gets lost
	defer poll.Stop()
	lost := false
	for {
		failure := ""
		select {
		case <-ctx.Done():
			return 0, "", ctx.Err()
		case <-from.Done():
			return 0, "", from.Offline()
		case r := <-m.packed:
			failure = r.Error
		case <-poll.C:
		}
		// An event only tells when to look: it may be late news of a transfer
		// that was cancelled before this one.
		size, sum, err := from.Stat(ctx, archive)
		switch {
		case err == nil:
			return size, sum, nil
		case isNotFound(err) && failure != "":
			return 0, "", httpx.Conflict("Packing the server failed: %s", failure)
		case isNotFound(err) && lost: // no reason came either
			return 0, "", httpx.Conflict("Packing the server failed. The node's log has details.")
		case isNotFound(err):
			lost = true
		case nodes.IsOffline(err):
			return 0, "", err
		}
	}
}

// movePacked passes on what a node says about the archive of a transfer.
func (s *Service) movePacked(nodeID, serverID string, r nodeapi.BackupResult) {
	if m := s.moves.get(serverID); m != nil && m.srv.NodeID == nodeID {
		select {
		case m.packed <- r:
		default:
		}
	}
}
