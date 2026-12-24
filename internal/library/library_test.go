package library

import (
	"testing"

	"dualsub/internal/online"
)

func TestParseVideo(t *testing.T) {
	cases := []struct {
		path    string
		title   string
		year    int
		tv      bool
		season  int
		episode int
	}{
		{"/v/The Bear/Season 1/The.Bear.S01E03.1080p.WEB-DL.mkv", "The Bear", 0, true, 1, 3},
		{"/v/Stranger.Things.S05E01.Chapter.One.The.Crawl.2160p.NF.WEB-DL.DDP.5.1.Atmos.DV.H.265-BlackTV.mkv", "Stranger Things", 0, true, 5, 1},
		{"/v/Movies/Inception.2010.1080p.BluRay.mkv", "Inception", 2010, false, 0, 0},
		{"/v/怪奇物语.Stranger.Things.S04E09.mkv", "怪奇物语 Stranger Things", 0, true, 4, 9},
		{"/v/Severance (2022)/Season 02/第03集.mkv", "Severance", 2022, true, 2, 3},
	}
	for _, c := range cases {
		title, year, tv, s, e := parseVideo(c.path)
		if title != c.title || year != c.year || tv != c.tv || s != c.season || e != c.episode {
			t.Errorf("%s => %q %d %v S%dE%d", c.path, title, year, tv, s, e)
		}
	}
}

func TestVersionTag(t *testing.T) {
	cases := map[string]string{
		"Show.S01E01.1080p.简体&英文.ass": "简体&英文",
		"Show.S01E02.chs.srt":         "chs",
		"Show.S01E02.1080p-GROUP.srt": "",
	}
	for in, want := range cases {
		if got := versionTag(in); got != want {
			t.Errorf("versionTag(%q)=%q want %q", in, got, want)
		}
	}
}

func TestPickSubAuto(t *testing.T) {
	subs := []Sub{
		{ID: 1, Kind: "file", Origin: "assrt", Lang: "zh"},
		{ID: 2, Kind: "embedded", Origin: "embedded", Lang: "zh-tw"},
		{ID: 3, Kind: "embedded", Origin: "embedded", Lang: "zh"},
		{ID: 4, Kind: "embedded", Origin: "embedded", Lang: "en", Bitmap: true},
		{ID: 5, Kind: "file", Origin: "mkv", Lang: "en"},
	}
	if s := pickSub(subs, Slot{Lang: "zh", Rule: "auto"}); s == nil || s.ID != 3 {
		t.Fatalf("zh auto picked %+v", s)
	}
	if s := pickSub(subs, Slot{Lang: "zh-tw", Rule: "auto"}); s == nil || s.ID != 2 {
		t.Fatalf("zh-tw auto picked %+v", s)
	}
	if s := pickSub(subs, Slot{Lang: "en", Rule: "auto"}); s == nil || s.ID != 5 {
		t.Fatalf("en auto picked %+v", s)
	}
	if s := pickSub(subs, Slot{Lang: "zh", Rule: "file|assrt|zh"}); s == nil || s.ID != 1 {
		t.Fatalf("rule picked %+v", s)
	}
	if st := computeStatus(Episode{}, subs); st != "merge" {
		t.Fatalf("status %s", st)
	}
}

func TestSuffix(t *testing.T) {
	s := defaultSettings().normalize("/lib", nil)
	if s.suffixFor("bi") != "chs-eng" || s.suffixFor("zh-tw") != "cht" {
		t.Fatal("code naming")
	}
	s.Naming = "iso"
	if s.suffixFor("bi-tw") != "zh-TW" || s.suffixFor("en") != "en" {
		t.Fatal("iso naming")
	}
}

func TestCandMatches(t *testing.T) {
	cases := []struct {
		title, release string
		season         int
		want           bool
	}{
		{"The.Good.Lord.Bird.S01.2160p", "不知道", 1, false},
		{"熊家餐馆 第一季", "The.Bear.S01.1080p.HULU.WEB-DL", 1, true},
		{"The Bear S02", "", 1, false},
		{"Black Mirror S01-S03", "", 2, true},
		{"The Bear 第2季", "", 2, true},
		{"The Bearded Man S01", "", 1, false},
	}
	for _, c := range cases {
		got := candMatches(online.Candidate{Title: c.title, Release: c.release}, "The Bear", c.season, true)
		if c.title == "Black Mirror S01-S03" {
			got = candMatches(online.Candidate{Title: c.title}, "Black Mirror", c.season, true)
		}
		if got != c.want {
			t.Errorf("%q season %d = %v, want %v", c.title, c.season, got, c.want)
		}
	}
	if candName(online.Candidate{Title: "x", Release: "不知道"}) != "x" {
		t.Error("placeholder release should fall back to title")
	}
}
