package library

import (
	"testing"
	"time"

	"dualsub/internal/online"
	"dualsub/internal/subtitle"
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

func TestFolderRulePlacement(t *testing.T) {
	dir := "/v/某剧 (2021)"
	p := &placer{
		rules: map[string]FolderRule{dir: {Dir: dir}},
		dirs: map[string][]string{
			dir:               {dir + "/01.mkv", dir + "/02.mkv"},
			dir + "/Season 2": {dir + "/Season 2/[Grp] Show 2 - 03 [1080p][ABCD1234].mkv", dir + "/Season 2/[Grp] Show 2 - 04 [1080p][EF015678].mkv"},
			dir + "/x":        {dir + "/x/Show 2 07 1080p x265.mkv", dir + "/x/Show 2 08 1080p x265.mkv"},
			dir + "/y":        {dir + "/y/Show.EP12.2160p.mkv", dir + "/y/Show.S03E05.mkv", dir + "/y/bonus.mkv", dir + "/y/zz.mkv"},
		},
		nums: map[string][]int{},
	}
	cases := []struct {
		path       string
		season, ep int
	}{
		{dir + "/02.mkv", 1, 2},
		{dir + "/Season 2/[Grp] Show 2 - 04 [1080p][EF015678].mkv", 2, 4},
		{dir + "/x/Show 2 08 1080p x265.mkv", 1, 8},
		{dir + "/y/Show.EP12.2160p.mkv", 1, 12},
		{dir + "/y/Show.S03E05.mkv", 3, 5},
		{dir + "/y/zz.mkv", 1, 4},
	}
	for _, c := range cases {
		pl := p.place(c.path)
		if !pl.tv || pl.title != "某剧" || pl.year != 2021 || pl.season != c.season || pl.episode != c.ep {
			t.Errorf("%s => %+v", c.path, pl)
		}
	}
	if pl := p.place("/v/other/Inception.2010.mkv"); pl.tv || pl.title != "Inception" {
		t.Errorf("unruled => %+v", pl)
	}
}

func TestBiLangAndNaming(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"zh", "en", "bi"},
		{"en", "zh-tw", "bi-tw"},
		{"zh", "ja", "bi:zh+ja"},
		{"ja", "en", "bi:ja+en"},
		{"zh-tw", "ko", "bi:zh-tw+ko"},
		{"fr", "de", "bi:fr+de"},
	}
	for _, c := range cases {
		got, err := biLang(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("biLang(%s,%s) = %q, %v; want %q", c.a, c.b, got, err, c.want)
		}
	}
	for _, c := range [][2]string{{"zh", "zh-tw"}, {"en", "en"}, {"zh", "other"}, {"zh", "bi"}} {
		if got, err := biLang(c[0], c[1]); err == nil {
			t.Errorf("biLang(%s,%s) should fail, got %q", c[0], c[1], got)
		}
	}

	s := defaultSettings().normalize("/lib", nil)
	for lang, want := range map[string]string{"bi:zh+ja": "chs-jpn", "bi:ja+en": "jpn-eng", "ja": "jpn", "bi:zh-tw+ko": "cht-kor"} {
		if got := s.suffixFor(lang); got != want {
			t.Errorf("suffixFor(%s) = %s, want %s", lang, got, want)
		}
	}
	s.Naming = "iso"
	for lang, want := range map[string]string{"bi:zh+ja": "zh", "bi:ja+en": "ja", "fr": "fr"} {
		if got := s.suffixFor(lang); got != want {
			t.Errorf("iso suffixFor(%s) = %s, want %s", lang, got, want)
		}
	}

	if LangLabel("bi:zh+ja") != "中日双语" || LangLabel("ja") != "日语" || LangLabel("bi") != "中英双语" {
		t.Error("labels")
	}
	if langFamily("bi:zh+ja") != "bi" || langFamily("ja") != "ja" || langFamily("xx") != "other" {
		t.Error("families")
	}
	if codeLang("jpn") != "ja" || codeLang("chs") != "zh" || codeLang("cht") != "zh-tw" {
		t.Error("codeLang")
	}
	if !sameBiPair("bi", "zh", "en") || !sameBiPair("bi-tw", "zh", "en") || sameBiPair("bi:zh+ja", "zh", "en") ||
		!sameBiPair("bi:ja+en", "en", "ja") || !sameBiPair("bi:ja+en", "ja", "en") {
		t.Error("sameBiPair")
	}
	st := Settings{PrimaryLang: "jpn", SecondaryLang: "xyz"}.normalize("/lib", nil)
	if st.PrimaryLang != "jpn" || st.SecondaryLang != "eng" {
		t.Errorf("settings %+v", st)
	}
}

