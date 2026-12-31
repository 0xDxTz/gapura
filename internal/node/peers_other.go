//go:build !linux

package node

import "net/netip"

// connected is not known here; the panel then says that nobody has tried.
func connected[T any](map[int]T) map[int][]netip.Addr { return nil }
