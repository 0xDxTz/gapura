package store

import "crypto/rand"

// NewID returns a random id of 12 lower-case characters (60 bits). It is safe
// in URLs, file names, systemd unit names and SFTP user names, and leaves out
// characters that are easy to misread.
func NewID() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyz23456789" // 32, so the mask below is unbiased
	b := make([]byte, 12)
	rand.Read(b) //nolint:errcheck // never fails since Go 1.24
	for i := range b {
		b[i] = alphabet[b[i]&31]
	}
	return string(b)
}
