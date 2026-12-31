//go:build !linux

package node

// cgroupUsage is never asked: only Linux has cgroups.
func cgroupUsage(string) (usage, bool) { return usage{}, false }
