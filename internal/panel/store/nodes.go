package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/platform"
)

var ErrNodeInUse = errors.New("the node still has servers")

// Node is an api.Node without its live fields (Online, Stats).
type Node struct {
	api.Node
	TokenHash string
	RelayCode string // sealed
}

// SystemOf is what a node runs on. Those that do not say are older than nodes
// on anything but Linux.
func SystemOf(info *api.NodeInfo) string {
	if info == nil || info.System == "" {
		return platform.Linux
	}
	return info.System
}

const selectNode = `SELECT n.id, n.name, n.local, n.token_hash, n.public_host, n.port_start, n.port_end, n.memory_mb, n.disk_mb, n.open_ports, n.relay_code, n.relay_address,
	n.info, n.last_seen_at, n.created_at,
	count(s.id), coalesce(sum(s.memory_mb),0), coalesce(sum(s.cpu_percent),0), coalesce(sum(s.disk_mb),0)
	FROM nodes n LEFT JOIN servers s ON s.node_id = n.id `

func scanNode(sc scanner) (Node, error) {
	var n Node
	var info sql.NullString
	var seen sql.NullInt64
	var created int64
	err := sc.Scan(&n.ID, &n.Name, &n.Local, &n.TokenHash, &n.PublicHost, &n.PortStart, &n.PortEnd, &n.MemoryMB, &n.DiskMB, &n.OpenPorts, &n.RelayCode, &n.RelayAddress,
		&info, &seen, &created, &n.ServerCount, &n.Reserved.MemoryMB, &n.Reserved.CPUPercent, &n.Reserved.DiskMB)
	if err != nil {
		return n, err
	}
	n.Reserved.Servers = n.ServerCount
	n.LastSeenAt, n.CreatedAt = FromNullMillis(seen), FromMillis(created)
	if info.Valid {
		err = json.Unmarshal([]byte(info.String), &n.Info)
	}
	n.System = SystemOf(n.Info)
	return n, err
}

func (s *Store) ListNodes(ctx context.Context) ([]Node, error) {
	return all(ctx, s.R, scanNode, selectNode+"GROUP BY n.id ORDER BY n.local DESC, n.name")
}

func getNode(ctx context.Context, q querier, id string) (Node, error) {
	return one(ctx, q, scanNode, selectNode+"WHERE n.id = ? GROUP BY n.id", id)
}

func (s *Store) GetNode(ctx context.Context, id string) (Node, error) { return getNode(ctx, s.R, id) }

func (s *Store) NodeByToken(ctx context.Context, hash string) (Node, error) {
	return one(ctx, s.R, scanNode, selectNode+"WHERE n.token_hash = ? AND NOT n.local GROUP BY n.id", hash)
}

// LocalNode returns ErrNotFound before the first run with a local node.
func (s *Store) LocalNode(ctx context.Context) (Node, error) {
	return one(ctx, s.R, scanNode, selectNode+"WHERE n.local GROUP BY n.id")
}

func (s *Store) CreateNode(ctx context.Context, n Node) error {
	_, err := s.W.ExecContext(ctx, `INSERT INTO nodes (id, name, local, token_hash, public_host, port_start, port_end, memory_mb, disk_mb, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, n.ID, n.Name, n.Local, n.TokenHash, n.PublicHost, n.PortStart, n.PortEnd, n.MemoryMB, n.DiskMB, Millis(n.CreatedAt))
	return taken(err)
}

func (s *Store) UpdateNode(ctx context.Context, id string, change func(*Node) error) (Node, error) {
	var n Node
	err := s.Tx(ctx, func(tx *sql.Tx) (err error) {
		if n, err = getNode(ctx, tx, id); err != nil {
			return err
		}
		if err := change(&n); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE nodes SET name=?, token_hash=?, public_host=?, port_start=?, port_end=?, memory_mb=?, disk_mb=?, open_ports=?, relay_code=?, relay_address=? WHERE id=?",
			n.Name, n.TokenHash, n.PublicHost, n.PortStart, n.PortEnd, n.MemoryMB, n.DiskMB, n.OpenPorts, n.RelayCode, n.RelayAddress, id)
		return taken(err)
	})
	return n, err
}

func (s *Store) DeleteNode(ctx context.Context, id string) error {
	return s.Tx(ctx, func(tx *sql.Tx) error {
		n, err := getNode(ctx, tx, id)
		if err != nil {
			return err
		}
		if n.ServerCount > 0 {
			return ErrNodeInUse
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM nodes WHERE id = ?", id)
		return err
	})
}

// SeenNode records the last contact; a nil info leaves the stored one alone.
func (s *Store) SeenNode(ctx context.Context, id string, at time.Time, info *api.NodeInfo) error {
	var body any
	if info != nil {
		b, err := json.Marshal(info)
		if err != nil {
			return err
		}
		body = string(b)
	}
	_, err := s.W.ExecContext(ctx, "UPDATE nodes SET last_seen_at = ?, info = coalesce(?, info) WHERE id = ?", Millis(at), body, id)
	return err
}
