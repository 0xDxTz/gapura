package node

import "syscall"

// withoutReuse has nothing to do: Go sets no SO_REUSEADDR on Windows, where it
// would mean something else.
func withoutReuse(_, _ string, _ syscall.RawConn) error { return nil }
