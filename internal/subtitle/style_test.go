package subtitle

import (
	"strings"
	"testing"
)

func TestMergeHonorsSecondaryFirst(t *testing.T) {
	primary := []Cue{{StartMs: 1000, EndMs: 2000, Text: "你好"}}
	secondary := []Cue{{StartMs: 1100, EndMs: 2100, Text: "Hello"}}
	got := MergeStyled(primary, secondary, Style{Order: "secondary-first"})
	if len(got) != 1 || got[0].Text != "Hello\n你好" {
		t.Fatalf("%+v", got)
	}
}

func TestSRTColorStyle(t *testing.T) {
	cues := []Cue{{StartMs: 0, EndMs: 1000, PrimaryText: "你好", SecondaryText: "Hello", Text: "你好\nHello"}}
	got := ApplySRTStyle(cues, Style{ColorEnabled: true, PrimaryColor: "#FFFFFF", SecondaryColor: "#FFE08A"})
	if len(got) != 1 || !strings.Contains(got[0].Text, `<font color="#FFFFFF">你好</font>`) {
		t.Fatalf("%q", got[0].Text)
	}
	if !strings.Contains(got[0].Text, `<font color="#FFE08A">Hello</font>`) {
		t.Fatalf("%q", got[0].Text)
	}
}

func TestFormatASSContainsDialogue(t *testing.T) {
	cues := []Cue{{StartMs: 1000, EndMs: 2500, PrimaryText: "你好", SecondaryText: "Hello"}}
	got := FormatASS(cues, Style{ColorEnabled: true, FontSize: 24})
	if !strings.Contains(got, "Dialogue:") || !strings.Contains(got, "你好") || !strings.Contains(got, "Hello") {
		t.Fatalf("%s", got)
	}
	if strings.Contains(got, `\fad`) {
		t.Fatalf("fade should be off by default: %s", got)
	}
}

func TestFormatASSFade(t *testing.T) {
	cues := []Cue{
		{StartMs: 1000, EndMs: 3000, PrimaryText: "长句"},
		{StartMs: 4000, EndMs: 4200, PrimaryText: "短句"},
	}
	got := FormatASS(cues, Style{Format: "ass", Fade: true, FadeMs: 300})
	if !strings.Contains(got, `{\fad(300,300)}长句`) {
		t.Fatalf("expected 300ms fade: %s", got)
	}
	if !strings.Contains(got, `{\fad(100,100)}短句`) {
		t.Fatalf("fade should be capped at half the cue duration: %s", got)
	}
}
