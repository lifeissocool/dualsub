package online

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenSubtitlesAndShooterHash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "video.bin")
	data := make([]byte, 200*1024)
	for i := range data {
		data[i] = byte(i)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	hash, size, err := OpenSubtitlesHash(path)
	if err != nil {
		t.Fatal(err)
	}
	if size != int64(len(data)) || len(hash) != 16 {
		t.Fatalf("hash=%s size=%d", hash, size)
	}
	again, _, err := OpenSubtitlesHash(path)
	if err != nil || again != hash {
		t.Fatalf("unstable hash %s %s", hash, again)
	}
	sh, err := ShooterHash(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sh) != 32*4+3 {
		t.Fatalf("shooter hash %s", sh)
	}
}
