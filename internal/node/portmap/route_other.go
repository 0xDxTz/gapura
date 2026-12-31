//go:build !linux && !windows && !darwin

package portmap

import (
	"errors"
	"net/netip"
)

func defaultGateway() (netip.Addr, error) {
	return netip.Addr{}, errors.New("not known on this system")
}
