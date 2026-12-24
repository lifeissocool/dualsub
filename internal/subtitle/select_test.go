package subtitle

import "testing"

func TestSuggestPrefersMonoSRTOverASSAndBilingual(t *testing.T) {
	tracks := []Track{
		{Number: 9, Language: "chi", Name: "Simplified Chinese & English", Codec: "S_TEXT/ASS", Text: true, Default: true},
		{Number: 10, Language: "chi", Name: "Simplified Chinese & English", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 11, Language: "chi", Name: "Simplified Chinese", Codec: "S_TEXT/ASS", Text: true},
		{Number: 12, Language: "chi", Name: "Simplified Chinese", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 16, Language: "chi", Name: "Traditional Chinese", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 17, Language: "eng", Name: "English", Codec: "S_TEXT/UTF8", Text: true},
	}
	sug := Suggest(tracks, "chs", "eng")
	if sug.Primary == nil || sug.Primary.Number != 12 {
		t.Fatalf("primary=%v", sug.Primary)
	}
	if sug.Secondary == nil || sug.Secondary.Number != 17 {
		t.Fatalf("secondary=%v", sug.Secondary)
	}
	if sug.AlreadyDual {
		t.Fatal("should merge monolingual tracks")
	}
}

func TestSuggestNoTracks(t *testing.T) {
	sug := Suggest(nil, "chs", "eng")
	if sug.Primary != nil || sug.Reason == "" {
		t.Fatalf("%+v", sug)
	}
}

func TestSuggestMarksExistingBilingualTrack(t *testing.T) {
	tracks := []Track{
		{Number: 3, Language: "chi", Name: "Simplified Chinese & English", Codec: "S_TEXT/ASS", Text: true, Default: true},
	}
	sug := Suggest(tracks, "chs", "eng")
	if !sug.AlreadyDual || sug.Primary == nil || sug.Primary.Number != 3 {
		t.Fatalf("%+v", sug)
	}
	if sug.Secondary != nil {
		t.Fatalf("secondary=%v", sug.Secondary)
	}
}

func TestSuggestDoesNotTreatOtherPairAsExistingDual(t *testing.T) {
	tracks := []Track{
		{Number: 3, Language: "chi", Name: "Simplified Chinese & English", Codec: "S_TEXT/ASS", Text: true},
		{Number: 4, Language: "chi", Name: "Traditional Chinese", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 5, Language: "eng", Name: "English", Codec: "S_TEXT/UTF8", Text: true},
	}
	sug := Suggest(tracks, "cht", "eng")
	if sug.AlreadyDual {
		t.Fatal("simplified bilingual track should not satisfy cht+eng")
	}
}

func TestASSPayloadToText(t *testing.T) {
	got := ASSPayloadToText(`1,0,Default,,0,0,0,,{\an8}你好\NHello`)
	if got != "你好\nHello" {
		t.Fatalf("got %q", got)
	}
}

func TestMergeByStartTime(t *testing.T) {
	primary := []Cue{{StartMs: 1000, EndMs: 2000, Text: "你好"}}
	secondary := []Cue{{StartMs: 1100, EndMs: 2100, Text: "Hello"}}
	got := Merge(primary, secondary)
	if len(got) != 1 || got[0].Text != "你好\nHello" {
		t.Fatalf("%+v", got)
	}
}

func TestSuggestCommonLanguages(t *testing.T) {
	tracks := []Track{
		{Number: 2, Language: "jpn", Name: "Japanese", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 3, Language: "chi", Name: "简体中文", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 4, Language: "ko", Name: "", Codec: "S_TEXT/UTF8", Text: true},
		{Number: 5, Language: "und", Name: "Français", Codec: "S_TEXT/UTF8", Text: true},
	}
	sug := Suggest(tracks, "chs", "jpn")
	if sug.Primary == nil || sug.Primary.Number != 3 || sug.Secondary == nil || sug.Secondary.Number != 2 {
		t.Fatalf("chs+jpn: %+v", sug)
	}
	sug = Suggest(tracks, "kor", "fra")
	if sug.Primary == nil || sug.Primary.Number != 4 || sug.Secondary == nil || sug.Secondary.Number != 5 {
		t.Fatalf("kor+fra: %+v", sug)
	}
	if OutputCode("ja") != "jpn" || OutputCode("fr") != "fra" {
		t.Fatalf("output codes %s %s", OutputCode("ja"), OutputCode("fr"))
	}
	if !isBilingualName("日本語 / 中文") || isBilingualName("Japanese") {
		t.Fatal("bilingual names")
	}
}
