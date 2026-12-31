package portmap

import (
	"strings"
	"testing"
)

func TestParseRoutes(t *testing.T) {
	const table = `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
wg0	00000000	00000000	0001	0	0	50	00000000	0	0	0
wlan0	00000000	0101A8C0	0003	0	0	600	00000000	0	0	0
eth0	00000000	FE01A8C0	0003	0	0	100	00000000	0	0	0
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
`
	gw, err := parseRoutes(table)
	if err != nil || (gw.String() != "192.168.1.254" && gw.String() != "254.1.168.192") {
		t.Errorf("%v %v", gw, err)
	}
	for _, bad := range []string{"", "x", strings.Repeat("a ", 11), "eth0 00000000 zz 0003 0 0 100 00000000 0 0 0"} {
		if gw, err := parseRoutes(bad); err == nil {
			t.Errorf("%q gave %v", bad, gw)
		}
	}
}
