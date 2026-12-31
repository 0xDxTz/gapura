package portmap

import (
	"errors"
	"net"
	"net/netip"
)

// Route is how this machine reaches the internet.
type Route struct {
	Gateway netip.Addr // IPv4
	Local   netip.Addr // our address towards it
}

// DefaultRoute reads the routing table. Nothing is sent.
func DefaultRoute() (Route, error) {
	gw, err := defaultGateway()
	if err != nil {
		return Route{}, err
	}
	// Connecting a UDP socket only looks up the route.
	c, err := net.Dial("udp4", netip.AddrPortFrom(gw, 9).String())
	if err != nil {
		return Route{}, err
	}
	defer c.Close()
	return Route{Gateway: gw, Local: c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()}, nil
}

var errNoRoute = errors.New("there is no default route over IPv4")
