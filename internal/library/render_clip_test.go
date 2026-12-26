package library

import (
	"os"
	"testing"
)

func TestEscapeFilterPath(t *testing.T) {
	got := escapeFilterPath(`/videos/The Bear/S01:E01,fx[1].ass`)
	want := `/videos/The Bear/S01\:E01\,fx\[1\].ass`
	if got != want {
		t.Fatalf("escape = %q, want %q", got, want)
	}
}

func TestSubtitleFilter(t *testing.T) {
	if got := subtitleFilter("/lib/a.ass"); got != "ass=/lib/a.ass" {
		t.Fatalf("ass filter %q", got)
	}
	if got := subtitleFilter("/lib/a.srt"); got != "subtitles=/lib/a.srt" {
		t.Fatalf("srt filter %q", got)
	}
}

func TestClampAnimRange(t *testing.T) {
	from, to, fps := clampAnimRange(-20, 40, 30)
	if from != 0 || to != 80 || fps != 12 {
		t.Fatalf("short range = %d-%d @%d", from, to, fps)
	}
	from, to, fps = clampAnimRange(100, 9100, 12)
	if from != 100 || to != 8100 || fps != 4 {
		t.Fatalf("long range = %d-%d @%d", from, to, fps)
	}
	_, _, fps = clampAnimRange(0, 2000, 1)
	if fps != 4 {
		t.Fatalf("low fps = %d", fps)
	}
}

func TestPreviewCanvas(t *testing.T) {
	dir := t.TempDir()
	ass := dir + "/fx.ass"
	if err := os.WriteFile(ass, []byte("[Script Info]\nPlayResX: 1920\nPlayResY: 1080\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if w, h := previewCanvas(ass); w != 1920 || h != 1080 {
		t.Fatalf("1080p canvas %dx%d", w, h)
	}
	small := dir + "/small.ass"
	if err := os.WriteFile(small, []byte("[Script Info]\nPlayResX: 384\nPlayResY: 288\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if w, h := previewCanvas(small); w != 960 || h != 720 {
		t.Fatalf("upscaled canvas %dx%d", w, h)
	}
	if w, h := previewCanvas(dir + "/a.srt"); w != 1280 || h != 720 {
		t.Fatalf("srt canvas %dx%d", w, h)
	}
}
