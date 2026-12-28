package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"dualsub/internal/job"
	"dualsub/internal/online"
)

func TestScanIndexesExtraVideoFormatsAndBesideSubs(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "media", "Demo Show")
	if err := os.MkdirAll(media, 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"Demo.Show.S01E01.flv":     "flv",
		"Demo.Show.S01E02.rmvb":    "rmvb",
		"Demo.Show.S01E03.avi":     "avi",
		"Demo.Show.S01E01.chs.srt": "1\n00:00:01,000 --> 00:00:02,000\n你好\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(media, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	// A text file with a video-like name must stay out of the library.
	if err := os.WriteFile(filepath.Join(media, "notes.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DUALSUB_LIBRARY", filepath.Join(dir, "lib"))
	l, err := Open(filepath.Join(dir, "cfg"), []string{filepath.Join(dir, "media")}, job.NewManager(), func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	if _, err := l.scan(context.Background(), func(float64, string) {}); err != nil {
		t.Fatal(err)
	}
	eps, err := l.episodesWhere("missing=0 ORDER BY episode")
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 3 {
		t.Fatalf("expected 3 videos, got %d: %+v", len(eps), eps)
	}
	want := []string{".flv", ".rmvb", ".avi"}
	for i, ep := range eps {
		if filepath.Ext(ep.VideoPath) != want[i] {
			t.Fatalf("episode %d path %s", ep.Episode, ep.VideoPath)
		}
	}
	subs, err := l.subsWhere("episode_id=? AND kind='file'", eps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) == 0 {
		t.Fatal("sidecar subtitle next to the flv was not imported")
	}
}
