package library

import "testing"

func TestEscapeFilterPath(t *testing.T) {
	got := escapeFilterPath(`/videos/The Bear/S01:E01,fx[1].ass`)
	want := `/videos/The Bear/S01\:E01\,fx\[1\].ass`
	if got != want {
		t.Fatalf("escape = %q, want %q", got, want)
	}
}

func TestClipWindow(t *testing.T) {
	start, end := clipWindow(-20, 100)
	if start != 0 || end != minClipMs {
		t.Fatalf("short window %d-%d", start, end)
	}
	start, end = clipWindow(1000, 20000)
	if start != 1000 || end != 1000+maxClipMs {
		t.Fatalf("capped window %d-%d", start, end)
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
