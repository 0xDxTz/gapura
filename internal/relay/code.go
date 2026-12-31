package relay

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Code is all that a home machine needs to use a relay, in one piece to copy:
// "gpr_<token>.<pin>@host:port". The pin is the SHA-256 of the relay's public
// key, so it needs no domain, no certificate and nobody who vouches for it.
type Code struct {
	Host  string
	Port  int
	Token string
	Pin   []byte
}

const (
	tokenPrefix = "gpr_"
	secretChars = 43 // 32 bytes in base64 without padding
)

var (
	errCode     = errors.New("this is not a relay code; it looks like gpr_…@relay.example.com:8421")
	hostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	b64         = base64.RawURLEncoding.Strict()
)

// ValidHost accepts names and addresses, without a port.
func ValidHost(h string) bool {
	a, err := netip.ParseAddr(h)
	return err == nil && a.Zone() == "" || hostPattern.MatchString(h)
}

func (c Code) String() string {
	return c.Token + "." + b64.EncodeToString(c.Pin) + "@" + c.Address()
}

// Address is host:port of the relay itself, without a secret.
func (c Code) Address() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }

func ParseCode(s string) (Code, error) {
	secret, address, ok := strings.Cut(strings.TrimSpace(s), "@")
	token, pin, ok2 := strings.Cut(secret, ".")
	host, port, err := net.SplitHostPort(address)
	if !ok || !ok2 || err != nil || !ValidHost(host) {
		return Code{}, errCode
	}
	n, err := strconv.Atoi(port)
	key, err2 := b64.DecodeString(pin)
	raw, isToken := strings.CutPrefix(token, tokenPrefix)
	if err != nil || n < 1 || n > 65535 || err2 != nil || len(key) != sha256.Size || !isToken || len(raw) != secretChars {
		return Code{}, errCode
	}
	if _, err := b64.DecodeString(raw); err != nil {
		return Code{}, errCode
	}
	return Code{Host: host, Port: n, Token: token, Pin: key}, nil
}

// NewToken returns a secret of 256 bits and what a relay keeps of it.
func NewToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b) //nolint:errcheck // never fails since Go 1.24
	token = tokenPrefix + b64.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
