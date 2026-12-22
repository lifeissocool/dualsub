package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"dualsub/internal/mkv"
	"dualsub/internal/subtitle"
)

func TestProcessFixtureMKV(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.mkv")
	if err := os.WriteFile(src, mkv.SampleMKV(), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := ProcessFile(context.Background(), src, Options{SkipExisting: false}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cues, err := subtitle.LoadSRT(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 || cues[0].Text != "你好\nHello" {
		t.Fatalf("%+v", cues)
	}
}
