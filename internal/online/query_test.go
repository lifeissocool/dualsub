package online

import "testing"

func TestParseNameMovieAndTV(t *testing.T) {
	movie := ParseName("The.Matrix.1999.1080p.BluRay.x264-GROUP.mkv")
	if movie.Year != 1999 || movie.TV {
		t.Fatalf("%+v", movie)
	}
	if movie.Query == "" || movie.Title == "" {
		t.Fatalf("empty query: %+v", movie)
	}

	tv := ParseName("Show.Name.S01E02.720p.WEB-DL.mkv")
	if !tv.TV || tv.Season != 1 || tv.Episode != 2 {
		t.Fatalf("%+v", tv)
	}

	alt := ParseName("Show.Name.1x03.mkv")
	if !alt.TV || alt.Season != 1 || alt.Episode != 3 {
		t.Fatalf("%+v", alt)
	}

	cn := ParseName("某剧.第12集.mkv")
	if !cn.TV || cn.Episode != 12 {
		t.Fatalf("%+v", cn)
	}

	release := ParseName("Stranger.Things.S05E01.Chapter.One.The.Crawl.2160p.NF.WEB-DL.DDP.5.1.Atmos.DV.H.265-BlackTV.mkv")
	if !release.TV || release.Season != 5 || release.Episode != 1 {
		t.Fatalf("%+v", release)
	}
	if release.Query != "Stranger Things Chapter One The Crawl S05E01" {
		t.Fatalf("query=%q", release.Query)
	}

	noExt := ParseName("Stranger.Things.S05E01.Chapter.One.The.Crawl.2160p.NF.WEB-DL.DDP.5.1.Atmos.DV.H.265-BlackTV")
	if noExt.Query != "Stranger Things Chapter One The Crawl S05E01" {
		t.Fatalf("query without extension=%q", noExt.Query)
	}
}

func TestProviderLanguageCodes(t *testing.T) {
	if got := osSearchLanguages("chs,eng"); got != "en,zh-cn" {
		t.Fatalf("opensubtitles languages=%q", got)
	}
	if got := osSearchLanguages("cht,eng"); got != "en,zh-tw" {
		t.Fatalf("opensubtitles traditional=%q", got)
	}
	if got := subdlSearchLanguages("chs,eng"); got != "ZH,EN" {
		t.Fatalf("subdl languages=%q", got)
	}
	if got := subdlSearchLanguages("cht,eng"); got != "ZH_BG,EN" {
		t.Fatalf("subdl traditional=%q", got)
	}
	if !languageMatches("zh-cn", "chs") || !languageMatches("EN", "eng") || !languageMatches("ZH_BG", "cht") {
		t.Fatal("language match failed")
	}
	if languageMatches("en", "chs") {
		t.Fatal("english should not match chinese")
	}
}
