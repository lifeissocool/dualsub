package subtitle

import (
	"strings"
	"testing"
)

func directorCfg(style string) FxConfig {
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.UseAI = true
	cfg.AIMode = FxAIDirector
	cfg.AIStyle = style
	cfg.Emphasis.Enabled = true
	return cfg
}

func TestDirectorVarietyEffects(t *testing.T) {
	cues := []Cue{
		{StartMs: 0, EndMs: 3000, PrimaryText: "冲啊！", SecondaryText: "Charge!"},
		{StartMs: 3500, EndMs: 6500, PrimaryText: "今天的嘉宾是谁"},
		{StartMs: 7000, EndMs: 9000, PrimaryText: "普通的一句"},
	}
	notes := map[int]FxNote{
		0: {Index: 0, Dir: &FxDirective{Enter: "bounce", EnterMs: 240, Exit: "shrink", ExitMs: 140, Accent: "shake",
			Scale: 130, Color: "#FFE066", OutlineColor: "#FF3D7F", Outline: 5, Rotate: -4, Bold: true}},
		1: {Index: 1, Dir: &FxDirective{Enter: "slide-left", EnterMs: 200, Position: "top", PerChar: "rainbow"}},
	}
	ass := RenderFx(cues, notes, directorCfg(FxStyleVariety))

	for _, want := range []string{
		`\fscx52\fscy52\t(0,108,\fscx153\fscy153)`, // bounce from 40% of 130
		`\frz-4`, `\b1`, `\1c&H0066E0FF`, `\3c&H007F3DFF`, `\bord5`,
		`\frz1)`,                       // shake wiggles around the tilt (-4+5)
		`\t(2860,3000,\fscx13\fscy13)`, // shrink exit at the end of the cue
	} {
		if !strings.Contains(ass, want) {
			t.Fatalf("missing %q in director output:\n%s", want, ass)
		}
	}
	lines := strings.Split(ass, "\n")
	var second string
	for _, l := range lines {
		if strings.Contains(l, "0:00:03.50") {
			second = l
		}
	}
	if !strings.Contains(second, `{\an8\fad(200,0)\an8\move(`) && !strings.Contains(second, `\an8\move(1200,`) {
		t.Fatalf("slide-left at top expected: %s", second)
	}
	if !strings.Contains(second, `{\1c&H005A5AFF}今`) || !strings.Contains(second, `{\1c&H0047B3FF}天`) {
		t.Fatalf("rainbow per-char colours expected: %s", second)
	}
	// Cue without a directive keeps the preset rendering.
	if !strings.Contains(ass, "普通的一句") {
		t.Fatal("undirected cue missing")
	}
}

func TestDirectorCinematicStripsLoudEffects(t *testing.T) {
	d := NormalizeFxDirective(FxDirective{Enter: "spin-in", Exit: "shrink", Accent: "shake", Scale: 160, Rotate: 10, PerChar: "rainbow", Color: "red"}, FxStyleCinematic)
	if d.Enter != "fade" || d.Exit != "fade" || d.Accent != "" || d.Scale != 115 || d.Rotate != 0 || d.PerChar != "" || d.Color != "" {
		t.Fatalf("cinematic must strip variety effects: %+v", d)
	}
	v := NormalizeFxDirective(FxDirective{Enter: "teleport", EnterMs: 99999, Scale: 999, Rotate: 90, Position: "left", Outline: 99}, FxStyleVariety)
	if v.Enter != "fade" || v.EnterMs != 1200 || v.Scale != 170 || v.Rotate != 12 || v.Position != "" || v.Outline != 8 {
		t.Fatalf("variety directive must still be clamped: %+v", v)
	}
}

func TestDirectorIgnoredWhenModeIsAssist(t *testing.T) {
	cfg := directorCfg(FxStyleVariety)
	cfg.AIMode = FxAIAssist
	notes := map[int]FxNote{0: {Index: 0, Dir: &FxDirective{Enter: "bounce", Rotate: 8}}}
	ass := RenderFx([]Cue{{StartMs: 0, EndMs: 3000, PrimaryText: "你好"}}, notes, cfg)
	if strings.Contains(ass, `\frz8`) {
		t.Fatalf("directive must only apply in director mode: %s", ass)
	}
}

