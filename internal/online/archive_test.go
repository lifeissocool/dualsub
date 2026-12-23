package online

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractZipAndRejectEmpty(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("movie.srt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\n你好\n")); err != nil {
		t.Fatal(err)
	}
	info, err := zw.Create("readme.nfo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := info.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files, err := ExtractSubtitles(buf.Bytes(), "pack.zip", dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "movie.srt" {
		t.Fatalf("%+v", files)
	}

	empty := t.TempDir()
	var emptyBuf bytes.Buffer
	zw = zip.NewWriter(&emptyBuf)
	nfo, _ := zw.Create("note.nfo")
	_, _ = nfo.Write([]byte("no sub"))
	_ = zw.Close()
	if _, err := ExtractSubtitles(emptyBuf.Bytes(), "empty.zip", empty); err == nil {
		t.Fatal("expected error for zip without subtitles")
	}
}

func TestExtractRawSRT(t *testing.T) {
	dir := t.TempDir()
	files, err := ExtractSubtitles([]byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n"), "a.srt", dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("%+v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.srt")); err != nil {
		t.Fatal(err)
	}
}
