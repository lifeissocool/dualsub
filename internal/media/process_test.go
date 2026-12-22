package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"dualsub/internal/mkv"
	"dualsub/internal/subtitle"
)

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
}

func TestProcessFixtureMKV(t *testing.T) {
	requireFFmpeg(t)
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

func TestProcessSkipsExistingBilingualTrack(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "dual.mkv")
	if err := os.WriteFile(src, mkv.SampleBilingualMKV(), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := ProcessFile(context.Background(), src, Options{SkipExisting: false}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped {
		t.Fatalf("expected skip, got %+v", res)
	}
	if _, err := os.Stat(res.Output); err == nil {
		t.Fatal("should not write a new subtitle file")
	}
}

func TestProbeUsesStreamIndex(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.mkv")
	if err := os.WriteFile(src, mkv.SampleMKV(), 0644); err != nil {
		t.Fatal(err)
	}
	probe, err := Probe(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(probe.Tracks) != 3 {
		t.Fatalf("tracks=%d", len(probe.Tracks))
	}
	if probe.Tracks[0].Number != 0 || probe.Tracks[1].Number != 1 || probe.Tracks[2].Number != 2 {
		t.Fatalf("indexes=%v %v %v", probe.Tracks[0].Number, probe.Tracks[1].Number, probe.Tracks[2].Number)
	}
}
