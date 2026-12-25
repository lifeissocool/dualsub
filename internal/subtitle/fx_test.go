package subtitle

import (
	"strings"
	"testing"
)

func TestBuiltinFxPresets(t *testing.T) {
	presets := BuiltinFxPresets(DefaultStyle())
	if len(presets) != 7 {
		t.Fatalf("expected 7 builtin presets, got %d", len(presets))
	}
	for _, p := range presets {
		if p.Source != "builtin" || p.ID == "" || p.Name == "" {
			t.Fatalf("bad preset: %+v", p)
		}
	}
}

func TestRenderFxAnimationsAndConstraints(t *testing.T) {
	cues := PrepareFxCues([]Cue{
		{StartMs: 0, EndMs: 3000, Text: "<font color=\"#fff\"><b>是的主厨，快跑！</b></font>\nYes chef, run!"},
		{StartMs: 4000, EndMs: 4200, Text: "太短了不能打字机"},
		{StartMs: 5000, EndMs: 8000, Text: "♪ 今晚唱歌 ♪"},
		{StartMs: 5200, EndMs: 7500, Text: "同一时间的第二句"},
	}, true)

	// 1. Pop + keyword emphasis
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.Enter = FxAnim{Type: "pop", Ms: 200}
	cfg.Exit = FxAnim{Type: "fade", Ms: 150}
	cfg.Emphasis.Enabled = true
	cfg.Emphasis.Keywords = []string{"快跑"}
	ass := RenderFx(cues, nil, cfg)
	if !strings.Contains(ass, `\fscx80\fscy80\t(`) {
		t.Fatalf("expected pop animation: %s", ass)
	}
	if strings.Contains(ass, "<font") {
		t.Fatalf("HTML tags should be stripped: %s", ass)
	}
	if !strings.Contains(ass, "快跑") || !strings.Contains(ass, "Yes chef, run!") {
		t.Fatalf("expected both primary and secondary text: %s", ass)
	}

	// 2. Typewriter downgrades to fade on short cue (200ms / 8 chars = 25ms < 40ms)
	cfgTw := DefaultFxConfig(DefaultStyle())
	cfgTw.Enter = FxAnim{Type: "typewriter", Ms: 240}
	cfgTw.Exit = FxAnim{Type: "none"}
	assTw := RenderFx(cues[1:2], nil, cfgTw)
	if strings.Contains(assTw, `\alpha&HFF&`) || !strings.Contains(assTw, `\fad(`) {
		t.Fatalf("short cue should downgrade typewriter to fade: %s", assTw)
	}

	// 3. Karaoke on song line + simultaneous cue layering
	cfgK := DefaultFxConfig(DefaultStyle())
	cfgK.PerChar = FxPerChar{Type: "karaoke", Target: "song", HighlightColor: "#66E3FF"}
	assK := RenderFx(cues[2:4], nil, cfgK)
	if !strings.Contains(assK, `{\kf`) {
		t.Fatalf("song line should get karaoke \\kf tags: %s", assK)
	}
	if !strings.Contains(assK, "Dialogue: 0,") || !strings.Contains(assK, "Dialogue: 1,") {
		t.Fatalf("overlapping cues should get distinct layers: %s", assK)
	}

	// 4. AI note shout + keyword validation (non-substring dropped)
	cfgAI := DefaultFxConfig(DefaultStyle())
	cfgAI.Emphasis.Enabled = true
	cfgAI.Emphasis.ToneStyle = true
	notes := map[int]FxNote{
		0: {Index: 0, Type: "dialogue", Tone: "shout", Keywords: []string{"主厨", "不存在的词"}, Emphasis: 2},
	}
	assAI := RenderFx(cues[:1], notes, cfgAI)
	// Shout steers the animation to a pop (scaled to 114%) and bolds the line.
	if !strings.Contains(assAI, `\fscx114\fscy114)`) || !strings.Contains(assAI, `\b1`) {
		t.Fatalf("shout tone should pop, scale and bold: %s", assAI)
	}
	// emphasis=2 enlarges the keyword on top of the tone scale and restores the tone scale afterwards.
	if !strings.Contains(assAI, `主厨{\c&H00FFFFFF\b1\fscx114\fscy114}`) {
		t.Fatalf("keyword close tag should restore the tone scale, not 100%%: %s", assAI)
	}
	if strings.Contains(assAI, "不存在的词") {
		t.Fatalf("non-substring keyword should be discarded")
	}
}

