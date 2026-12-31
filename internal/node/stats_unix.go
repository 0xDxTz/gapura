//go:build unix

package node

// procTable is one reading of all processes, for nodes without cgroups.
type procTable struct {
	children map[int][]int
	byPID    map[int]usage
}

func (t *procTable) usage(pid int) (usage, bool) {
	total, ok := t.byPID[pid]
	total.processes = 0
	for queue := t.children[pid]; len(queue) > 0; queue = queue[1:] {
		u := t.byPID[queue[0]]
		total.cpu += u.cpu
		total.memory += u.memory
		total.processes++
		queue = append(queue, t.children[queue[0]]...)
	}
	return total, ok
}
