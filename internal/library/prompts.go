package library

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"dualsub/internal/subtitle"
)

// Prompt ids stored in settings. Absent ids use the built-in default.
const (
	PromptTranslate        = "translate"
	PromptGlossary         = "glossary"
	PromptFxOverview       = "fxOverview"
	PromptFxAssist         = "fxAssist"
	PromptFxDirector       = "fxDirector"
	PromptFxStyleAuto      = "fxStyleAuto"
	PromptFxStyleVariety   = "fxStyleVariety"
	PromptFxStyleCinematic = "fxStyleCinematic"
	PromptFxRaw            = "fxRaw"
)

const promptMaxRunes = 20000

// PromptView is one editable prompt for the settings page.
type PromptView struct {
	ID      string `json:"id"`
	Group   string `json:"group"`
	Label   string `json:"label"`
	Desc    string `json:"desc"`
	Value   string `json:"value"`
	Default string `json:"default"`
	Fixed   string `json:"fixed,omitempty"`
	Custom  bool   `json:"custom"`
}

type promptDef struct {
	id, group, label, desc, def, fixed string
}

const translateDefault = `你是资深影视字幕译者。把用户提供的编号字幕逐条翻译成%s。
要求：
1. 口语化、简洁，符合字幕阅读习惯，不要添加解释；
2. 人名、地名、组织名等必须遵循术语表；
3. 编号一一对应，不得合并、拆分或遗漏，原文为空就输出空字符串；
4. 只输出一个 JSON 对象，键为编号字符串、值为译文，例如 {"1":"……","2":"……"}，不要输出任何其他内容。`

const glossaryDefault = `你是影视字幕术语整理助手。从给出的字幕中找出需要统一译法的专有名词（人名、地名、组织、特殊名词），最多 40 个。
只输出 JSON 数组，例如 [{"src":"Hopper","dst":"霍珀"}]。src 为原文写法，dst 为%s译名。不要输出其他内容。`

const fxOverviewDefault = `你是剧集剪辑师。阅读一整集按时间排列的台词（可能经过抽样），输出这一集的结构概览，供后续的字幕特效导演参考。

要求：
- 先判断类型和整体基调，再按剧情把全集切成若干场景。
- 每个场景写清发生了什么、情绪如何，方便后面决定字幕特效的力度。
- 场景按剧情疏密切分，不要碎成一句一段。
- 最后给特效导演一两句整体建议：哪里该克制、哪里可以放开。`

const fxStyleAutoDefault = `导演风格：根据作品类型和剧集概览自行判断——剧情 / 悬疑 / 文艺片克制（fade、blur、rise，少量强调），喜剧 / 综艺 / 动画活泼（bounce、pop、jelly、彩虹字、花字描边）。有 fx 的条目占 25%–50%。`

const fxStyleVarietyDefault = `导演风格：综艺花字。大胆使用 bounce / pop / slide-left / slide-right / zoom-out / spin-in 入场，shake / pulse / flash / jelly 强调，rainbow 彩虹字，亮色字配撞色粗描边，关键词用 kwColor 撞色、kwScale 放大，名场面可 glow；轻微倾斜 rotate ±3–8；笑点、惊讶、吐槽、尖叫、高能时刻重点处理，可配合 position:"top" 做弹幕式花字。有 fx 的条目可占 45%–70%，但相邻几句不要重复同一种组合，普通铺垫句保持简洁。`

const fxStyleCinematicDefault = `导演风格：克制电影感。少用夸张动效，优先 fade / rise / blur / typewriter 入场和 fade 出场；不要旋转、彩虹字、抖动、果冻回弹、放大或缩小出场、发光；scale 保持 85–115；颜色只做细微区分（例如回忆偏暖、紧张偏冷）。有 fx 的条目占 15%–30%。`

var promptCatalog = []promptDef{
	{PromptTranslate, "翻译", "字幕翻译", "把编号字幕译成目标语言。文中的 %s 会替换成目标语言名称（如「简体中文」）。", translateDefault, ""},
	{PromptGlossary, "翻译", "术语提取", "从字幕里找出需要统一译法的专有名词。文中的 %s 会替换成目标语言名称。", glossaryDefault, ""},
	{PromptFxOverview, "特效字幕", "剧集概览", "一集要分多批时，先让模型读完全集并写出分场景概览。每批标注都会带上这份概览。", fxOverviewDefault, fxOverviewFixed},
	{PromptFxAssist, "特效字幕", "辅助标注", "只判断类型、语气和关键词，动效由预设映射。适合想保留预设风格、只让 AI 挑重点句的时候。", fxAssistDefault, fxAssistFixed},
	{PromptFxDirector, "特效字幕", "AI 导演", "模型为选中的句子设计动效参数。下面会再拼上当前导演风格，以及程序固定的参数白名单。", fxDirectorDefault, fxDirectorFixed},
	{PromptFxStyleAuto, "特效字幕", "导演风格 · 自动", "导演模式选「自动」时，追加在 AI 导演提示词后面。", fxStyleAutoDefault, ""},
	{PromptFxStyleVariety, "特效字幕", "导演风格 · 综艺", "导演模式选「综艺花字」时追加。", fxStyleVarietyDefault, ""},
	{PromptFxStyleCinematic, "特效字幕", "导演风格 · 电影感", "导演模式选「电影感」时追加。程序仍会按电影感规则收紧参数。", fxStyleCinematicDefault, ""},
	{PromptFxRaw, "特效字幕", "直写 ASS（实验）", "模型直接写 ASS 标签。允许的标签和校验规则由程序固定追加，改这段不会放开那些限制。", fxRawDefault, fxRawFixed},
}