func TestTrackLangCommon(t *testing.T) {
	for _, c := range []struct {
		name, lang, want string
	}{
		{"", "jpn", "ja"}, {"日本語", "und", "ja"}, {"", "kor", "ko"}, {"French", "", "fr"}, {"", "ger", "de"}, {"", "spa", "es"},
		{"", "chi", "zh"}, {"", "eng", "en"}, {"简英双语", "chi", "bi"}, {"", "xxx", "other"},
	} {
		if got := trackLang(subtitle.Track{Name: c.name, Language: c.lang}); got != c.want {
			t.Errorf("trackLang(%q,%q) = %q want %q", c.name, c.lang, got, c.want)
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

func TestPickExtractSubsByID(t *testing.T) {
	subs := []Sub{
		{ID: 2, Kind: "embedded", Lang: "en", Label: "SDH"},
		{ID: 3, Kind: "embedded", Lang: "en", Label: "eng"},
		{ID: 4, Kind: "embedded", Lang: "zh"},
		{ID: 5, Kind: "file", Origin: "mkv", Lang: "en"},
	}
	got := pickExtractSubs(subs, map[string]bool{"en": true}, []int64{3})
	if len(got) != 1 || got[0].ID != 3 {
		t.Fatalf("sub id should extract only that track: %+v", got)
	}
	got = pickExtractSubs(subs, map[string]bool{"en": true}, nil)
	if len(got) != 2 {
		t.Fatalf("language filter should still take every English track: %+v", got)
	}
}

func TestPickSubAuto(t *testing.T) {
	subs := []Sub{
		{ID: 1, Kind: "file", Origin: "assrt", Lang: "zh"},
		{ID: 2, Kind: "embedded", Origin: "embedded", Lang: "zh-tw"},
		{ID: 3, Kind: "embedded", Origin: "embedded", Lang: "zh"},
		{ID: 4, Kind: "embedded", Origin: "embedded", Lang: "en", Bitmap: true},
		{ID: 5, Kind: "file", Origin: "mkv", Lang: "en"},
		{ID: 6, Kind: "embedded", Origin: "embedded", Lang: "en"},
	}
	if s := pickSub(subs, Slot{Lang: "zh", Rule: "auto"}); s == nil || s.ID != 1 {
		t.Fatalf("zh auto should prefer the file subtitle, picked %+v", s)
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
	opts := ruleOptions(map[int64][]Sub{1: subs}, "en")
	if len(opts) < 2 || opts[0].Value != "file|mkv|en" || opts[len(opts)-1].Value != "embedded|embedded|en" {
		t.Fatalf("english options should list the extracted file before the embedded track: %+v", opts)
	}
	if s := pickFxSub(subs, FxRequest{Lang: "en", Rule: "auto"}); s == nil || s.ID != 5 {
		t.Fatalf("fx auto should prefer the extracted English file, picked %+v", s)
	}
	if st := computeStatus(Episode{}, subs); st != "merge" {
		t.Fatalf("status %s", st)
	}
}

func TestDefaultConflictSkipsExistingBesideFile(t *testing.T) {
	s := defaultSettings().normalize("/lib", nil)
	if s.Conflict != "skip" {
		t.Fatalf("default conflict = %s", s.Conflict)
	}
	s.Conflict = ""
	if got := s.normalize("/lib", nil).Conflict; got != "skip" {
		t.Fatalf("empty conflict = %s", got)
	}
}

func TestAdoptSkipConflictDefaultOnce(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir, []string{dir}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	st := l.Settings()
	st.Conflict = "overwrite"
	if _, err := l.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec("DELETE FROM settings WHERE key='conflictDefault'"); err != nil {
		t.Fatal(err)
	}
	l.Close()

	l, err = Open(dir, []string{dir}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Settings().Conflict; got != "skip" {
		t.Fatalf("migrated conflict = %s", got)
	}
	st = l.Settings()
	st.Conflict = "overwrite"
	if _, err := l.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	l.Close()

	l, err = Open(dir, []string{dir}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if got := l.Settings().Conflict; got != "overwrite" {
		t.Fatalf("explicit overwrite was reset to %s", got)
	}
}

func TestAITimeoutNormalize(t *testing.T) {
	s := defaultSettings()
	if s.AI.TimeoutSec != 180 {
		t.Fatalf("default timeout %d", s.AI.TimeoutSec)
	}
	s.AI.TimeoutSec = 0
	if got := s.normalize("/lib", nil).AI.TimeoutSec; got != 180 {
		t.Fatalf("empty timeout = %d", got)
	}
	s.AI.TimeoutSec = 5
	if got := s.normalize("/lib", nil).AI.TimeoutSec; got != 30 {
		t.Fatalf("short timeout = %d", got)
	}
	s.AI.TimeoutSec = 9000
	if got := s.normalize("/lib", nil).AI.TimeoutSec; got != 3600 {
		t.Fatalf("long timeout = %d", got)
	}
	if got := (AIConfig{TimeoutSec: 600}).RequestTimeout(); got != 600*time.Second {
		t.Fatalf("request timeout %s", got)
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

func TestOneClickMatching(t *testing.T) {
	title := "怪奇物语 Stranger Things"
	for _, c := range []struct {
		text string
		want bool
	}{
		{"Stranger.Things.S04.1080p.WEB", true},
		{"怪奇物语第四季 简繁英双语", true},
		{"Stranger Thing S04", false},
		{"Things S04", false},
	} {
		if got := titleMatches(c.text, title); got != c.want {
			t.Errorf("titleMatches(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	if !candMatches(online.Candidate{Title: "怪奇物语 第四季"}, title, 4, true) || candMatches(online.Candidate{Title: "怪奇物语 第三季"}, title, 4, true) {
		t.Error("season check after split title")
	}
	for s, want := range map[string]int{"4": 4, "四": 4, "十": 10, "十二": 12, "二十一": 21} {
		if got := seasonNum(s); got != want {
			t.Errorf("seasonNum(%q) = %d, want %d", s, got, want)
		}
	}

	for _, c := range []struct {
		cand online.Candidate
		a, b string
		want int
	}{
		{online.Candidate{Language: "双语", Bilingual: true}, "zh", "en", 3},
		{online.Candidate{Language: "简体&英文"}, "zh", "en", 3},
		{online.Candidate{Language: "双语", Bilingual: true}, "zh", "ja", 2},
		{online.Candidate{Language: "简体 日语"}, "zh", "ja", 3},
		{online.Candidate{Language: "en"}, "zh", "en", 1},
		{online.Candidate{Language: "ja"}, "zh", "en", 0},
		{online.Candidate{Title: "x"}, "zh", "en", 1},
	} {
		if got := candPairScore(c.cand, c.a, c.b); got != c.want {
			t.Errorf("candPairScore(%+v, %s+%s) = %d, want %d", c.cand.Language, c.a, c.b, got, c.want)
		}
	}

	ps, ss := Slot{Lang: "zh", Rule: "auto"}, Slot{Lang: "en", Rule: "auto"}
	subs := []Sub{{ID: 1, Kind: "file", Origin: "local", Lang: "zh"}, {ID: 2, Kind: "file", Origin: "local", Lang: "en"}}
	if src, to := pairSource(subs, ps, ss); src == nil || src.ID != 2 || to != "zh" {
		t.Errorf("pairSource prefers English source, got %+v → %s", src, to)
	}
	if src, to := pairSource(subs[:1], ps, Slot{Lang: "ja", Rule: "auto"}); src == nil || src.ID != 1 || to != "ja" {
		t.Errorf("pairSource zh → ja, got %+v → %s", src, to)
	}
	if !hasPairBi([]Sub{{Lang: "bi"}}, ps, ss) || hasPairBi([]Sub{{Lang: "bi:zh+ja"}}, ps, ss) {
		t.Error("hasPairBi should only accept the configured pair")
	}
	if q := packQuery(&Pack{Name: "Stranger.Things.S04.1080p.chs.eng.zip"}); q != "Stranger Things" {
		t.Errorf("packQuery = %q", q)
	}
}
