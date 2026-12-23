package subtitle

import "testing"

func TestParseASSVTTAndShift(t *testing.T) {
	ass := ParseASS(`[Script Info]
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:02.50,Default,,0,0,0,,你好{\\b1}世界
`)
	if len(ass) != 1 || ass[0].Text != "你好世界" || ass[0].StartMs != 1000 {
		t.Fatalf("%+v", ass)
	}

	vtt := ParseVTT("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n")
	if len(vtt) != 1 || vtt[0].Text != "Hello" {
		t.Fatalf("%+v", vtt)
	}

	shifted := ShiftCues([]Cue{{StartMs: 500, EndMs: 800, Text: "a"}}, -700)
	if shifted[0].StartMs != 0 || shifted[0].EndMs != 100 {
		t.Fatalf("%+v", shifted)
	}

	srt := ParseSubtitle("x.srt", "1\n00:00:01,000 --> 00:00:02,000\n你好\nHello\n")
	if len(srt) != 1 || srt[0].Text != "你好\nHello" {
		t.Fatalf("%+v", srt)
	}
}
