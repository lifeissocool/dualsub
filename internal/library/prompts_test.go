package library

import (
	"path/filepath"
	"strings"
	"testing"

	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

func TestSystemPromptKeepsFixedFormatAndSubstitutesLanguage(t *testing.T) {
	var ai AIConfig
	got := ai.systemPrompt(PromptTranslate, "简体中文")
	if !strings.Contains(got, "翻译成简体中文") || strings.Contains(got, "%s") {
		t.Fatalf("language placeholder not applied:\n%s", got)
	}
	ai.Prompts = map[string]string{PromptTranslate: "请译成%s，语气随意。"}
	got = ai.systemPrompt(PromptTranslate, "英语")
	if got != "请译成英语，语气随意。" {
		t.Fatalf("custom translate prompt: %q", got)
	}
	ai.Prompts[PromptTranslate] = "只输出译文。"
	got = ai.systemPrompt(PromptTranslate, "日语")
	if !strings.Contains(got, "目标语言：日语") {
		t.Fatalf("missing language when custom prompt dropped %%s: %q", got)
	}

	dir := ai.systemPrompt(PromptFxDirector, "", ai.promptText(PromptFxStyleVariety))
	if !strings.Contains(dir, fxDirectorDefault) || !strings.Contains(dir, "综艺花字") || !strings.Contains(dir, "fx 白名单") {
		t.Fatalf("director prompt lost style or whitelist:\n%s", dir)
	}
	ai.Prompts = map[string]string{PromptFxDirector: "你是我的导演。"}
	dir = ai.systemPrompt(PromptFxDirector, "", "风格自定义")
	if !strings.HasPrefix(dir, "你是我的导演。") || !strings.Contains(dir, "风格自定义") || !strings.Contains(dir, "fx 白名单") {
		t.Fatalf("custom director prompt must still append style and whitelist:\n%s", dir)
	}
	if strings.Contains(dir, fxDirectorDefault) {
		t.Fatal("custom director text should replace the default")
	}
}

func TestPromptTagOnlyChangesForCustomText(t *testing.T) {
	var ai AIConfig
	if ai.promptTag(PromptFxAssist) != "" {
		t.Fatal("default prompt must not change the cache key")
	}
	ai.Prompts = map[string]string{PromptFxAssist: fxAssistDefault}
	if ai.promptTag(PromptFxAssist) != "" {
		t.Fatal("saving the default text is not a custom prompt")
	}
	ai.Prompts[PromptFxAssist] = "只标注笑点。"
	if ai.promptTag(PromptFxAssist) == "" {
		t.Fatal("custom prompt must change the cache key")
	}
	cfg := fxTestCfg(subtitle.FxAIAssist, "")
	if ai.fxCacheModel(cfg) == ai.Model {
		t.Fatal("custom assist prompt must miss the default cache")
	}
	if ai.fxOverviewCacheModel() != ai.Model {
		t.Fatal("overview cache should ignore an unrelated custom prompt")
	}
}

func TestSavePromptsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DUALSUB_LIBRARY", filepath.Join(dir, "lib"))
	l, err := Open(filepath.Join(dir, "cfg"), []string{dir}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	if _, err := l.SavePrompts(map[string]string{PromptFxDirector: "自定义导演", "nope": "x"}); err == nil {
		t.Fatal("unknown prompt id must be rejected")
	}
	list, err := l.SavePrompts(map[string]string{
		PromptFxDirector: "自定义导演",
		PromptTranslate:  translateDefault,
	})
	if err != nil {
		t.Fatal(err)
	}
	var director, translate PromptView
	for _, p := range list {
		switch p.ID {
		case PromptFxDirector:
			director = p
		case PromptTranslate:
			translate = p
		}
	}
	if !director.Custom || director.Value != "自定义导演" || !strings.Contains(director.Fixed, "fx 白名单") {
		t.Fatalf("saved prompt: %+v", director)
	}
	if translate.Custom {
		t.Fatal("text equal to the default must not be stored as custom")
	}
	if l.PublicSettings().AI.Prompts != nil {
		t.Fatal("public settings must not echo prompts")
	}

	st := l.Settings()
	st.AI.Model = "kept-model"
	st.AI.Prompts = nil
	if _, err := l.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if got := l.Settings().AI.promptText(PromptFxDirector); got != "自定义导演" {
		t.Fatalf("settings save wiped prompts: %q", got)
	}

	if _, err := l.SavePrompts(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if l.Settings().AI.Prompts != nil {
		t.Fatal("reset should drop stored prompts")
	}
}
