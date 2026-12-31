package platform

import "golang.org/x/sys/windows"

// What a connection ends with when nobody listens, or when the other side hangs up.
const (
	ErrRefused = windows.WSAECONNREFUSED
	ErrReset   = windows.WSAECONNRESET
)

// ErrInUse is why a port cannot be opened when it is taken.
const ErrInUse = windows.WSAEADDRINUSE