func TestSanitizeASSOverride(t *testing.T) {
	ok, err := SanitizeASSOverride(`{\fad(100,9000)\an8\move(960,-999,960,80,0,300)\t(0,200,0.5,\fscx130\fscy130\1c&H00ff00&)\frz-3\blur99\3c&H123456&\alpha&H40&}`, 2000)
	if err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
	for _, want := range []string{`\fad(100,1000)`, `\move(960,-400,960,80,0,300)`, `\t(0,200,\fscx130\fscy130\1c&H00FF00&,0.5)`, `\blur20`, `\3c&H123456&`} {
		if !strings.Contains(ok, want) && !(want == `\t(0,200,\fscx130\fscy130\1c&H00FF00&,0.5)` && strings.Contains(ok, `\t(0,200,0.5,`)) {
			t.Fatalf("sanitized output missing %q: %s", want, ok)
		}
	}
	bad := []string{
		`{\p1}m 0 0 l 100 100`,                        // drawing mode
		`{\clip(0,0,100,100)}`,                        // expensive clip
		`{\k20}`,                                      // karaoke in head
		`{\fscx120}text{\b1}`,                         // multiple blocks / text
		`{\t(0,100,\move(0,0,1,1))}`,                  // non-animatable inside \t
		`{\t(0,100,\t(0,50,\b1))}`,                    // nested \t
		`{\org(0,0)}`,                                 // not whitelisted
		`{\c&Hzzzzzz&}`,                               // bad colour
		`{\fscx120` + strings.Repeat(`\b1`, 40) + `}`, // too many tags
	}
	for _, b := range bad {
		if out, err := SanitizeASSOverride(b, 2000); err == nil {
			t.Fatalf("expected rejection for %q, got %q", b, out)
		}
	}
}

func TestRawModeUsesValidatedTagsOnly(t *testing.T) {
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.UseAI = true
	cfg.AIMode = FxAIRaw
	cues := []Cue{{StartMs: 0, EndMs: 2000, PrimaryText: "爆炸了"}, {StartMs: 3000, EndMs: 5000, PrimaryText: "回退"}}
	notes := map[int]FxNote{
		0: {Index: 0, Raw: `\fad(80,80)\t(0,150,\fscx140\fscy140)\t(150,300,\fscx100\fscy100)`},
		1: {Index: 1, Raw: `\p1 m 0 0`}, // invalid -> preset rendering
	}
	ass := RenderFx(cues, notes, cfg)
	if !strings.Contains(ass, `{\fad(80,80)\t(0,150,\fscx140\fscy140)\t(150,300,\fscx100\fscy100)}爆炸了`) {
		t.Fatalf("raw tags should be used verbatim after validation: %s", ass)
	}
	if strings.Contains(ass, `\p1`) || !strings.Contains(ass, `{\fad(150,120)}回退`) {
		t.Fatalf("invalid raw block must fall back to the calm fade: %s", ass)
	}
}

func TestAIPlainCuesGetCalmFade(t *testing.T) {
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.UseAI = true
	cfg.AIMode = FxAIDirector
	cfg.Enter = FxAnim{Type: "pop", Ms: 180}
	cfg.Accent = "shake"
	cues := []Cue{{StartMs: 0, EndMs: 2000, PrimaryText: "早上好"}, {StartMs: 3000, EndMs: 5000, PrimaryText: "悄悄的"}, {StartMs: 6000, EndMs: 8000, PrimaryText: "快跑啊"}}
	notes := map[int]FxNote{
		0: {Index: 0, Mood: "sad"},
		2: {Index: 2, Tone: "shout"},
	}
	ass := RenderFx(cues, notes, cfg)
	if !strings.Contains(ass, `{\fad(380,320)}早上好`) {
		t.Fatalf("plain cue in a sad batch should get a slow fade: %s", ass)
	}
	if !strings.Contains(ass, `{\fad(150,120)}悄悄的`) {
		t.Fatalf("plain cue without note should get the default calm fade: %s", ass)
	}
	if !strings.Contains(ass, `\fscx`) {
		t.Fatalf("AI-flagged shout should keep the preset pop: %s", ass)
	}
	cfg.UseAI = false
	if ass := RenderFx(cues, nil, cfg); strings.Contains(ass, `{\fad(150,120)}悄悄的`) {
		t.Fatalf("without AI the preset animation must stay: %s", ass)
	}
}

