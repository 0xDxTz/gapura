package store

import (
	"database/sql"
	"fmt"
)

var ErrNoSchedulableNode = fmt.Errorf("no healthy node with available capacity")

// PickSchedulableNode picks the node with the most free capacity among
// nodes that have heartbeated recently. capacity_mb=0 means "unlimited" and
// always outranks any capacity-bounded node. Ties break by lowest node id
// for determinism.
//
// "Free capacity" is capacity minus the sum of memory_mb reserved by every
// server provisioned on that node (whether currently running or not) — a
// reservation-based heuristic, not live usage, since the panel doesn't poll
// per-process memory.
func (s *Store) PickSchedulableNode(heartbeatWithinSeconds int) (nodeID int64, address, token string, err error) {
	row := s.DB.QueryRow(fmt.Sprintf(`
		SELECT nodes.id, nodes.address, nodes.token
		FROM nodes
		LEFT JOIN (
			SELECT node_id, COALESCE(SUM(memory_mb), 0) AS used_mb
			FROM servers
			GROUP BY node_id
		) usage ON usage.node_id = nodes.id
		WHERE nodes.last_heartbeat_at IS NOT NULL
		  AND nodes.last_heartbeat_at > datetime('now', '-%d seconds')
		  AND (nodes.capacity_mb = 0 OR nodes.capacity_mb - COALESCE(usage.used_mb, 0) > 0)
		ORDER BY
			CASE WHEN nodes.capacity_mb = 0 THEN 1 ELSE 0 END DESC,
			(nodes.capacity_mb - COALESCE(usage.used_mb, 0)) DESC,
			nodes.id ASC
		LIMIT 1
	`, heartbeatWithinSeconds))

	if err := row.Scan(&nodeID, &address, &token); err != nil {
		if err == sql.ErrNoRows {
			return 0, "", "", ErrNoSchedulableNode
		}
		return 0, "", "", err
	}
	return nodeID, address, token, nil
}