func promptByID(id string) (promptDef, bool) {
	for _, p := range promptCatalog {
		if p.id == id {
			return p, true
		}
	}
	return promptDef{}, false
}

func promptFixed(id string) string {
	p, ok := promptByID(id)
	if !ok {
		return ""
	}
	return p.fixed
}

func promptDefault(id string) string {
	p, ok := promptByID(id)
	if !ok {
		return ""
	}
	return p.def
}

// cleanPrompts keeps only known, non-empty custom texts that differ from the default.
func cleanPrompts(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := map[string]string{}
	for id, text := range in {
		def, ok := promptByID(id)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" || text == strings.TrimSpace(def.def) {
			continue
		}
		if utf8.RuneCountInString(text) > promptMaxRunes {
			text = string([]rune(text)[:promptMaxRunes])
		}
		out[id] = text
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (c AIConfig) promptText(id string) string {
	if c.Prompts != nil {
		if text := strings.TrimSpace(c.Prompts[id]); text != "" {
			return text
		}
	}
	return promptDefault(id)
}

// promptTag is empty for the built-in default, so old caches still hit. A custom prompt
// gets a short hash so changing it misses the previous AI results.
func (c AIConfig) promptTag(ids ...string) string {
	custom := false
	var b strings.Builder
	for _, id := range ids {
		text := c.promptText(id)
		if text != promptDefault(id) {
			custom = true
		}
		b.WriteString(id)
		b.WriteByte(0)
		b.WriteString(text)
		b.WriteByte(0)
	}
	if !custom {
		return ""
	}
	sum := sha1.Sum([]byte(b.String()))
	return "\x00p:" + hex.EncodeToString(sum[:8])
}

// systemPrompt returns the editable text, then any extra blocks (such as a director style),
// then the fixed format the parser depends on. lang replaces %s when the prompt asks for it.
func (c AIConfig) systemPrompt(id, lang string, extra ...string) string {
	text := c.promptText(id)
	if lang != "" {
		if strings.Contains(text, "%s") {
			text = strings.ReplaceAll(text, "%s", lang)
		} else {
			text += "\n目标语言：" + lang
		}
	}
	parts := []string{strings.TrimSpace(text)}
	for _, e := range extra {
		if s := strings.TrimSpace(e); s != "" {
			parts = append(parts, s)
		}
	}
	if fixed := strings.TrimSpace(promptFixed(id)); fixed != "" {
		parts = append(parts, fixed)
	}
	return strings.Join(parts, "\n\n")
}

func fxStylePromptID(style string) string {
	switch style {
	case subtitle.FxStyleCinematic:
		return PromptFxStyleCinematic
	case subtitle.FxStyleVariety:
		return PromptFxStyleVariety
	default:
		return PromptFxStyleAuto
	}
}

func (c AIConfig) fxPromptIDs(cfg subtitle.FxConfig) []string {
	cfg = cfg.Normalize()
	switch cfg.AIMode {
	case subtitle.FxAIAssist:
		return []string{PromptFxAssist}
	case subtitle.FxAIRaw:
		return []string{PromptFxRaw}
	default:
		return []string{PromptFxDirector, fxStylePromptID(cfg.AIStyle)}
	}
}

// fxCacheModel folds a custom FX prompt into the cache identity. Default prompts leave the model unchanged.
func (c AIConfig) fxCacheModel(cfg subtitle.FxConfig) string {
	return c.Model + c.promptTag(c.fxPromptIDs(cfg)...)
}

func (c AIConfig) fxOverviewCacheModel() string {
	return c.Model + c.promptTag(PromptFxOverview)
}

func (l *Library) Prompts() []PromptView {
	ai := l.Settings().AI
	out := make([]PromptView, 0, len(promptCatalog))
	for _, p := range promptCatalog {
		text := ai.promptText(p.id)
		out = append(out, PromptView{
			ID: p.id, Group: p.group, Label: p.label, Desc: p.desc,
			Value: text, Default: p.def, Fixed: p.fixed,
			Custom: text != p.def,
		})
	}
	return out
}

// SavePrompts replaces the custom prompt set. A missing id, an empty text, or a text equal
// to the default all mean "use the default".
func (l *Library) SavePrompts(in map[string]string) ([]PromptView, error) {
	for id, text := range in {
		if _, ok := promptByID(id); !ok {
			return nil, fmt.Errorf("未知的提示词：%s", id)
		}
		if utf8.RuneCountInString(strings.TrimSpace(text)) > promptMaxRunes {
			return nil, fmt.Errorf("提示词太长，最多 %d 字", promptMaxRunes)
		}
	}
	st := l.Settings()
	cleaned := cleanPrompts(in)
	if cleaned == nil {
		cleaned = map[string]string{} // empty map means "clear", distinct from the settings form omitting the field
	}
	st.AI.Prompts = cleaned
	if _, err := l.SaveSettings(st); err != nil {
		return nil, err
	}
	return l.Prompts(), nil
}
