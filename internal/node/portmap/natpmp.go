package portmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"time"
)

// natpmp speaks RFC 6886. PCP, its successor, is not here: home routers that
// know it answer this too, and it adds nothing for them.
type natpmp struct{ to netip.AddrPort }

func (*natpmp) method() string { return "nat-pmp" }

// ask sends one request and waits for its answer. The socket is connected, so
// the kernel drops datagrams from anybody but the gateway.
func (n *natpmp) ask(ctx context.Context, req []byte, size int) ([]byte, error) {
	c, err := net.Dial("udp", n.to.String())
	if err != nil {
		return nil, err
	}
	defer c.Close()
	defer context.AfterFunc(ctx, func() { c.Close() })()
	buf := make([]byte, 64)
	for wait := 250 * time.Millisecond; wait <= time.Second; wait *= 2 {
		if _, err := c.Write(req); err != nil {
			return nil, errNoAnswer
		}
		c.SetReadDeadline(time.Now().Add(wait)) //nolint:errcheck
		for {
			k, err := c.Read(buf)
			if err != nil {
				break // too late, or "connection refused"
			}
			if k < 8 || buf[0] != 0 || buf[1] != req[1]+128 {
				continue // not the answer to this
			}
			if code := binary.BigEndian.Uint16(buf[2:]); code != 0 {
				return nil, pmpError(code)
			}
			if k >= size {
				return buf[:k], nil
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errNoAnswer
}

func pmpError(code uint16) error {
	switch code {
	case 2:
		return fmt.Errorf("it does not allow this (code 2)")
	case 4:
		return fmt.Errorf("its table is full (code 4)")
	}
	return fmt.Errorf("it refused with code %d", code)
}

func (n *natpmp) external(ctx context.Context) (netip.Addr, error) {
	b, err := n.ask(ctx, []byte{0, 0}, 12)
	if err != nil {
		return netip.Addr{}, err
	}
	a := netip.AddrFrom4([4]byte(b[8:12]))
	if a.IsUnspecified() {
		return a, errOffline
	}
	return a, nil
}

func (n *natpmp) mapping(ctx context.Context, p Port, external int, lease time.Duration) (got int, err error) {
	op := byte(2)
	if p.Protocol == "udp" {
		op = 1
	}
	req := []byte{0, op, 0, 0}
	req = binary.BigEndian.AppendUint16(req, uint16(p.Port))
	req = binary.BigEndian.AppendUint16(req, uint16(external))
	req = binary.BigEndian.AppendUint32(req, uint32(lease.Seconds()))
	b, err := n.ask(ctx, req, 16)
	if err != nil {
		return 0, err
	}
	if int(binary.BigEndian.Uint16(b[8:])) != p.Port {
		return 0, errNoAnswer
	}
	return int(binary.BigEndian.Uint16(b[10:])), nil
}

func (n *natpmp) open(ctx context.Context, p Port, lease time.Duration) (bool, error) {
	got, err := n.mapping(ctx, p, p.Port, lease)
	if err != nil {
		return false, err
	}
	if got != p.Port {
		// The router offers another number because this one is taken. Games tell
		// their own port to players, so it has to be the same.
		n.mapping(ctx, p, 0, 0) //nolint:errcheck // it ends by itself
		return false, errConflict
	}
	return true, nil
}

func (n *natpmp) close(ctx context.Context, p Port) error {
	_, err := n.mapping(ctx, p, 0, 0)
	return err
}
