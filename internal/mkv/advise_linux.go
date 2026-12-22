//go:build linux

package mkv

import "os"

func adviseRandom(f *os.File) {
	// Keep the implementation dependency-free. Seek-based skipping already
	// avoids copying unwanted block payloads into user space.
	_ = f
}
