//go:build unix

package platform

import "syscall"

// What a connection ends with when nobody listens, or when the other side hangs up.
const (
	ErrRefused = syscall.ECONNREFUSED
	ErrReset   = syscall.ECONNRESET
)
