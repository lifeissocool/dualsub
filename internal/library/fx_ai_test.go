package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"dualsub/internal/subtitle"
)

func fxTestCfg(mode, style string) subtitle.FxConfig {
	cfg := subtitle.DefaultFxConfig(subtitle.DefaultStyle())
	cfg.UseAI = true
	cfg.AIMode = mode
	cfg.AIStyle = style
	return cfg
}

func TestFxBatchBodyCarriesContextTimingAndSecondary(t *testing.T) {
	lines := []fxAILine{
		{Pri: "第一句", StartMs: 0, EndMs: 1000},
		{Pri: "第二句", StartMs: 1000, EndMs: 2000},
		{Pri: "快跑！", Sec: "Run!", StartMs: 62000, EndMs: 63500},
		{Pri: "第四句", StartMs: 64000, EndMs: 65000},
	}
	body := fxBatchBody(lines, 2, 3)
	for _, want := range []string{"上文", "- [00:00] 第一句", "- [00:01] 第二句", "1. [01:02 · 1.5s] 快跑！ || Run!", "下文", "- [01:04] 第四句"} {
		if !strings.Contains(body, want) {
			t.Fatalf("batch body missing %q:\n%s", want, body)
		}
	}
	cfg := fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleAuto)
	other := append([]fxAILine(nil), lines...)
	other[1].Pri = "改过的上文"
	if fxBatchKey(cfg, "m", body) == fxBatchKey(cfg, "m", fxBatchBody(other, 2, 3)) {
		t.Fatal("cache key must change when the context changes")
	}
	if fxBatchKey(cfg, "m1", body) == fxBatchKey(cfg, "m2", body) {
		t.Fatal("cache key must depend on the model")
	}
	variety := fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleVariety)
	assist := fxTestCfg(subtitle.FxAIAssist, "")
	raw := fxTestCfg(subtitle.FxAIRaw, "")
	keys := map[string]bool{}
	for _, c := range []subtitle.FxConfig{cfg, variety, assist, raw} {
		keys[fxBatchKey(c, "m", body)] = true
	}
	if len(keys) != 4 {
		t.Fatal("each AI mode / director style must have its own cache entry")
	}
}

func TestSanitizeBatchNotesGuardsAgainstHallucination(t *testing.T) {
	lines := []fxAILine{
		{Pri: "我再也不会回来了", Sec: "I will never come back"},
		{Pri: "好"},
	}
	got := sanitizeBatchNotes([]fxAIItem{
		{I: 1, Type: "thought", Tone: "angry", Keywords: []string{"再也", "不存在", "我再也不会回来了", "再"}, KW2: []string{"never", "hallucinated"}, Emphasis: 9},
		{I: 1, Type: "song"}, // duplicate index ignored
		{I: 2, Type: "weird", Keywords: []string{"好"}},
		{I: 3, Type: "dialogue"}, // out of range
	}, lines, fxTestCfg(subtitle.FxAIAssist, ""), "")
	if len(got) != 2 {
		t.Fatalf("unexpected notes: %+v", got)
	}
	n := got[0]
	if n.Index != 0 || n.Type != "thought" || n.Tone != "normal" || n.Emphasis != 2 || n.Dir != nil {
		t.Fatalf("enum/clamp handling wrong: %+v", n)
	}
	if len(n.Keywords) != 1 || n.Keywords[0] != "再也" {
		t.Fatalf("primary keywords must be real, non-trivial, non-whole-line substrings: %+v", n.Keywords)
	}
	if len(n.KeywordsSec) != 1 || n.KeywordsSec[0] != "never" {
		t.Fatalf("secondary keywords must be real substrings of the secondary line: %+v", n.KeywordsSec)
	}
	if got[1].Type != "dialogue" || len(got[1].Keywords) != 0 {
		t.Fatalf("unknown type must fall back and trivial keyword be dropped: %+v", got[1])
	}
}

