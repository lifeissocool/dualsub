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

func TestExtractSeasonPackWithFoldersNestedZipAndReadme(t *testing.T) {
	srt := func(text string) []byte {
		return []byte("1\n00:00:01,000 --> 00:00:02,000\n" + text + "\n\n2\n00:00:03,000 --> 00:00:04,000\n" + text + "\n")
	}
	var inner bytes.Buffer
	iz := zip.NewWriter(&inner)
	w, _ := iz.Create("Show.S01E03.srt")
	_, _ = w.Write(srt("第三集 Episode three"))
	_ = iz.Close()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string][]byte{
		"Pack/1.使用说明.txt":      []byte("请先阅读说明"),
		"Pack/Show.S01E01.ass": srt("第一集 Episode one"),
		"Pack/Show.S01E02.srt": srt("第二集 Episode two"),
		"Pack/more.zip":        inner.Bytes(),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	_ = zw.Close()

	files, err := ExtractSubtitles(buf.Bytes(), "pack.rar", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("want 3 subtitle files, got %+v", files)
	}
	video := ParseName("Show.S01E02.1080p.mkv")
	metas := DescribeFiles(files, video)
	if metas[0].Name != "Show.S01E02.srt" || metas[0].Match != MatchEpisode {
		t.Fatalf("episode match should come first: %+v", metas)
	}
	if metas[0].Lang != "bilingual" || len(metas[0].Sample) == 0 {
		t.Fatalf("bilingual detection: %+v", metas[0])
	}
	choice, err := ChooseFile(files, "", video)
	if err != nil || choice.Name != "Show.S01E02.srt" {
		t.Fatalf("choose=%+v err=%v", choice, err)
	}
	if _, err := ChooseFile(files, "", ParseName("Show.S01E09.mkv")); err == nil {
		t.Fatal("missing episode should not silently pick another episode")
	}
}

func TestSavePath(t *testing.T) {
	got := SavePath("/v/Show.S01E02.mkv", "chs-eng", "pack/Show.S01E02.ass")
	if got != "/v/Show.S01E02.chs-eng.ass" {
		t.Fatal(got)
	}
	if got := SavePath("/v/Movie.mkv", " zh/../x ", "a.txt"); got != "/v/Movie.zh-x.srt" {
		t.Fatal(got)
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
