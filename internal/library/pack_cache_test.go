package library

import (
	"os"
	"path/filepath"
	"testing"

	"dualsub/internal/online"
)

func TestPackCacheIndex(t *testing.T) {
	dir := t.TempDir()
	libRoot := filepath.Join(dir, "lib")
	t.Setenv("DUALSUB_LIBRARY", libRoot)
	l, err := Open(filepath.Join(dir, "cfg"), nil, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	src := filepath.Join(dir, "src.srt")
	if err := os.WriteFile(src, []byte("1\n00:00:01,000 --> 00:00:02,000\nhi\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cand := online.Candidate{Provider: "assrt", ID: "123"}
	key := packCacheKey(cand.Provider, cand.ID)
	if _, ok := l.loadCachedPack(key); ok {
		t.Fatal("empty index should miss")
	}
	if _, err := l.saveCachedPack(key, cand, []online.FileChoice{{Name: "ep01.srt", Path: src}}); err != nil {
		t.Fatal(err)
	}
	p, ok := l.loadCachedPack(key)
	if !ok || len(p.Files) != 1 || !p.Cached {
		t.Fatalf("expected cache hit, got ok=%v pack=%+v", ok, p)
	}
	list, total := l.listCachedPacks()
	if len(list) != 1 || list[0].Key != key || list[0].Files != 1 || total <= 0 {
		t.Fatalf("unexpected list: %+v total=%d", list, total)
	}
	// index-only check: removing files makes the row stale, load must miss and clean the row
	_ = os.RemoveAll(filepath.Join(l.packCacheRoot(), key))
	if _, ok := l.loadCachedPack(key); ok {
		t.Fatal("stale index should miss")
	}
	if list, _ := l.listCachedPacks(); len(list) != 0 {
		t.Fatalf("stale row should be removed, got %+v", list)
	}
	// save again then delete through the API
	if _, err := l.saveCachedPack(key, cand, []online.FileChoice{{Name: "ep01.srt", Path: src}}); err != nil {
		t.Fatal(err)
	}
	n, err := l.DeleteCachedPacks(nil, true)
	if err != nil || n != 1 {
		t.Fatalf("delete all: n=%d err=%v", n, err)
	}
	if _, err := os.Stat(filepath.Join(l.packCacheRoot(), key)); !os.IsNotExist(err) {
		t.Fatalf("pack dir should be removed, err=%v", err)
	}
}

func TestPackCacheLegacyImport(t *testing.T) {
	dir := t.TempDir()
	libRoot := filepath.Join(dir, "lib")
	legacy := filepath.Join(libRoot, "_packs", "assrt-42")
	if err := os.MkdirAll(legacy, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "000_a.srt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	meta := `{"key":"assrt-42","provider":"assrt","candId":"42","name":"旧包","createdAt":1700000000000,"files":[{"name":"a.srt","file":"000_a.srt"}]}`
	if err := os.WriteFile(filepath.Join(legacy, "meta.json"), []byte(meta), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUALSUB_LIBRARY", libRoot)
	l, err := Open(filepath.Join(dir, "cfg"), nil, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p, ok := l.loadCachedPack("assrt-42")
	if !ok || len(p.Files) != 1 || p.Name != "旧包" {
		t.Fatalf("legacy pack not imported: ok=%v pack=%+v", ok, p)
	}
}
