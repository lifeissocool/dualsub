package online

import "testing"

func TestScoreAndSortPrefersHashThenEpisode(t *testing.T) {
	items := []Candidate{
		{Provider: "assrt", ID: "1", Title: "Other", Release: "Other", Language: "en", Downloads: 9000},
		{Provider: "opensubtitles", ID: "2", Title: "Show", Release: "Show.S01E02", Language: "zh-cn", Season: 1, Episode: 2, Downloads: 10},
		{Provider: "shooter", ID: "3", Title: "Show", Release: "Show", Language: "zh", HashMatch: true, Downloads: 1},
	}
	scoreAndSort(items, ParsedName{Query: "Show S01E02", FileName: "Show.S01E02.mkv", Season: 1, Episode: 2}, "chs,eng")
	if items[0].ID != "3" {
		t.Fatalf("hash should rank first: %+v", items)
	}
	if items[1].ID != "2" {
		t.Fatalf("episode match should rank second: %+v", items)
	}
}
