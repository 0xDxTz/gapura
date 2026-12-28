package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
)

// ErrMoving means that the server is on its way to another node.
var ErrMoving = errors.New("the server is moving to another node")

// reservedPorts lists the ports of a node that its servers have, and those
// that wait there for a server on its way.
const reservedPorts = `SELECT port FROM server_ports WHERE node_id = ?1
	UNION SELECT j.value FROM transfers t, json_each(t.ports) j WHERE t.to_node_id = ?1 AND t.state <> 'failed'`

// StartTransfer reserves ports on another node and marks the server as moving.
// Ports without a wish keep their number when it is free there. A failed
// transfer is replaced. ErrLimit means that a backup is running.
func (s *Store) StartTransfer(ctx context.Context, serverID, toNodeID string, want map[string]int) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		srv, err := getServer(ctx, tx, serverID, "")
		if err != nil {
			return err
		}
		if srv.Moving() {
			return ErrMoving
		}
		running, err := one(ctx, tx, scanInt, "SELECT count(*) FROM backups WHERE server_id = ? AND state = 'running'", serverID)
		if err != nil {
			return err
		}
		if running > 0 {
			return ErrLimit
		}
		node, err := getNode(ctx, tx, toNodeID)
		if err != nil {
			return err
		}
		t, err := srv.Template()
		if err != nil {
			return err
		}
		wishes := make([]PortWish, len(srv.Ports))
		for i, have := range srv.Ports {
			wishes[i] = PortWish{Name: have.Name, Protocol: have.Protocol, Default: have.Port, Want: want[have.Name]}
			for _, p := range t.Ports {
				if p.Name == have.Name {
					wishes[i].Offset = p.Offset
				}
			}
		}
		list, err := all(ctx, tx, scanInt, reservedPorts, node.ID)
		if err != nil {
			return err
		}
		taken := make(map[int]bool, len(list))
		for _, p := range list {
			taken[p] = true
		}
		ports, err := choosePorts(node, wishes, taken, nil, true)
		if err != nil {
			return err
		}
		named := make(map[string]int, len(ports))
		for i, w := range wishes {
			named[w.Name] = ports[i]
		}
		b, err := json.Marshal(named)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO transfers (server_id, to_node_id, state, ports, started_at) VALUES (?,?,'packing',?,?)",
			serverID, node.ID, string(b), Millis(time.Now()))
		return err
	})
}

// TransferPorts returns the server's ports as they will be on the other node.
func (s *Store) TransferPorts(ctx context.Context, srv Server) ([]api.ServerPort, error) {
	return transferPorts(ctx, s.R, srv)
}

func transferPorts(ctx context.Context, q querier, srv Server) ([]api.ServerPort, error) {
	raw, err := one(ctx, q, scanString, "SELECT ports FROM transfers WHERE server_id = ? AND state <> 'failed'", srv.ID)
	if err != nil {
		return nil, err
	}
	var named map[string]int
	if err := json.Unmarshal([]byte(raw), &named); err != nil {
		return nil, err
	}
	out := make([]api.ServerPort, len(srv.Ports))
	for i, p := range srv.Ports {
		if p.Port = named[p.Name]; p.Port == 0 {
			return nil, errors.New("no port was reserved for " + p.Name)
		}
		out[i] = p
	}
	return out, nil
}

// SetTransfer changes the state of a transfer under way, or returns ErrNotFound.
func (s *Store) SetTransfer(ctx context.Context, serverID, state, failure string) error {
	res, err := s.W.ExecContext(ctx, "UPDATE transfers SET state = ?, error = ? WHERE server_id = ? AND state <> 'failed'", state, failure, serverID)
	return affected(res, err)
}

// EndTransfer forgets a transfer; the server stays where it is.
func (s *Store) EndTransfer(ctx context.Context, serverID string) error {
	res, err := s.W.ExecContext(ctx, "DELETE FROM transfers WHERE server_id = ?", serverID)
	return affected(res, err)
}

// FinishTransfer makes the other node the server's node, in one step with the
// ports, and notes that the files on the old one have to go.
func (s *Store) FinishTransfer(ctx context.Context, serverID string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		srv, err := getServer(ctx, tx, serverID, "")
		if err != nil {
			return err
		}
		ports, err := transferPorts(ctx, tx, srv)
		if err != nil {
			return err
		}
		to, err := one(ctx, tx, scanString, "SELECT to_node_id FROM transfers WHERE server_id = ?", serverID)
		if err != nil {
			return err
		}
		for _, p := range ports {
			if _, err := tx.ExecContext(ctx, "UPDATE server_ports SET node_id = ?, port = ? WHERE server_id = ? AND name = ?", to, p.Port, serverID, p.Name); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE servers SET node_id = ? WHERE id = ?", to, serverID); err != nil {
			return err
		}
		if err := noteDeletion(ctx, tx, serverID, srv.NodeID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM transfers WHERE server_id = ?", serverID)
		return err
	})
}

// StoppedTransfer is one that ended because the panel did.
type StoppedTransfer struct{ ServerID, ToNodeID string }

// StopTransfers marks every transfer under way as failed and has the other
// node delete what arrived there. It is called when the panel starts.
func (s *Store) StopTransfers(ctx context.Context, failure string) (list []StoppedTransfer, err error) {
	err = s.Tx(ctx, func(tx *sql.Tx) (err error) {
		list, err = all(ctx, tx, func(sc scanner) (t StoppedTransfer, err error) { return t, sc.Scan(&t.ServerID, &t.ToNodeID) },
			"UPDATE transfers SET state = 'failed', error = ? WHERE state <> 'failed' RETURNING server_id, to_node_id", failure)
		if err != nil {
			return err
		}
		for _, t := range list {
			if err := noteDeletion(ctx, tx, t.ServerID, t.ToNodeID); err != nil {
				return err
			}
		}
		return nil
	})
	return list, err
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func noteDeletion(ctx context.Context, x execer, serverID, nodeID string) error {
	_, err := x.ExecContext(ctx, "INSERT OR REPLACE INTO deletions (server_id, node_id, created_at) VALUES (?, ?, ?)", serverID, nodeID, Millis(time.Now()))
	return err
}

// NoteDeletion has a node delete a server that does not belong there, now or
// when it connects the next time.
func (s *Store) NoteDeletion(ctx context.Context, serverID, nodeID string) error {
	return noteDeletion(ctx, s.W, serverID, nodeID)
}