func TestDirectorReplyParsingAndMoodDefaults(t *testing.T) {
	lines := []fxAILine{
		{Pri: "冲啊！", StartMs: 0, EndMs: 1500},
		{Pri: "安静一点", StartMs: 2000, EndMs: 4000},
		{Pri: "第三句", StartMs: 5000, EndMs: 7000},
	}
	reply := "好的：\n```json\n{\"mood\":\"comedy\",\"cues\":[{\"i\":1,\"type\":\"dialogue\",\"tone\":\"excited\",\"keywords\":[\"冲啊\"],\"emphasis\":2," +
		"\"fx\":{\"enter\":\"bounce\",\"enterMs\":240,\"accent\":\"shake\",\"scale\":999,\"rotate\":30,\"color\":\"#ffe066\",\"perChar\":\"rainbow\"}}," +
		"{\"i\":2,\"tone\":\"whisper\"}]}\n```"
	mood, items, _, err := parseFxReply(reply, false)
	if err != nil || mood != "comedy" || len(items) != 2 {
		t.Fatalf("parse failed: mood=%q items=%+v err=%v", mood, items, err)
	}
	notes := sanitizeBatchNotes(items, lines, fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleVariety), mood)
	if len(notes) != 3 {
		t.Fatalf("expected listed + mood-filled notes, got %+v", notes)
	}
	d := notes[0].Dir
	if d == nil || d.Enter != "bounce" || d.Accent != "shake" || d.Scale != 170 || d.Rotate != 12 || d.Color != "#FFE066" || d.PerChar != "rainbow" {
		t.Fatalf("directive must be clamped: %+v", d)
	}
	if notes[1].Dir != nil || notes[1].Tone != "whisper" || notes[1].Mood != "comedy" {
		t.Fatalf("listed cue without fx keeps its tone and carries the mood: %+v", notes[1])
	}
	if notes[2].Index != 2 || notes[2].Dir != nil || notes[2].Mood != "comedy" {
		t.Fatalf("unlisted cue should only carry the mood (calm fade): %+v", notes[2])
	}

	// Cinematic director strips loud effects even if the model asks for them.
	cine := sanitizeBatchNotes(items, lines, fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleCinematic), mood)
	if c := cine[0].Dir; c.Enter != "fade" || c.Accent != "" || c.Rotate != 0 || c.PerChar != "" {
		t.Fatalf("cinematic must downgrade: %+v", c)
	}
}

func TestRawReplyParsingValidatesTags(t *testing.T) {
	lines := []fxAILine{
		{Pri: "爆炸了", StartMs: 0, EndMs: 2000},
		{Pri: "画个圈", StartMs: 3000, EndMs: 5000},
	}
	// The model forgot to escape backslashes (\f and \t would be JSON escapes): must still parse.
	reply := `{"cues":[{"i":1,"tone":"shout","tags":"\fad(80,80)\t(0,150,\fscx140\fscy140)\t(150,300,\fscx100\fscy100)"},` +
		`{"i":2,"tags":"\\p1 m 0 0 l 100 100"}]}`
	_, items, _, err := parseFxReply(reply, true)
	if err != nil || len(items) != 2 {
		t.Fatalf("raw parse failed: %+v %v", items, err)
	}
	notes := sanitizeBatchNotes(items, lines, fxTestCfg(subtitle.FxAIRaw, ""), "")
	if notes[0].Raw != `{\fad(80,80)\t(0,150,\fscx140\fscy140)\t(150,300,\fscx100\fscy100)}` {
		t.Fatalf("valid raw tags expected, got %q (err %q)", notes[0].Raw, notes[0].RawErr)
	}
	if notes[1].Raw != "" || notes[1].RawErr == "" {
		t.Fatalf("drawing tags must be rejected: %+v", notes[1])
	}
	stats := fxNoteStats(map[int]subtitle.FxNote{0: notes[0], 1: notes[1]}, fxTestCfg(subtitle.FxAIRaw, ""))
	if !strings.Contains(stats, "1 句采用 AI 原始 ASS") || !strings.Contains(stats, "1 句校验未通过") {
		t.Fatalf("stats wrong: %s", stats)
	}
}

