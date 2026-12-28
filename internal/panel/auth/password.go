package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/0xDxTz/game-panel/internal/panel/httpx"
)

// OWASP's minimum for argon2id, picked because a panel may share a 1 GB
// machine with its games: 19 MiB and about 30 ms per login.
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1

	// maxHashing bounds the memory that logins can use at the same time.
	maxHashing = 2
	maxWait    = 10 * time.Second
)

// hashing is a queue in front of argon2.
type hashing chan struct{}

func (h hashing) run(ctx context.Context, fn func()) error {
	ctx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	select {
	case h <- struct{}{}:
		defer func() { <-h }()
		fn()
		// Otherwise a handful of logins keeps 60 MB of dead blocks around for
		// minutes. Logins are rare and already slow, so nobody notices.
		debug.FreeOSMemory()
		return nil
	case <-ctx.Done():
		return httpx.RateLimited()
	}
}

// HashPassword returns an argon2id PHC string.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt) //nolint:errcheck // never fails since Go 1.24
	return encodeHash(salt, argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32))
}

// impossibleHash costs as much to check as a real one and matches nothing.
func impossibleHash() string {
	random := make([]byte, 48)
	rand.Read(random) //nolint:errcheck // never fails since Go 1.24
	return encodeHash(random[:16], random[16:])
}

func encodeHash(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// checkPassword reads the parameters from the hash, so they can be raised later.
func checkPassword(phc, password string) bool {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil || time == 0 || threads == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
