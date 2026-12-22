//go:build linux

package mkv

import (
	"os"
	"syscall"
)

func adviseRandom(f *os.File) {
	if f == nil {
		return
	}
	// FADV_RANDOM=1. Disable sequential readahead so skipped video payloads
	// are not pulled from NAS storage.
	_, _, _ = syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, 1, 0, 0)
}
