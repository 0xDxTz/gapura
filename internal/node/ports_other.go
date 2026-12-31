//go:build !linux

package node

import "context"

// listens asks over TCP. For UDP there is no way to know that does not depend
// on the game answering, so nobody claims anything.
func listens(ctx context.Context, protocol string, port int) (open, known bool) {
	if protocol == "udp" {
		return false, false
	}
	return answers(ctx, port)
}
