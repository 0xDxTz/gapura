package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // what authenticator apps speak (RFC 6238)
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/0xDxTz/game-panel/internal/brand"
)

const totpPeriod = 30

func totpCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	binary.Write(mac, binary.BigEndian, step) //nolint:errcheck // hashes do not fail
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:])&0x7fffffff)%1_000_000)
}

// matchTOTP returns the time step a code belongs to, allowing for a clock that
// is one step off.
func matchTOTP(secret, code string, now time.Time) (step int64, ok bool) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		return 0, false
	}
	for s := now.Unix()/totpPeriod - 1; s <= now.Unix()/totpPeriod+1; s++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

func newTOTPSecret() string { return rand.Text() } // 26 base32 characters, 130 bits

func totpURL(secret, username string) string {
	label := url.PathEscape(brand.Name + ":" + username)
	return "otpauth://totp/" + label + "?" + url.Values{"secret": {secret}, "issuer": {brand.Name}}.Encode()
}

// newRecoveryCodes returns codes like "k7mw-2r9d-xh4c-p3ta" and their hashes.
// They are random enough (80 bits) for a plain hash.
func newRecoveryCodes() (codes, hashes []string) {
	for range 10 {
		raw := strings.ToLower(rand.Text()[:16])
		codes = append(codes, raw[:4]+"-"+raw[4:8]+"-"+raw[8:12]+"-"+raw[12:])
		hashes = append(hashes, hashToken(raw))
	}
	return codes, hashes
}

func normalCode(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(code))
}

// newToken returns 256 random bits; hashToken is how they are stored.
func newToken() string {
	b := make([]byte, 32)
	rand.Read(b) //nolint:errcheck // never fails since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
