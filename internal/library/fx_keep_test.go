package library

import (
	"os"
	"path/filepath"
	"testing"

	"dualsub/internal/online"
)

func newFxKeepLib(t *testing.T) (*Library, Work, Episode, string) {
	t.Helper()
	dir := t.TempDir()
	mediaDir := filepath.Join(dir, "media", "The Bear", "Season 1")
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(mediaDir, "The.Bear.S01E01.mkv")
	if err := os.WriteFile(video, []byte("fakemkv"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUALSUB_LIBRARY", filepath.Join(dir, "lib"))
	l, err := Open(filepath.Join(dir, "cfg"), []string{filepath.Join(dir, "media")}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	w, err := l.ensureWork("tv:the bear:0", "The Bear", 0, "tv")
	if err != nil {
		t.Fatal(err)
	}
	res, err := l.db.Exec("INSERT INTO episodes(work_id, season, episode, video_path, missing, status, updated_at) VALUES(?,1,1,?,0,'none',?)", w.ID, video, now())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	ep, _ := l.getEpisode(id)
	return l, w, ep, mediaDir
}

const fxKeepASS = "[Script Info]\nScriptType: v4.00+\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:04.00,Default,,0,0,0,,%s\n"

func TestFxConflictKeepsOldEffects(t *testing.T) {
	l, w, ep, mediaDir := newFxKeepLib(t)

	gen := func(text, slug, label string) Sub {
		s, err := l.storeFxSub(w, ep, "text:"+text+"\n"+fxKeepASS, "bi", slug, label, true)
		if err != nil {
			t.Fatalf("storeFxSub: %v", err)
		}
		return s
	}
	first := gen("one", "preset-a", "预设A")
	second := gen("two", "preset-b", "预设B")
	if first.ID == second.ID {
		t.Fatal("keep mode must create a second subtitle record")
	}
	if first.LibPath == second.LibPath || first.BesidePath == second.BesidePath {
		t.Fatalf("paths must differ: lib %s / %s, beside %s / %s", first.LibPath, second.LibPath, first.BesidePath, second.BesidePath)
	}
	for _, p := range []string{first.LibPath, second.LibPath, first.BesidePath, second.BesidePath} {
		if !fileExists(p) {
			t.Fatalf("missing %s", p)
		}
	}
	if want := filepath.Join(mediaDir, "The.Bear.S01E01.chs-eng.fx.preset-a.ass"); first.BesidePath != want {
		t.Fatalf("first beside = %s, want %s", first.BesidePath, want)
	}
	if filepath.Base(second.BesidePath) != "The.Bear.S01E01.chs-eng.fx.preset-b.ass" {
		t.Fatalf("second beside = %s", second.BesidePath)
	}
	same := gen("one-again", "preset-a", "预设A")
	if filepath.Base(same.BesidePath) != "The.Bear.S01E01.chs-eng.fx.preset-a.2.ass" {
		t.Fatalf("same preset beside = %s", same.BesidePath)
	}
	if raw, _ := os.ReadFile(first.BesidePath); string(raw[:8]) != "text:one" {
		t.Fatalf("first beside file was overwritten: %q", raw)
	}

	// Overwrite mode reuses the same files.
	st := l.Settings()
	st.FxConflict = "overwrite"
	if _, err := l.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	third := gen("three", "preset-a", "预设A")
	fourth := gen("four", "preset-a", "预设A")
	if third.ID != fourth.ID {
		t.Fatalf("overwrite mode should reuse the record: %d vs %d", third.ID, fourth.ID)
	}
	if raw, _ := os.ReadFile(fourth.BesidePath); string(raw[:9]) != "text:four" {
		t.Fatalf("overwrite mode should replace content: %q", raw)
	}
}

func TestDeleteSubScopes(t *testing.T) {
	l, w, ep, _ := newFxKeepLib(t)
	mk := func(text, tag string) Sub {
		s, err := l.storeText(w, ep, text, ".srt", "bi", tag, true)
		if err != nil {
			t.Fatal(err)
		}
		if s.BesidePath == "" {
			t.Fatal("expected beside file")
		}
		return s
	}
	count := func(id int64) int {
		rows, _ := l.subsWhere("id=?", id)
		return len(rows)
	}

	// beside only: library copy and record stay
	s := mk("1\n00:00:01,000 --> 00:00:02,000\na\nb\n", "merge")
	if err := l.DeleteSub(s.ID, "beside"); err != nil {
		t.Fatal(err)
	}
	got, _ := l.getSub(s.ID)
	if got.BesidePath != "" || !fileExists(s.LibPath) || fileExists(s.BesidePath) {
		t.Fatalf("beside-only delete wrong: %+v", got)
	}
	if err := l.DeleteSub(s.ID, "beside"); err == nil {
		t.Fatal("deleting a missing beside file should fail")
	}

	// library only: beside file and record stay
	s2 := mk("1\n00:00:01,000 --> 00:00:02,000\nc\nd\n", "ai")
	if err := l.DeleteSub(s2.ID, "lib"); err != nil {
		t.Fatal(err)
	}
	got, _ = l.getSub(s2.ID)
	if got.LibPath != "" || got.BesidePath == "" || fileExists(s2.LibPath) || !fileExists(s2.BesidePath) {
		t.Fatalf("lib-only delete wrong: %+v", got)
	}
	// nothing else left after the library copy: the next lib delete has nothing to do
	if err := l.DeleteSub(s2.ID, "lib"); err == nil {
		t.Fatal("deleting a missing library file should fail")
	}
	// deleting what remains removes the record
	if err := l.DeleteSub(s2.ID, "all"); err != nil {
		t.Fatal(err)
	}
	if count(s2.ID) != 0 || fileExists(s2.BesidePath) {
		t.Fatal("all-delete should remove the record and the beside file")
	}

	// all
	s3 := mk("1\n00:00:01,000 --> 00:00:02,000\ne\nf\n", "local")
	if err := l.DeleteSub(s3.ID, ""); err != nil {
		t.Fatal(err)
	}
	if count(s3.ID) != 0 || fileExists(s3.LibPath) || fileExists(s3.BesidePath) {
		t.Fatal("default delete should remove everything")
	}
	if err := l.DeleteSub(s3.ID, "bogus"); err == nil {
		t.Fatal("unknown scope must be rejected")
	}
}

func TestDeleteEpisodeSubsScopes(t *testing.T) {
	for _, mode := range []string{"lib", "beside", "all"} {
		t.Run(mode, func(t *testing.T) {
			l, w, ep, _ := newFxKeepLib(t)
			both, err := l.storeText(w, ep, "1\n00:00:01,000 --> 00:00:02,000\na\nb\n", ".srt", "bi", "merge", true)
			if err != nil {
				t.Fatal(err)
			}
			libOnly, err := l.storeText(w, ep, "1\n00:00:01,000 --> 00:00:02,000\nc\nd\n", ".srt", "en", "ai", false)
			if err != nil {
				t.Fatal(err)
			}
			n, err := l.DeleteWorkSubsScoped(w.ID, mode)
			if err != nil {
				t.Fatal(err)
			}
			rows, _ := l.subsWhere("episode_id=? AND kind='file'", ep.ID)
			switch mode {
			case "lib":
				if n != 2 || len(rows) != 1 || rows[0].ID != both.ID || rows[0].LibPath != "" || !fileExists(both.BesidePath) || fileExists(libOnly.LibPath) {
					t.Fatalf("lib scope: n=%d rows=%+v", n, rows)
				}
			case "beside":
				if n != 1 || len(rows) != 2 || fileExists(both.BesidePath) || !fileExists(both.LibPath) || !fileExists(libOnly.LibPath) {
					t.Fatalf("beside scope: n=%d rows=%+v", n, rows)
				}
			default:
				if n != 2 || len(rows) != 0 || fileExists(both.LibPath) || fileExists(both.BesidePath) {
					t.Fatalf("all scope: n=%d rows=%+v", n, rows)
				}
			}
		})
	}
}

// A subtitle that only lives beside the video (library copy deleted) must not be left as an empty record when
// another subtitle wants the same beside name.
func TestBesideOnlyCopyFollowsConflictSetting(t *testing.T) {
	for _, mode := range []string{"skip", "rename", "overwrite"} {
		t.Run(mode, func(t *testing.T) {
			l, w, ep, _ := newFxKeepLib(t)
			st := l.Settings()
			st.Conflict = mode
			if _, err := l.SaveSettings(st); err != nil {
				t.Fatal(err)
			}
			old, err := l.storeText(w, ep, "1\n00:00:01,000 --> 00:00:02,000\nold\nold\n", ".srt", "bi", "merge", true)
			if err != nil {
				t.Fatal(err)
			}
			if err := l.DeleteSub(old.ID, "lib"); err != nil {
				t.Fatal(err)
			}
			nu, err := l.storeText(w, ep, "1\n00:00:01,000 --> 00:00:02,000\nnew\nnew\n", ".srt", "bi", "ai", true)
			if nu.ID == 0 {
				t.Fatalf("new subtitle not stored: %v", err)
			}
			rows, _ := l.subsWhere("id=?", old.ID)
			switch mode {
			case "skip":
				if err == nil || len(rows) != 1 || rows[0].BesidePath != old.BesidePath {
					t.Fatalf("skip must keep the old beside-only record: err=%v rows=%+v", err, rows)
				}
			case "rename":
				got, _ := l.getSub(nu.ID)
				if err != nil || len(rows) != 1 || rows[0].BesidePath != old.BesidePath || got.BesidePath == old.BesidePath {
					t.Fatalf("rename must keep both: err=%v old=%+v new=%+v", err, rows, got)
				}
			case "overwrite":
				got, _ := l.getSub(nu.ID)
				if err != nil || len(rows) != 0 || got.BesidePath != old.BesidePath {
					t.Fatalf("overwrite must replace the file and drop the old record: err=%v old=%+v new=%+v", err, rows, got)
				}
			}
			for _, r := range rows {
				if r.LibPath == "" && r.BesidePath == "" {
					t.Fatal("left an empty record")
				}
			}
		})
	}
}
