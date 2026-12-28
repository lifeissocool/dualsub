package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFxStem(t *testing.T) {
	cases := map[string]string{
		"Show.S01E01.chs-eng.fx":                    "",
		"Show.S01E01.chs-eng.fx.2":                  "",
		"Show.S01E01.chs-eng.fx.beside":             "",
		"Show.S01E01.chs-eng.fx.variety-pop":        "variety-pop",
		"Show.S01E01.chs-eng.fx.variety-pop.2":      "variety-pop",
		"Show.S01E01.chs-eng.fx.variety-pop.beside": "variety-pop",
		"Show.S01E01.chs-eng.fx.custom":             "custom",
	}
	for stem, want := range cases {
		got, ok := parseFxStem(stem)
		if !ok || got != want {
			t.Errorf("%s => %q %v, want %q", stem, got, ok, want)
		}
	}
	if _, ok := parseFxStem("Show.S01E01.chs-eng"); ok {
		t.Fatal("plain subtitle must not look like an effect file")
	}
}

func TestViewSubHidesFxFilenameLabel(t *testing.T) {
	v := viewSub(Sub{Origin: "fx", Label: "Show.S01E01.chs-eng.fx.ass", Lang: "bi", Format: "ass"})
	if v.OriginLabel != "特效字幕" {
		t.Fatalf("filename label leaked into origin: %q", v.OriginLabel)
	}
	v = viewSub(Sub{Origin: "fx", Label: "综艺花字", Lang: "bi", Format: "ass"})
	if v.OriginLabel != "特效 · 综艺花字" {
		t.Fatalf("preset label = %q", v.OriginLabel)
	}
}

func TestScanRestoresFxPresetFromFilename(t *testing.T) {
	l, w, ep, mediaDir := newFxKeepLib(t)
	libDir := l.episodeLibDir(w, ep)
	if err := os.MkdirAll(libDir, 0755); err != nil {
		t.Fatal(err)
	}
	name := "The.Bear.S01E01.chs-eng.fx.variety-pop.ass"
	lib := filepath.Join(libDir, name)
	beside := filepath.Join(mediaDir, name)
	body := []byte(fxKeepASS)
	if err := os.WriteFile(lib, body, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beside, body, 0644); err != nil {
		t.Fatal(err)
	}
	// Simulate the broken record left by an older scan: origin fx, label is the filename.
	if _, err := l.insertSub(Sub{
		EpisodeID: ep.ID, Kind: "file", TrackNo: -1, Origin: "fx", Lang: "bi", Format: "ass",
		Label: name, LibPath: lib, BesidePath: beside,
	}); err != nil {
		t.Fatal(err)
	}
	l.scanLibRoot(context.Background())
	rows, _ := l.subsWhere("lib_path=?", lib)
	if len(rows) != 1 {
		t.Fatalf("expected one library record, got %d", len(rows))
	}
	if rows[0].Origin != "fx" || rows[0].Label != "综艺花字" {
		t.Fatalf("scan should restore preset name, got origin=%s label=%q", rows[0].Origin, rows[0].Label)
	}
	if viewSub(rows[0]).OriginLabel != "特效 · 综艺花字" {
		t.Fatalf("origin label = %q", viewSub(rows[0]).OriginLabel)
	}
}

func TestImportBesideFxKeepsLibraryFile(t *testing.T) {
	l, w, ep, mediaDir := newFxKeepLib(t)
	libDir := l.episodeLibDir(w, ep)
	if err := os.MkdirAll(libDir, 0755); err != nil {
		t.Fatal(err)
	}
	name := "The.Bear.S01E01.chs-eng.fx.cinema.ass"
	lib := filepath.Join(libDir, name)
	beside := filepath.Join(mediaDir, name)
	if err := os.WriteFile(lib, []byte(fxKeepASS), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beside, []byte(fxKeepASS), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.insertSub(Sub{
		EpisodeID: ep.ID, Kind: "file", TrackNo: -1, Origin: "fx", Lang: "bi", Format: "ass",
		Label: "电影感", LibPath: lib,
	}); err != nil {
		t.Fatal(err)
	}
	l.importBeside(ep, []string{beside})
	rows, _ := l.subsWhere("episode_id=? AND origin='fx'", ep.ID)
	if len(rows) != 1 {
		t.Fatalf("beside import duplicated the effect subtitle: %d", len(rows))
	}
	if rows[0].BesidePath != beside || rows[0].LibPath != lib || rows[0].Label != "电影感" {
		t.Fatalf("linked record = %+v", rows[0])
	}
	if fileExists(filepath.Join(libDir, "The.Bear.S01E01.chs-eng.fx.cinema.beside.ass")) {
		t.Fatal("effect subtitle should not be copied again as .beside.ass")
	}
}
