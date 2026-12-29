package node

import "testing"

func TestCPUModel(t *testing.T) {
	for _, c := range []struct{ name, cpuinfo, want string }{
		{"x86-64", "processor\t: 0\nvendor_id\t: GenuineIntel\nmodel\t\t: 141\nmodel name\t: 11th Gen Intel(R) Core(TM) i5-11400H @ 2.70GHz\n",
			"11th Gen Intel(R) Core(TM) i5-11400H @ 2.70GHz"},
		{"ARM server", "processor\t: 0\nBogoMIPS\t: 50.00\nCPU implementer\t: 0x41\nCPU architecture: 8\nCPU variant\t: 0x3\nCPU part\t: 0xd0c\nCPU revision\t: 1\n",
			"ARM Neoverse-N1"},
		{"a core without a name here", "processor\t: 0\nCPU implementer\t: 0x48\nCPU part\t: 0xd01\n", "ARM 0x48 0xd01"},
		{"a board", "processor\t: 0\nCPU implementer\t: 0x41\nCPU part\t: 0xd08\n\nModel\t\t: Raspberry Pi 4 Model B Rev 1.4\n", "Raspberry Pi 4 Model B Rev 1.4"},
		{"nothing", "", ""},
	} {
		if got := cpuModel(c.cpuinfo); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