func TestAIConfigForFx(t *testing.T) {
	c := AIConfig{BaseURL: "http://x", Model: "cheap"}
	if got := c.forFx().Model; got != "cheap" {
		t.Fatalf("empty fxModel should reuse model, got %q", got)
	}
	c.FxModel = "smart"
	if got := c.forFx().Model; got != "smart" {
		t.Fatalf("fxModel not applied, got %q", got)
	}
	if c.Model != "cheap" {
		t.Fatalf("forFx must not mutate the translation model")
	}
	c.Concurrency, c.FxConcurrency = 2, 6
	if got := c.forFx().Concurrency; got != 6 {
		t.Fatalf("fxConcurrency not applied, got %d", got)
	}
}

func TestThinkingOffFieldsPerVendor(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":                          `{"thinking":{"type":"disabled"}}`,
		"https://open.bigmodel.cn/api/paas/v4":              `{"thinking":{"type":"disabled"}}`,
		"https://dashscope.aliyuncs.com/compatible-mode/v1": `{"enable_thinking":false}`,
		"http://nas:11434/v1":                               `{"reasoning_effort":"none"}`,
	}
	for url, want := range cases {
		got, _ := json.Marshal(thinkingOffFields(url))
		if string(got) != want {
			t.Errorf("%s: got %s want %s", url, got, want)
		}
	}
}

// An endpoint that rejects the optional fields is retried once without them and then remembered as plain.
func TestChatWithFallsBackWhenOptionalFieldsRejected(t *testing.T) {
	var calls, rejected int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "response_format") || strings.Contains(string(body), "enable_thinking") {
			atomic.AddInt32(&rejected, 1)
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error":{"message":"Unsupported parameter"}}`))
			return
		}
		_, _ = rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{}"}}]}`))
	}))
	defer srv.Close()
	cfg := AIConfig{BaseURL: srv.URL, Model: "strict-model"}
	for i := 0; i < 3; i++ {
		if _, err := chatWith(context.Background(), cfg, "s", "u", chatOpts{JSON: true, MaxTokens: 100}); err != nil {
			t.Fatalf("call %d failed: %v", i, err)
		}
	}
	if calls != 4 || rejected != 1 {
		t.Fatalf("expected one rejected try then plain requests, got calls=%d rejected=%d", calls, rejected)
	}
}

func TestChatWithKeepsRealErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusUnauthorized)
		_, _ = rw.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()
	_, err := chatWith(context.Background(), AIConfig{BaseURL: srv.URL, Model: "m", APIKey: "k"}, "s", "u", chatOpts{JSON: true})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("auth errors must surface unchanged, got %v", err)
	}
}

func TestParseFxReplyIsLenientPerEntry(t *testing.T) {
	lines := []fxAILine{
		{Pri: "欢迎所有朋友", Sec: "Should I stay or should I go", StartMs: 0, EndMs: 3000},
		{Pri: "我们中大奖了", StartMs: 4000, EndMs: 6000},
		{Pri: "第三句", StartMs: 7000, EndMs: 9000},
	}
	// kw2 as a plain string, i / emphasis / kwScale as strings, bold as "true", one broken entry.
	reply := `{"mood":"Comedy","cues":[{"i":1,"type":"song","keywords":["欢迎"],"kw2":"Should I stay"},` +
		`{"i":"2","emphasis":"2","keywords":"中大奖","fx":{"enter":"bounce","kwColor":"#ffe066","kwScale":"150%","bold":"true","glow":1,"exitMs":"200ms","exit":"zoom"}},` +
		`{"i":3,"keywords":{"oops":1}},"garbage",{"type":"title"}]}`
	mood, items, skipped, err := parseFxReply(reply, false)
	if err != nil || mood != "comedy" {
		t.Fatalf("mood=%q err=%v", mood, err)
	}
	if len(items) != 3 || skipped != 2 {
		t.Fatalf("items=%d skipped=%d: %+v", len(items), skipped, items)
	}
	notes := sanitizeBatchNotes(items, lines, fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleVariety), mood)
	if len(notes[0].KeywordsSec) != 1 || notes[0].KeywordsSec[0] != "Should I stay" {
		t.Fatalf("string kw2 should be accepted: %+v", notes[0])
	}
	d := notes[1].Dir
	if notes[1].Emphasis != 2 || len(notes[1].Keywords) != 1 || d == nil || d.KwColor != "#FFE066" || d.KwScale != 150 || !d.Bold || !d.Glow || d.Exit != "zoom" || d.ExitMs != 200 {
		t.Fatalf("lenient fx decoding failed: %+v / %+v", notes[1], d)
	}
	if notes[2].Index != 2 || len(notes[2].Keywords) != 0 {
		t.Fatalf("bad keyword type should only drop that field: %+v", notes[2])
	}
}

