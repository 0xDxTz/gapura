package sleep

import "net"

// release closes a listener. Children get no copy of it on Windows.
func release(ln net.Listener) { ln.Close() }
