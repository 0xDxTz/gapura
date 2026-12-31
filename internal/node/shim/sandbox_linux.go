package shim

import (
	"bytes"
	"encoding/binary"
	"os"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// SandboxOptions make bubblewrap read SandboxFiles, which it inherits as the
// first descriptors after stdio.
var SandboxOptions = []string{"--args", "3", "--seccomp", "4"}

// SandboxFiles returns what bubblewrap needs besides its command line. The
// caller closes them.
//
// The game's environment goes this way and not through the environment of
// bubblewrap, which starts outside of the sandbox: there, a variable such as
// LD_PRELOAD would load a file of the game with the rights of the node. On the
// command line it would show secrets to every user of the machine.
func SandboxFiles(env []string) ([]*os.File, error) {
	var args bytes.Buffer
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		for _, s := range []string{"--setenv", k, v} {
			args.WriteString(s)
			args.WriteByte(0)
		}
	}
	var filter bytes.Buffer
	binary.Write(&filter, binary.NativeEndian, callFilter(runtime.GOARCH))

	var files []*os.File
	for _, content := range [][]byte{args.Bytes(), filter.Bytes()} {
		fd, err := unix.MemfdCreate("sandbox", unix.MFD_CLOEXEC)
		if err == nil {
			f := os.NewFile(uintptr(fd), "sandbox")
			files = append(files, f)
			if _, err = f.Write(content); err == nil {
				_, err = f.Seek(0, 0)
			}
		}
		if err != nil {
			for _, f := range files {
				f.Close()
			}
			return nil, err
		}
	}
	return files, nil
}

// abi is one way to call the kernel. 64-bit processors have a second one for
// 32-bit programs such as SteamCMD, with other numbers.
type abi struct {
	arch   uint32
	clone  uint32
	denied []uint32
}

// newerCalls have the same number everywhere: io_uring_setup, _enter, _register.
var newerCalls = []uint32{425, 426, 427}

const clone3 = 435

// Calls a game has no use for and that work without any capability: the kernel
// keyring, which is shared with everything else the node's user runs, and
// interfaces known for bugs that lead into the kernel. Docker denies them as
// well, so game servers are used to it. Mounting, loading modules and the like
// need capabilities, which a game has no way to get.
//
// In order: add_key, request_key, keyctl, bpf, perf_event_open, userfaultfd,
// unshare, setns.
var abis = map[string][]abi{
	"amd64": {
		{unix.AUDIT_ARCH_X86_64, 56, []uint32{248, 249, 250, 321, 298, 323, 272, 308}},
		{unix.AUDIT_ARCH_I386, 120, []uint32{286, 287, 288, 357, 336, 374, 310, 346}},
	},
	"arm64": {
		{unix.AUDIT_ARCH_AARCH64, 220, []uint32{217, 218, 219, 280, 241, 282, 97, 268}},
		{unix.AUDIT_ARCH_ARM, 120, []uint32{309, 310, 311, 386, 364, 388, 337, 375}},
	},
}

// callFilter is the seccomp program for games in bubblewrap. With
// systemd-system the unit has a SystemCallFilter= instead. It is empty of
// rules on processors we make no releases for.
func callFilter(goarch string) []unix.SockFilter {
	const (
		load    = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		equal   = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		atLeast = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
		anyBit  = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
		ret     = unix.BPF_RET | unix.BPF_K

		// Offsets in struct seccomp_data; both processors are little-endian.
		number, arch, firstArg = 0, 4, 16

		allow   = unix.SECCOMP_RET_ALLOW
		denied  = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
		missing = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
		x32     = 0x40000000 // a third ABI of x86-64 that nothing uses
	)
	known := abis[goarch]
	if known == nil {
		return []unix.SockFilter{{Code: ret, K: allow}}
	}
	prog := []unix.SockFilter{{Code: load, K: arch}}
	for _, a := range known {
		block := []unix.SockFilter{{Code: load, K: number}}
		if a.arch == unix.AUDIT_ARCH_X86_64 {
			block = append(block, unix.SockFilter{Code: atLeast, Jf: 1, K: x32}, unix.SockFilter{Code: ret, K: missing})
		}
		for _, nr := range slices.Concat(newerCalls, a.denied) {
			block = append(block, unix.SockFilter{Code: equal, Jf: 1, K: nr}, unix.SockFilter{Code: ret, K: denied})
		}
		block = append(block,
			// The flags of clone3 are out of a filter's reach. Programs use
			// clone when the kernel does not have it.
			unix.SockFilter{Code: equal, Jf: 1, K: clone3}, unix.SockFilter{Code: ret, K: missing},
			unix.SockFilter{Code: equal, Jf: 3, K: a.clone},
			// A user namespace would give the game capabilities in it. New
			// versions of bubblewrap prevent that too, see --disable-userns.
			unix.SockFilter{Code: load, K: firstArg},
			unix.SockFilter{Code: anyBit, Jf: 1, K: unix.CLONE_NEWUSER}, unix.SockFilter{Code: ret, K: denied},
			unix.SockFilter{Code: ret, K: allow},
		)
		prog = append(prog, unix.SockFilter{Code: equal, Jf: uint8(len(block)), K: a.arch})
		prog = append(prog, block...)
	}
	return append(prog, unix.SockFilter{Code: ret, K: denied})
}