func TestDirectorKeywordColorGlowAndNewExits(t *testing.T) {
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.UseAI = true
	cfg.AIMode = FxAIDirector
	cfg.AIStyle = FxStyleVariety
	cues := []Cue{{StartMs: 0, EndMs: 3000, PrimaryText: "我们中大奖了"}, {StartMs: 4000, EndMs: 7000, PrimaryText: "再见了朋友"}}
	notes := map[int]FxNote{
		0: {Index: 0, Keywords: []string{"大奖"}, Dir: &FxDirective{Enter: "bounce", EnterMs: 240, Accent: "jelly", KwColor: "#FFE066", KwScale: 150, Glow: true, Exit: "zoom", ExitMs: 200}},
		1: {Index: 1, Dir: &FxDirective{Enter: "fade", EnterMs: 300, Exit: "blur", ExitMs: 400}},
	}
	ass := RenderFx(cues, notes, cfg)
	for _, want := range []string{`\c&H0066E0FF`, `\fscx150`, `\blur4`, `\fscx116\fscy88`, `\t(2800,3000,\fscx145\fscy145)`, `\t(2600,3000,\blur10)`} {
		if !strings.Contains(ass, want) {
			t.Fatalf("missing %q in: %s", want, ass)
		}
	}
	d := NormalizeFxDirective(FxDirective{KwScale: 300, Glow: true, Exit: "zoom", Accent: "jelly"}, FxStyleCinematic)
	if d.KwScale != 120 || d.Glow || d.Exit != "fade" || d.Accent != "" {
		t.Fatalf("cinematic must tame loud fields: %+v", d)
	}
}

func TestPresetAccentAndNewEnterTypes(t *testing.T) {
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.Enter = FxAnim{Type: "zoom-out", Ms: 200}
	cfg.Exit = FxAnim{Type: "shrink", Ms: 150}
	cfg.Accent = "pulse"
	cfg.Emphasis.Enabled = true
	cfg.Emphasis.ToneStyle = true
	cfg.PerChar = FxPerChar{Type: "rainbow", Target: "primary"}
	cfg, warns := cfg.NormalizeWithWarnings()
	if len(warns) != 0 {
		t.Fatalf("new types must be valid preset values: %v", warns)
	}
	notes := map[int]FxNote{0: {Index: 0, Tone: "excited"}}
	ass := RenderFx([]Cue{{StartMs: 0, EndMs: 3000, PrimaryText: "太棒了吧"}}, notes, cfg)
	// excited steers zoom-out to pop (tone driven) and gets a pulse accent; rainbow colours apply.
	if !strings.Contains(ass, `\t(`) || !strings.Contains(ass, `\fscx120\fscy120`) || !strings.Contains(ass, `{\1c&H005A5AFF}太`) {
		t.Fatalf("expected pop + pulse + rainbow: %s", ass)
	}
}

func TestBuildFxPreviewCarriesDirective(t *testing.T) {
	cues := []Cue{{StartMs: 0, EndMs: 3000, PrimaryText: "冲啊"}, {StartMs: 4000, EndMs: 7000, PrimaryText: "第二句"}}
	notes := map[int]FxNote{1: {Index: 1, Dir: &FxDirective{Enter: "bounce", Rotate: 5, Position: "top", Accent: "shake"}}}
	pv := BuildFxPreview(cues, notes, directorCfg(FxStyleVariety))
	var got *FxPreviewCue
	for i := range pv {
		if pv[i].Index == 1 {
			got = &pv[i]
		}
	}
	if got == nil || !got.Directed || got.Enter != "bounce" || got.Rotate != 5 || got.Position != "top" || got.Accent != "shake" {
		t.Fatalf("preview must carry the directive: %+v", pv)
	}
}