func TestRenderFxToneAnimationThoughtAndSecondaryKeywords(t *testing.T) {
	cues := []Cue{
		{StartMs: 0, EndMs: 4000, PrimaryText: "我再也不会回来了。", SecondaryText: "I will never come back."},
		{StartMs: 5000, EndMs: 9000, PrimaryText: "她还在等我吗……", SecondaryText: "Is she still waiting?"},
		{StartMs: 10000, EndMs: 12000, PrimaryText: "只有一条单语"},
	}
	cfg := DefaultFxConfig(DefaultStyle())
	cfg.Enter = FxAnim{Type: "fade", Ms: 200}
	cfg.Exit = FxAnim{Type: "fade", Ms: 150}
	cfg.Emphasis.Enabled = true
	cfg.Emphasis.ToneStyle = true
	notes := map[int]FxNote{
		0: {Index: 0, Type: "dialogue", Tone: "sad", Keywords: []string{"再也"}, KeywordsSec: []string{"never", "不存在"}, Emphasis: 1},
		1: {Index: 1, Type: "thought", Tone: "whisper"},
	}
	ass := RenderFx(cues, notes, cfg)

	// sad: slower fade-in (>= 380ms), dimmer, slightly smaller.
	if !strings.Contains(ass, `\fad(380,`) || !strings.Contains(ass, `\alpha&H30&`) || !strings.Contains(ass, `\fscx96\fscy96`) {
		t.Fatalf("sad tone should slow the fade and dim the line: %s", ass)
	}
	// secondary line keyword is highlighted; unknown secondary keyword dropped.
	if !strings.Contains(ass, `never`) || !strings.Contains(ass, `\fscx`) || strings.Contains(ass, "不存在") {
		t.Fatalf("secondary keyword handling wrong: %s", ass)
	}
	// thought line uses the Thought style + soft blur; whisper steers entrance to blur.
	if !strings.Contains(ass, ",Thought,") {
		t.Fatalf("thought note should use the Thought style: %s", ass)
	}
	if !strings.Contains(ass, `\blur6\t(0,`) {
		t.Fatalf("whisper tone should steer entrance to blur: %s", ass)
	}
	// Monolingual cue keeps working and emits no secondary-line markup.
	lines := strings.Split(ass, "\n")
	last := lines[len(lines)-2]
	if !strings.Contains(last, "只有一条单语") || strings.Contains(last, `\N`) {
		t.Fatalf("monolingual cue should render a single line: %q", last)
	}

	// Tone styling off: tone must not change animation.
	cfg.Emphasis.ToneStyle = false
	plain := RenderFx(cues[:1], notes, cfg)
	if strings.Contains(plain, `\alpha&H30&`) || strings.Contains(plain, `\fad(380,`) {
		t.Fatalf("tone effects must be gated by toneStyle: %s", plain)
	}
}

func TestPrepareFxCuesMultiLineBilingual(t *testing.T) {
	got := PrepareFxCues([]Cue{
		{StartMs: 0, EndMs: 2000, Text: "- 你好吗？\n- 我很好。\n- How are you?\n- I'm fine."},
		{StartMs: 3000, EndMs: 5000, Text: "第一行\n第二行\n第三行"}, // monolingual wrapped text must stay together
	}, true)
	if len(got) != 2 {
		t.Fatalf("unexpected cues: %+v", got)
	}
	if got[0].PrimaryText != "- 你好吗？\n- 我很好。" || got[0].SecondaryText != "- How are you?\n- I'm fine." {
		t.Fatalf("multi-line bilingual should split by script: %+v", got[0])
	}
	if got[1].SecondaryText != "" || got[1].PrimaryText != "第一行\n第二行\n第三行" {
		t.Fatalf("monolingual multi-line cue must not be split: %+v", got[1])
	}
}

func TestPresetPackParseAndExport(t *testing.T) {
	raw := []byte(`{
		"schema": "dualsub-fx-preset",
		"version": 1,
		"presets": [
			{
				"id": "custom-pink",
				"name": "粉色综艺",
				"description": "测试导入",
				"config": {
					"base": { "font": "站酷快乐体", "fontSize": 200 },
					"enter": { "type": "spin3d", "ms": 180 }
				}
			}
		]
	}`)
	presets, warns, err := ParseFxPresetPack(raw, DefaultStyle())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(presets) != 1 || presets[0].Config.Enter.Type != "fade" || presets[0].Config.Base.FontSize != 96 || !presets[0].CustomFont {
		t.Fatalf("unexpected normalized preset: %+v", presets)
	}
	if len(warns) < 3 {
		t.Fatalf("expected warnings for fontSize, enter.type, and custom font, got %v", warns)
	}
	out, err := FormatFxPresetPack(presets)
	if err != nil || !strings.Contains(string(out), `"dualsub-fx-preset"`) {
		t.Fatalf("export failed: %v %s", err, string(out))
	}

	// Future schema version must be rejected
	_, _, err = ParseFxPresetPack([]byte(`{"schema":"dualsub-fx-preset","version":99,"presets":[{"name":"x"}]}`), DefaultStyle())
	if err == nil {
		t.Fatal("expected future schema version to fail")
	}
}
