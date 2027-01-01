package servers

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"

	"github.com/0xDxTz/gapura/internal/panel/nodes"
)

var (
	errAddress  = errors.New("Enter a host name or IP address, with a port if it needs one: play.example.com:25565. An IPv6 address goes in brackets.") //nolint:staticcheck // shown to people
	errLoopback = errors.New("This address only leads back to the computer it is typed on. Enter the one that friends use.")                            //nolint:staticcheck // the same
	errPort     = errors.New("A port is a number from 1 to 65535.")                                                                                     //nolint:staticcheck // the same
)

// parsePublicAddress reads "host", "host:port" or "[v6]:port"; port is 0 when
// there is none. It is strict, because the result goes into a message that
// people paste into chats: no scheme, no path, nothing that is not an address.
func parsePublicAddress(s string) (host string, port int, err error) {
	if s = strings.TrimSpace(s); len(s) > 300 {
		return "", 0, errAddress
	}
	host, rest, literal := s, "", strings.HasPrefix(s, "[")
	if literal {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", 0, errAddress
		}
		host, rest = s[1:end], s[end+1:]
	} else if i := strings.IndexByte(s, ':'); i >= 0 {
		host, rest = s[:i], s[i:]
	}
	if rest != "" {
		digits, ok := strings.CutPrefix(rest, ":")
		// Also an IPv6 address without brackets: where would its port begin?
		if !ok || strings.Trim(digits, "0123456789") != "" {
			return "", 0, errAddress
		}
		if port, err = strconv.Atoi(digits); err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != digits {
			return "", 0, errPort
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is6() != literal || ip.Zone() != "" || ip.Is4In6() {
			return "", 0, errAddress
		}
		if ip.IsLoopback() || ip.IsUnspecified() {
			return "", 0, errLoopback
		}
		if ip.IsMulticast() {
			return "", 0, errAddress
		}
		return ip.String(), port, nil
	}
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", 0, errLoopback
	}
	if literal || !publicName(host) {
		return "", 0, errAddress
	}
	return host, port, nil
}

// publicName tells whether s is a complete host name as the DNS has it. Names in
// other scripts need their xn-- form, which games want too.
func publicName(s string) bool {
	labels := strings.Split(s, ".")
	if len(s) > 253 || len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' ||
			strings.ContainsFunc(l, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' }) {
			return false
		}
	}
	// A last part of digits is a mistyped IP address: 192.168.1.256.
	return strings.Trim(labels[len(labels)-1], "0123456789") != ""
}

// cleanPublicAddress is what is stored: "" or the same address in one spelling.
func cleanPublicAddress(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	host, port, err := parsePublicAddress(s)
	switch {
	case err != nil:
		return "", err
	case port != 0:
		return nodes.Address(host, strconv.Itoa(port)), nil
	case strings.Contains(host, ":"):
		return "[" + host + "]", nil
	}
	return host, nil
}