func TestFxOverviewRenderAndBatchKey(t *testing.T) {
	o, err := parseFxOverview("```json\n{\"genre\":\"科幻惊悚\",\"tone\":\"压抑中带温情\",\"scenes\":[{\"from\":\"00:00\",\"to\":\"03:50\",\"mood\":\"Suspense\",\"summary\":\"威尔被困\"},{\"from\":\"03:50\",\"to\":\"10:00\",\"mood\":\"weird\",\"summary\":\"早餐闹剧\"}],\"direction\":\"前段冷色克制\"}\n```")
	if err != nil {
		t.Fatal(err)
	}
	text := o.render()
	for _, want := range []string{"剧集概览", "科幻惊悚", "00:00–03:50 suspense：威尔被困", "03:50–10:00 ?：早餐闹剧", "特效方向：前段冷色克制"} {
		if !strings.Contains(text, want) {
			t.Fatalf("overview missing %q:\n%s", want, text)
		}
	}
	if _, err := parseFxOverview(`{"genre":""}`); err == nil {
		t.Fatal("empty overview must be rejected")
	}
	cfg := fxTestCfg(subtitle.FxAIDirector, subtitle.FxStyleAuto)
	if fxBatchKey(cfg, "m", text+"body") == fxBatchKey(cfg, "m", "body") {
		t.Fatal("batch cache key must depend on the overview")
	}
	if fxNeedsOverview([][2]int{{0, 40}}) || !fxNeedsOverview([][2]int{{0, 40}, {40, 80}}) {
		t.Fatal("overview only for multi-batch episodes")
	}
	long := make([]fxAILine, 3000)
	for i := range long {
		long[i] = fxAILine{Pri: strings.Repeat("台词", 30), StartMs: int64(i) * 1000}
	}
	if n := utf8.RuneCountInString(fxOverviewInput(long)); n > fxOverviewMaxInput+2000 {
		t.Fatalf("overview input not bounded: %d runes", n)
	}
}

// LM Studio rejects response_format json_object but still accepts enable_thinking.
func TestChatWithDropsOnlyRejectedJSONMode(t *testing.T) {
	var calls, rejected, keptThinking int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		body, _ := io.ReadAll(r.Body)
		text := string(body)
		if strings.Contains(text, `"response_format"`) {
			atomic.AddInt32(&rejected, 1)
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error":"'response_format.type' must be 'json_schema' or 'text'"}`))
			return
		}
		if strings.Contains(text, `"enable_thinking":false`) {
			atomic.AddInt32(&keptThinking, 1)
		}
		_, _ = rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{}"}}]}`))
	}))
	defer srv.Close()
	cfg := AIConfig{BaseURL: srv.URL, Model: "lmstudio-model"}
	for i := 0; i < 3; i++ {
		if _, err := chatWith(context.Background(), cfg, "s", "u", chatOpts{JSON: true, MaxTokens: 100}); err != nil {
			t.Fatalf("call %d failed: %v", i, err)
		}
	}
	if calls != 4 || rejected != 1 || keptThinking != 3 {
		t.Fatalf("calls=%d rejected=%d keptThinking=%d", calls, rejected, keptThinking)
	}
}

func TestChatWithProbesRejectedJSONOnce(t *testing.T) {
	var rejected int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"response_format"`) {
			atomic.AddInt32(&rejected, 1)
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error":"'response_format.type' must be 'json_schema' or 'text'"}`))
			return
		}
		_, _ = rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{}"}}]}`))
	}))
	defer srv.Close()
	cfg := AIConfig{BaseURL: srv.URL, Model: "lmstudio-concurrent"}
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := chatWith(context.Background(), cfg, "s", "u", chatOpts{JSON: true, MaxTokens: 40})
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	if rejected != 1 {
		t.Fatalf("rejected probes = %d, want 1", rejected)
	}
}
