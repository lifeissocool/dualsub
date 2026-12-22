//go:build !linux

package mkv

import "os"

func adviseRandom(f *os.File) {}
