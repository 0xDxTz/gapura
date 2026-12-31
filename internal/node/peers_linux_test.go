package node

import (
	"fmt"
	"strings"
	"testing"
)

func TestParsePeer(t *testing.T) {
	for line, want := range map[string]string{
		"   1: 0100007F:63DD 04040808:C350 01 00000000:00000000 00:00000000 00000000  1000        0 1 1 0 20 4 30 10 -1": "25565 8.8.4.4",
		"   2: 0000000000000000FFFF00000100007F:63DD 0000000000000000FFFF000004040808:C350 01 x":                         "25565 8.8.4.4",
		"   3: 0100007F:63DD 00000000:0000 0A x":                                                                         "", // it listens
		"  sl  local_address rem_address   st":                                                                           "",
		"4: zz:63DD zz:1 01":                                                                                             "",
		"5: 01:63DD 0101:1 01":                                                                                           "",
		"":                                                                                                               "",
	} {
		port, peer, ok := parsePeer(line)
		got := ""
		if ok {
			got = fmt.Sprint(port, " ", peer)
		}
		if got != want {
			t.Errorf("%q gave %q, want %q", strings.TrimSpace(line), got, want)
		}
	}
}
