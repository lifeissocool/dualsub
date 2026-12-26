package subtitle

import "testing"

func TestBuildRenderDocASS(t *testing.T) {
	ass := `[Script Info]
PlayResX: 1920
PlayResY: 1080

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Pri,Noto Sans CJK SC,64,&H00FFFFFF,&H000000FF,&H00000000,&H64000000,-1,0,0,0,100,100,0,0,1,3,1,2,40,40,60,1
Style: Sec,Arial,52,&H008AE0FF,&H000000FF,&H00000000,&H64000000,0,0,0,0,100,100,0,0,1,2,0,2,40,40,20,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 1,0:00:01.00,0:00:03.50,Pri,,0,0,0,,{\fad(200,150)\an8\pos(960,120)\c&H0000FFFF&\t(0,300,\fscx120)}快{\k20}一点
Dialogue: 0,0:00:01.00,0:00:03.50,Sec,,0,0,0,,Hurry up
Dialogue: 0,0:00:04.00,0:00:05.00,Pri,,0,0,0,,{\move(100,900,800,900,0,500)}走吧\N第二行
`
	doc := BuildRenderDoc("x.fx.ass", ass, DefaultStyle())
	if doc.PlayResX != 1920 || doc.PlayResY != 1080 {
		t.Fatalf("playres %dx%d", doc.PlayResX, doc.PlayResY)
	}
	if len(doc.Cues) != 2 {
		t.Fatalf("cues = %d, want 2 (same-time lines merged)", len(doc.Cues))
	}
	c := doc.Cues[0]
	if len(c.Events) != 2 || c.StartMs != 1000 || c.EndMs != 3500 {
		t.Fatalf("cue %+v", c)
	}
	ev := c.Events[0]
	if ev.Layer != 1 || ev.FadeIn != 200 || ev.FadeOut != 150 || ev.Pos == nil || ev.Pos[1] != 120 || ev.Style.Align != 8 {
		t.Fatalf("event %+v", ev)
	}
	if ev.Style.Font != "Noto Sans CJK SC" || ev.Style.Size != 64 || !ev.Style.Bold || ev.Style.Outline != 3 {
		t.Fatalf("style %+v", ev.Style)
	}
	if len(ev.Spans) != 2 || ev.Spans[0].Style == nil || ev.Spans[0].Style.Color != "#FFFF00" {
		t.Fatalf("spans %+v", ev.Spans)
	}
	if len(ev.K) != 1 || ev.K[0].At != 0 || ev.K[0].Color != "#FF0000" {
		t.Fatalf("karaoke %+v", ev.K)
	}
	if ev.Style.SecondaryColor != "#FF0000" {
		t.Fatalf("secondary colour %q", ev.Style.SecondaryColor)
	}
	if doc.Cues[1].Events[0].Move == nil || doc.Cues[1].Events[0].Move.T2 != 500 {
		t.Fatalf("move %+v", doc.Cues[1].Events[0].Move)
	}
	if got := doc.Cues[1].Events[0].Spans[0].Text; got != "走吧\n第二行" {
		t.Fatalf("line break %q", got)
	}
	if doc.Approx {
		t.Fatal("supported \\t scale animation should not mark the preview approximate")
	}
	if len(ev.Spans[0].Tweens) != 1 || ev.Spans[0].Tweens[0].ScaleX == nil || *ev.Spans[0].Tweens[0].ScaleX != 120 {
		t.Fatalf("scale tween %+v", ev.Spans[0].Tweens)
	}
}

func TestBuildRenderDocTypewriter(t *testing.T) {
	ass := `[Script Info]
PlayResX: 1920
PlayResY: 1080

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Pri,Arial,64,&H00FFFFFF,&H000000FF,&H00000000,&H64000000,0,0,0,0,100,100,0,0,1,3,1,2,40,40,60,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.40,0:00:02.00,Pri,,0,0,0,,{\alpha&HFF&\t(0,80,\alpha&H00&)}厨{\alpha&HFF&\t(80,160,\alpha&H00&)}房
`
	doc := BuildRenderDoc("tw.ass", ass, DefaultStyle())
	if doc.Approx {
		t.Fatal("typewriter alpha tweens should be previewable")
	}
	if len(doc.Cues) != 1 || len(doc.Cues[0].Events) != 1 {
		t.Fatalf("cues %+v", doc.Cues)
	}
	spans := doc.Cues[0].Events[0].Spans
	if len(spans) != 2 || spans[0].Text != "厨" || spans[1].Text != "房" {
		t.Fatalf("spans %+v", spans)
	}
	for i, sp := range spans {
		if sp.Style == nil || sp.Style.Alpha != 0 {
			t.Fatalf("span %d should start hidden: %+v", i, sp.Style)
		}
		if len(sp.Tweens) != 1 || sp.Tweens[0].Alpha == nil || *sp.Tweens[0].Alpha != 1 {
			t.Fatalf("span %d tween %+v", i, sp.Tweens)
		}
	}
	if spans[0].Tweens[0].T1 != 0 || spans[0].Tweens[0].T2 != 80 || spans[1].Tweens[0].T1 != 80 || spans[1].Tweens[0].T2 != 160 {
		t.Fatalf("tween times %+v %+v", spans[0].Tweens[0], spans[1].Tweens[0])
	}
}

func TestBuildRenderDocSRT(t *testing.T) {
	doc := BuildRenderDoc("a.srt", "1\n00:00:01,000 --> 00:00:02,000\n你好\nHello\n", DefaultStyle())
	if doc.Format != "srt" || len(doc.Cues) != 1 || len(doc.Cues[0].Events[0].Spans) != 3 {
		t.Fatalf("%+v", doc)
	}
}

func TestASSColor(t *testing.T) {
	if c, a := parseASSColor("&H8000FF00", 1); c != "#00FF00" || a < 0.49 || a > 0.51 {
		t.Fatalf("%s %v", c, a)
	}
}
