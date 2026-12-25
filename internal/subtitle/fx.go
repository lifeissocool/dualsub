package subtitle

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	FxPresetSchema        = "dualsub-fx-preset"
	FxPresetSchemaVersion = 1
)

// CommonFxFont describes a selectable common font in the UI.
type CommonFxFont struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// CommonFxFonts lists common fonts pre-installed on most players/systems.
var CommonFxFonts = []CommonFxFont{
	{Value: "Source Han Sans SC", Label: "思源黑体 (Source Han Sans SC)"},
	{Value: "Microsoft YaHei", Label: "微软雅黑 (Microsoft YaHei)"},
	{Value: "PingFang SC", Label: "苹方 (PingFang SC)"},
	{Value: "Arial", Label: "Arial"},
}

func IsCommonFxFont(font string) bool {
	font = strings.TrimSpace(font)
	for _, f := range CommonFxFonts {
		if strings.EqualFold(f.Value, font) {
			return true
		}
	}
	return false
}

type FxBase struct {
	Font           string  `json:"font"`
	FontSize       int     `json:"fontSize"`
	PrimaryColor   string  `json:"primaryColor"`
	SecondaryColor string  `json:"secondaryColor"`
	PrimaryBold    bool    `json:"primaryBold"`
	SecondaryBold  bool    `json:"secondaryBold"`
	Order          string  `json:"order"`
	OutlineColor   string  `json:"outlineColor"`
	Outline        float64 `json:"outline"`
	Shadow         float64 `json:"shadow"`
	BackBox        bool    `json:"backBox"`
	BackOpacity    int     `json:"backOpacity"`
	Position       string  `json:"position"` // bottom / top / center
	MarginV        int     `json:"marginV"`
}

type FxAnim struct {
	Type string `json:"type"` // enter: none/fade/rise/pop/blur/typewriter; exit: none/fade
	Ms   int    `json:"ms"`
}

type FxPerChar struct {
	Type           string `json:"type"`   // none / karaoke / highlight
	Target         string `json:"target"` // primary / song / both
	HighlightColor string `json:"highlightColor"`
}

type FxEmphasis struct {
	Enabled      bool     `json:"enabled"`
	KeywordColor string   `json:"keywordColor"`
	KeywordScale int      `json:"keywordScale"`
	KeywordBold  bool     `json:"keywordBold"`
	ToneStyle    bool     `json:"toneStyle"`
	Keywords     []string `json:"keywords,omitempty"`
}

type FxConfig struct {
	Base         FxBase     `json:"base"`
	Enter        FxAnim     `json:"enter"`
	Exit         FxAnim     `json:"exit"`
	PerChar      FxPerChar  `json:"perChar"`
	Emphasis     FxEmphasis `json:"emphasis"`
	SpecialRules bool       `json:"specialRules"`
	// Accent is a mid-cue action (shake / pulse / flash) played on loud or strongly emphasised lines.
	Accent string `json:"accent"`
	UseAI  bool   `json:"useAI"`
	// AIMode: assist (classify only) / director (AI picks whitelisted effect parameters) / raw (experimental ASS).
	AIMode string `json:"aiMode"`
	// AIStyle constrains the director: auto / cinematic / variety.
	AIStyle string `json:"aiStyle"`
}

// FxNote is the structured annotation produced by AI (or rules) for one cue (0-indexed).
type FxNote struct {
	Index    int      `json:"i"`
	Type     string   `json:"type,omitempty"`     // dialogue / song / narration / thought / sfx / title
	Tone     string   `json:"tone,omitempty"`     // normal / shout / whisper / excited / sad
	Keywords []string `json:"keywords,omitempty"` // substrings of the primary line
	// KeywordsSec are substrings of the secondary (translation) line; only meaningful for bilingual cues.
	KeywordsSec []string `json:"kw2,omitempty"`
	Emphasis    int      `json:"emphasis,omitempty"` // 0..2
	// Dir is the AI director's effect plan for this cue (director mode).
	Dir *FxDirective `json:"dir,omitempty"`
	// Raw is a validated AI-written ASS override block (experimental mode); RawErr records why one was rejected.
	Raw    string `json:"raw,omitempty"`
	RawErr string `json:"rawErr,omitempty"`
	// Mood is the batch atmosphere the AI reported; plain cues use it to pick their fade length.
	Mood string `json:"mood,omitempty"`
}

type FxPreset struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Config        FxConfig `json:"config"`
	Source        string   `json:"source"` // builtin / user / file
	CustomFont    bool     `json:"customFont,omitempty"`
	SchemaVersion int      `json:"schemaVersion,omitempty"`
	CreatedAt     int64    `json:"createdAt,omitempty"`
}

type FxPresetPack struct {
	Schema  string         `json:"schema"`
	Version int            `json:"version"`
	Presets []FxPresetItem `json:"presets"`
}

type FxPresetItem struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Config      json.RawMessage `json:"config"`
}

// FxPreviewCue carries structured data for the browser CSS approximation preview.
type FxPreviewCue struct {
	StartMs   int64    `json:"startMs"`
	EndMs     int64    `json:"endMs"`
	Primary   string   `json:"primary"`
	Secondary string   `json:"secondary,omitempty"`
	LineType  string   `json:"lineType"`
	Tone      string   `json:"tone"`
	Keywords  []string `json:"keywords,omitempty"`
	// KeywordsSec highlights words inside the secondary (translation) line.
	KeywordsSec []string `json:"keywordsSec,omitempty"`
	Emphasis    int      `json:"emphasis,omitempty"`
	Enter       string   `json:"enter"`
	EnterMs     int      `json:"enterMs"`
	Exit        string   `json:"exit"`
	ExitMs      int      `json:"exitMs"`
	PerChar     string   `json:"perChar"`
	PerCharSec  string   `json:"perCharSec,omitempty"`
	// Index is the cue's position in the source subtitle (used to map AI notes onto preview snippets).
	Index        int     `json:"index"`
	Accent       string  `json:"accent,omitempty"`
	Scale        int     `json:"scale,omitempty"`
	Bold         bool    `json:"bold,omitempty"`
	Color        string  `json:"color,omitempty"`
	OutlineColor string  `json:"outlineColor,omitempty"`
	Outline      float64 `json:"outline,omitempty"`
	Position     string  `json:"position,omitempty"`
	Rotate       int     `json:"rotate,omitempty"`
	Directed     bool    `json:"directed,omitempty"`
	Raw          bool    `json:"raw,omitempty"`
	KwColor      string  `json:"kwColor,omitempty"`
	KwScale      int     `json:"kwScale,omitempty"`
	Glow         bool    `json:"glow,omitempty"`
	Calm         bool    `json:"calm,omitempty"`
}

func DefaultFxConfig(base Style) FxConfig {
	base = base.Normalize()
	outline := 2.0
	if !base.Outline {
		outline = 0
	}
	fontSize := base.FontSize
	if fontSize < 22 {
		fontSize = 26
	}
	return FxConfig{
		Base: FxBase{
			Font:           "Source Han Sans SC",
			FontSize:       fontSize,
			PrimaryColor:   base.PrimaryColor,
			SecondaryColor: base.SecondaryColor,
			PrimaryBold:    base.PrimaryBold,
			SecondaryBold:  base.SecondaryBold,
			Order:          base.Order,
			OutlineColor:   "#000000",
			Outline:        outline,
			Shadow:         1,
			BackBox:        false,
			BackOpacity:    55,
			Position:       "bottom",
			MarginV:        48,
		},
		Enter: FxAnim{Type: "fade", Ms: 150},
		Exit:  FxAnim{Type: "fade", Ms: 150},
		PerChar: FxPerChar{
			Type:           "none",
			Target:         "primary",
			HighlightColor: "#FFE08A",
		},
		Emphasis: FxEmphasis{
			Enabled:      false,
			KeywordColor: "#FFE08A",
			KeywordScale: 118,
			KeywordBold:  true,
			ToneStyle:    false,
		},
		SpecialRules: true,
		Accent:       "none",
		UseAI:        false,
		AIMode:       FxAIDirector,
		AIStyle:      FxStyleAuto,
	}
}

func BuiltinFxPresets(base Style) []FxPreset {
	mk := func(id, name, desc string, fn func(*FxConfig)) FxPreset {
		c := DefaultFxConfig(base)
		fn(&c)
		c, _ = c.NormalizeWithWarnings()
		return FxPreset{
			ID:            id,
			Name:          name,
			Description:   desc,
			Config:        c,
			Source:        "builtin",
			CustomFont:    !IsCommonFxFont(c.Base.Font),
			SchemaVersion: FxPresetSchemaVersion,
		}
	}
	return []FxPreset{
		mk("clean-fade", "简洁淡入", "基础样式 + 150ms 柔和淡入淡出，适合日常追剧", func(c *FxConfig) {
			c.Enter = FxAnim{Type: "fade", Ms: 150}
			c.Exit = FxAnim{Type: "fade", Ms: 150}
		}),
		mk("cinema", "电影感", "偏暖白色、略小字号、细描边与慢速淡入（300ms）", func(c *FxConfig) {
			c.Base.PrimaryColor = "#F5F2E8"
			c.Base.SecondaryColor = "#D8CFA8"
			c.Base.FontSize = 24
			c.Base.Outline = 1.5
			c.Base.Shadow = 1.5
			c.Base.MarginV = 54
			c.Enter = FxAnim{Type: "fade", Ms: 300}
			c.Exit = FxAnim{Type: "fade", Ms: 260}
		}),
		mk("variety-pop", "综艺花字", "粗描边、亮色加粗、弹跳入场，喊叫句抖动、关键词放大变色", func(c *FxConfig) {
			c.Base.FontSize = 32
			c.Base.PrimaryBold = true
			c.Base.Outline = 4
			c.Base.Shadow = 2
			c.Enter = FxAnim{Type: "bounce", Ms: 240}
			c.Exit = FxAnim{Type: "shrink", Ms: 120}
			c.Accent = "shake"
			c.Emphasis.Enabled = true
			c.Emphasis.KeywordColor = "#FF6B8B"
			c.Emphasis.KeywordScale = 122
			c.Emphasis.KeywordBold = true
			c.Emphasis.ToneStyle = true
		}),
		mk("karaoke-song", "卡拉 OK 歌词", "歌词行逐字填色高亮，普通对白保持柔和淡入", func(c *FxConfig) {
			c.Enter = FxAnim{Type: "fade", Ms: 150}
			c.Exit = FxAnim{Type: "fade", Ms: 150}
			c.PerChar = FxPerChar{Type: "karaoke", Target: "song", HighlightColor: "#66E3FF"}
			c.SpecialRules = true
		}),
		mk("typewriter", "打字机", "逐字显现入场，短句自动降级为整句淡入", func(c *FxConfig) {
			c.Enter = FxAnim{Type: "typewriter", Ms: 240}
			c.Exit = FxAnim{Type: "fade", Ms: 150}
		}),
		mk("ai-emotion", "情绪强调（AI）", "简洁淡入 + AI 识别语气、关键词与特殊行样式", func(c *FxConfig) {
			c.Enter = FxAnim{Type: "rise", Ms: 180}
			c.Exit = FxAnim{Type: "fade", Ms: 150}
			c.Emphasis.Enabled = true
			c.Emphasis.KeywordColor = "#FFE08A"
			c.Emphasis.KeywordScale = 118
			c.Emphasis.KeywordBold = true
			c.Emphasis.ToneStyle = true
			c.SpecialRules = true
			c.UseAI = true
			c.AIMode = FxAIAssist
		}),
		mk("variety-director", "综艺导演（AI）", "AI 逐句挑选弹跳 / 滑入 / 抖动 / 彩虹字 / 花字描边等综艺动效，节奏随剧情变化", func(c *FxConfig) {
			c.Base.FontSize = 30
			c.Base.PrimaryBold = true
			c.Base.Outline = 3.5
			c.Base.Shadow = 2
			c.Enter = FxAnim{Type: "pop", Ms: 180}
			c.Exit = FxAnim{Type: "fade", Ms: 120}
			c.Emphasis.Enabled = true
			c.Emphasis.KeywordColor = "#FF6B8B"
			c.Emphasis.KeywordScale = 122
			c.Emphasis.KeywordBold = true
			c.Emphasis.ToneStyle = true
			c.SpecialRules = true
			c.UseAI = true
			c.AIMode = FxAIDirector
			c.AIStyle = FxStyleVariety
		}),
	}
}

func cleanFontName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < 32 || r == 127 || r == '{' || r == '}' || r == ',' || r == ';' {
			continue
		}
		b.WriteRune(r)
		if utf8.RuneCountInString(b.String()) >= 64 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "Source Han Sans SC"
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (c FxConfig) Normalize() FxConfig {
	out, _ := c.NormalizeWithWarnings()
	return out
}

// NormalizeWithWarnings validates and clamps every parameter, downgrading unsupported values safely.
func (c FxConfig) NormalizeWithWarnings() (FxConfig, []string) {
	var warns []string
	d := DefaultFxConfig(DefaultStyle())

	c.Base.Font = cleanFontName(c.Base.Font)
	if c.Base.FontSize == 0 {
		c.Base.FontSize = d.Base.FontSize
	}
	if c.Base.FontSize < 12 || c.Base.FontSize > 96 {
		warns = append(warns, fmt.Sprintf("字号 %d 超出范围，已调整到 12–96", c.Base.FontSize))
		c.Base.FontSize = clampInt(c.Base.FontSize, 12, 96)
	}
	c.Base.PrimaryColor = normalizeColor(c.Base.PrimaryColor, d.Base.PrimaryColor)
	c.Base.SecondaryColor = normalizeColor(c.Base.SecondaryColor, d.Base.SecondaryColor)
	c.Base.OutlineColor = normalizeColor(c.Base.OutlineColor, d.Base.OutlineColor)
	if c.Base.Order != "secondary-first" {
		c.Base.Order = "primary-first"
	}
	c.Base.Outline = clampFloat(c.Base.Outline, 0, 8)
	c.Base.Shadow = clampFloat(c.Base.Shadow, 0, 6)
	if c.Base.BackOpacity <= 0 && c.Base.BackBox {
		c.Base.BackOpacity = 55
	}
	c.Base.BackOpacity = clampInt(c.Base.BackOpacity, 0, 95)
	switch strings.ToLower(strings.TrimSpace(c.Base.Position)) {
	case "top":
		c.Base.Position = "top"
	case "center":
		c.Base.Position = "center"
	case "", "bottom":
		c.Base.Position = "bottom"
	default:
		warns = append(warns, fmt.Sprintf("不支持的位置 %q，已改用底部", c.Base.Position))
		c.Base.Position = "bottom"
	}
	if c.Base.MarginV < 0 || c.Base.MarginV > 240 {
		c.Base.MarginV = clampInt(c.Base.MarginV, 0, 240)
	}
	if c.Base.MarginV == 0 && c.Base.Position != "center" {
		c.Base.MarginV = 48
	}

	enterType := strings.ToLower(strings.TrimSpace(c.Enter.Type))
	switch enterType {
	case "", "none":
		c.Enter.Type = "none"
	case "fade", "rise", "drop", "slide-left", "slide-right", "pop", "bounce", "zoom-out", "spin-in", "blur", "typewriter":
		c.Enter.Type = enterType
	default:
		warns = append(warns, fmt.Sprintf("不支持的入场动画 %q，已降级为 fade", c.Enter.Type))
		c.Enter.Type = "fade"
	}
	if c.Enter.Type != "none" && c.Enter.Ms <= 0 {
		c.Enter.Ms = 150
	}
	c.Enter.Ms = clampInt(c.Enter.Ms, 0, 2000)

	exitType := strings.ToLower(strings.TrimSpace(c.Exit.Type))
	switch exitType {
	case "", "none":
		c.Exit.Type = "none"
	case "fade", "shrink":
		c.Exit.Type = exitType
	default:
		warns = append(warns, fmt.Sprintf("不支持的出场动画 %q，已降级为 fade", c.Exit.Type))
		c.Exit.Type = "fade"
	}
	if c.Exit.Type != "none" && c.Exit.Ms <= 0 {
		c.Exit.Ms = 150
	}
	c.Exit.Ms = clampInt(c.Exit.Ms, 0, 2000)

	pcType := strings.ToLower(strings.TrimSpace(c.PerChar.Type))
	switch pcType {
	case "", "none":
		c.PerChar.Type = "none"
	case "karaoke", "highlight", "rainbow":
		c.PerChar.Type = pcType
	default:
		warns = append(warns, fmt.Sprintf("不支持的逐字效果 %q，已关闭", c.PerChar.Type))
		c.PerChar.Type = "none"
	}
	switch strings.ToLower(strings.TrimSpace(c.PerChar.Target)) {
	case "both", "song":
		c.PerChar.Target = strings.ToLower(strings.TrimSpace(c.PerChar.Target))
	default:
		c.PerChar.Target = "primary"
	}
	c.PerChar.HighlightColor = normalizeColor(c.PerChar.HighlightColor, "#FFE08A")

	c.Emphasis.KeywordColor = normalizeColor(c.Emphasis.KeywordColor, "#FFE08A")
	if c.Emphasis.KeywordScale == 0 {
		c.Emphasis.KeywordScale = 118
	}
	c.Emphasis.KeywordScale = clampInt(c.Emphasis.KeywordScale, 100, 160)
	var cleanKw []string
	seenKw := map[string]bool{}
	for _, kw := range c.Emphasis.Keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" || utf8.RuneCountInString(kw) > 24 || seenKw[kw] {
			continue
		}
		seenKw[kw] = true
		cleanKw = append(cleanKw, kw)
		if len(cleanKw) >= 40 {
			break
		}
	}
	c.Emphasis.Keywords = cleanKw

	accent := strings.ToLower(strings.TrimSpace(c.Accent))
	switch {
	case accent == "" || accent == "none":
		c.Accent = "none"
	case fxAccentTypes[accent]:
		c.Accent = accent
	default:
		warns = append(warns, fmt.Sprintf("不支持的强调动作 %q，已关闭", c.Accent))
		c.Accent = "none"
	}
	c.AIMode = normFxMode(c.AIMode)
	c.AIStyle = normFxStyle(c.AIStyle)
	return c, warns
}

var presetIDSanitize = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// ParseFxPresetPack validates a JSON preset pack and merges partial configs onto defaults.
func ParseFxPresetPack(raw []byte, base Style) ([]FxPreset, []string, error) {
	var pack FxPresetPack
	if err := json.Unmarshal(raw, &pack); err != nil {
		return nil, nil, fmt.Errorf("JSON 格式错误: %w", err)
	}
	if pack.Schema != FxPresetSchema {
		return nil, nil, fmt.Errorf("预设包标识不匹配（需要 schema=%q）", FxPresetSchema)
	}
	if pack.Version <= 0 || pack.Version > FxPresetSchemaVersion {
		return nil, nil, fmt.Errorf("预设包版本 v%d 不受支持，请升级程序（当前支持 v%d）", pack.Version, FxPresetSchemaVersion)
	}
	if len(pack.Presets) == 0 {
		return nil, nil, fmt.Errorf("预设包里没有预设")
	}
	var out []FxPreset
	var allWarns []string
	for idx, item := range pack.Presets {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			allWarns = append(allWarns, fmt.Sprintf("第 %d 项缺少名称，已跳过", idx+1))
			continue
		}
		cfg := DefaultFxConfig(base)
		if len(item.Config) > 0 {
			if err := json.Unmarshal(item.Config, &cfg); err != nil {
				allWarns = append(allWarns, fmt.Sprintf("预设「%s」配置解析失败: %v，已跳过", name, err))
				continue
			}
		}
		norm, warns := cfg.NormalizeWithWarnings()
		for _, w := range warns {
			allWarns = append(allWarns, fmt.Sprintf("预设「%s」：%s", name, w))
		}
		id := presetIDSanitize.ReplaceAllString(strings.TrimSpace(item.ID), "-")
		id = strings.Trim(id, "-_")
		if id == "" {
			id = fmt.Sprintf("preset-%d", idx+1)
		}
		if !IsCommonFxFont(norm.Base.Font) {
			allWarns = append(allWarns, fmt.Sprintf("预设「%s」使用了字体「%s」，需要播放设备安装该字体才能正确显示", name, norm.Base.Font))
		}
		out = append(out, FxPreset{
			ID:            id,
			Name:          name,
			Description:   strings.TrimSpace(item.Description),
			Config:        norm,
			Source:        "user",
			CustomFont:    !IsCommonFxFont(norm.Base.Font),
			SchemaVersion: pack.Version,
		})
	}
	if len(out) == 0 {
		return nil, allWarns, fmt.Errorf("预设包里没有可用的预设")
	}
	return out, allWarns, nil
}

func FormatFxPresetPack(presets []FxPreset) ([]byte, error) {
	items := make([]FxPresetItem, 0, len(presets))
	for _, p := range presets {
		rawCfg, err := json.Marshal(p.Config.Normalize())
		if err != nil {
			return nil, err
		}
		items = append(items, FxPresetItem{
			ID:          p.ID,
			Name:        p.Name,
			Description: p.Description,
			Config:      rawCfg,
		})
	}
	pack := FxPresetPack{
		Schema:  FxPresetSchema,
		Version: FxPresetSchemaVersion,
		Presets: items,
	}
	return json.MarshalIndent(pack, "", "  ")
}

// PrepareFxCues strips HTML/ASS markup from cues and splits bilingual two-line cues into PrimaryText/SecondaryText.
func PrepareFxCues(cues []Cue, bilingual bool) []Cue {
	out := make([]Cue, 0, len(cues))
	clean := func(s string) string {
		return NormalizeText(stripASS(s))
	}
	for _, c := range cues {
		p := clean(c.PrimaryText)
		s := clean(c.SecondaryText)
		t := clean(c.Text)
		if p == "" && s == "" && t != "" {
			lines := nonEmptyLines(t)
			if len(lines) == 2 && (bilingual || looksBilingualPair(lines[0], lines[1])) {
				p, s = lines[0], lines[1]
			} else if len(lines) >= 3 && bilingual {
				// Multi-line bilingual cue (e.g. two speakers, each with two languages): group lines by script.
				if gp, gs, ok := splitLinesByScript(lines); ok {
					p, s = gp, gs
				} else {
					p = strings.Join(lines, "\n")
				}
			} else {
				p = strings.Join(lines, "\n")
			}
		}
		if p == "" && s == "" {
			continue
		}
		out = append(out, Cue{
			StartMs:       c.StartMs,
			EndMs:         c.EndMs,
			Text:          t,
			PrimaryText:   p,
			SecondaryText: s,
		})
	}
	return out
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// splitLinesByScript groups lines into the script of the first line (primary) and the rest (secondary).
// It only succeeds when both groups are non-empty and the grouping is by CJK vs. non-CJK.
func splitLinesByScript(lines []string) (primary, secondary string, ok bool) {
	firstCJK := hasCJK(lines[0])
	var a, b []string
	for _, l := range lines {
		if hasCJK(l) == firstCJK {
			a = append(a, l)
		} else {
			b = append(b, l)
		}
	}
	if len(a) == 0 || len(b) == 0 {
		return "", "", false
	}
	return strings.Join(a, "\n"), strings.Join(b, "\n"), true
}

func looksBilingualPair(a, b string) bool {
	cjkA, latA := hasCJK(a), hasLatin(a)
	cjkB, latB := hasCJK(b), hasLatin(b)
	return (cjkA && !cjkB && latB) || (cjkB && !cjkA && latA)
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

func hasLatin(s string) bool {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Latin, r) {
			n++
			if n >= 2 {
				return true
			}
		}
	}
	return false
}

var sfxBracketRe = regexp.MustCompile(`^(\[[^\]]+\]|（[^）]+）|\([^\)]+\)|【[^】]+】)$`)

func classifyCueByRule(primary string) (lineType, tone string) {
	trim := strings.TrimSpace(primary)
	if trim == "" {
		return "dialogue", "normal"
	}
	if strings.ContainsAny(trim, "♪♫♬") {
		return "song", "normal"
	}
	if sfxBracketRe.MatchString(trim) {
		return "sfx", "normal"
	}
	if strings.HasPrefix(trim, "—") && strings.HasSuffix(trim, "—") {
		return "title", "normal"
	}
	// Tone heuristics when AI is off
	if strings.HasSuffix(trim, "!!") || strings.HasSuffix(trim, "！！") || strings.HasSuffix(trim, "!?") || strings.HasSuffix(trim, "！？") {
		return "dialogue", "shout"
	}
	if isAllCapsEnglish(trim) {
		return "dialogue", "shout"
	}
	return "dialogue", "normal"
}

func isAllCapsEnglish(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			if !unicode.IsUpper(r) {
				return false
			}
			letters++
		}
	}
	return letters >= 4
}

// fxResolved is the effective per-cue classification after merging rules, AI notes and manual keywords.
type fxResolved struct {
	LineType    string
	Tone        string
	Emphasis    int
	Keywords    []string // substrings of the primary line
	KeywordsSec []string // substrings of the secondary line
}

func collectKeywords(text string, candidates []string, out []string) []string {
	for _, kw := range candidates {
		if len(out) >= 2 {
			break
		}
		kw = strings.TrimSpace(kw)
		if kw != "" && strings.Contains(text, kw) {
			out = appendUniqueKw(out, kw)
		}
	}
	return out
}

func resolveNote(idx int, primary, secondary string, notes map[int]FxNote, cfg FxConfig) fxResolved {
	r := fxResolved{LineType: "dialogue", Tone: "normal"}
	if cfg.SpecialRules {
		r.LineType, r.Tone = classifyCueByRule(primary)
	}
	if n, ok := notes[idx]; ok {
		switch n.Type {
		case "dialogue", "song", "narration", "thought", "sfx", "title":
			if cfg.SpecialRules {
				r.LineType = n.Type
			}
		}
		switch n.Tone {
		case "normal", "shout", "whisper", "excited", "sad":
			r.Tone = n.Tone
		}
		r.Emphasis = clampInt(n.Emphasis, 0, 2)
		r.Keywords = collectKeywords(primary, n.Keywords, r.Keywords)
		r.KeywordsSec = collectKeywords(secondary, n.KeywordsSec, r.KeywordsSec)
	}
	if cfg.Emphasis.Enabled {
		// Manual keywords apply to whichever line (original or translation) contains them.
		r.Keywords = collectKeywords(primary, cfg.Emphasis.Keywords, r.Keywords)
		r.KeywordsSec = collectKeywords(secondary, cfg.Emphasis.Keywords, r.KeywordsSec)
	}
	return r
}

// toneScale is the line scale (percent) applied for an emotional tone when tone styling is on.
func toneScale(tone string) int {
	switch tone {
	case "shout":
		return 114
	case "excited":
		return 108
	case "whisper":
		return 88
	case "sad":
		return 96
	}
	return 100
}

// toneAnimation lets an emotional tone steer the entrance/exit animation (only when tone styling is on and the
// preset already animates). Calm tones become slower and softer; loud tones pop.
func toneAnimation(cfg FxConfig, lineType, tone, enterType string, enterMs int64, exitType string, exitMs int64) (string, int64, string, int64) {
	if !cfg.Emphasis.Enabled || !cfg.Emphasis.ToneStyle || tone == "normal" || tone == "" {
		return enterType, enterMs, exitType, exitMs
	}
	switch lineType {
	case "dialogue", "narration", "thought":
	default:
		return enterType, enterMs, exitType, exitMs
	}
	switch enterType {
	case "fade", "rise", "pop", "blur":
	default:
		return enterType, enterMs, exitType, exitMs
	}
	switch tone {
	case "shout":
		enterType, enterMs = "pop", clampInt64(enterMs, 160, 260)
	case "excited":
		enterType, enterMs = "pop", clampInt64(enterMs, 140, 220)
	case "whisper":
		enterType, enterMs = "blur", max64(enterMs*3/2, 320)
		if exitType == "fade" {
			exitMs = max64(exitMs, 260)
		}
	case "sad":
		enterType, enterMs = "fade", max64(enterMs*3/2, 380)
		if exitType == "fade" {
			exitMs = max64(exitMs, 380)
		}
	}
	return enterType, enterMs, exitType, exitMs
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func appendUniqueKw(list []string, kw string) []string {
	for _, x := range list {
		if x == kw {
			return list
		}
	}
	return append(list, kw)
}

func assEscapeText(s string) string {
	s = strings.ReplaceAll(s, "{", "｛")
	s = strings.ReplaceAll(s, "}", "｝")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", `\N`)
	return s
}

func assAlphaHex(opacityPct int) string {
	opacityPct = clampInt(opacityPct, 0, 100)
	alpha := 255 - (opacityPct*255)/100
	return fmt.Sprintf("%02X", clampInt(alpha, 0, 255))
}

func assColorWithAlpha(hex string, alphaHex string) string {
	hex = strings.TrimPrefix(normalizeColor(hex, "#000000"), "#")
	if len(hex) != 6 {
		return "&H" + alphaHex + "000000"
	}
	r, g, b := hex[0:2], hex[2:4], hex[4:6]
	return "&H" + alphaHex + b + g + r
}

func positionAlign(pos string) int {
	switch pos {
	case "top":
		return 8
	case "center":
		return 5
	default:
		return 2
	}
}

func anchorCoords(align, marginV, layerOffset int) (int, int) {
	x := 960
	switch align {
	case 8:
		return x, marginV + layerOffset
	case 5:
		return x, 540 + layerOffset
	default:
		return x, 1080 - marginV - layerOffset
	}
}

// splitKaraokeUnits splits CJK text rune-by-rune and Latin text word-by-word (keeping trailing spaces).
func splitKaraokeUnits(s string) []string {
	var units []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			units = append(units, word.String())
			word.Reset()
		}
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\n' {
			flush()
			units = append(units, "\n")
			continue
		}
		if unicode.Is(unicode.Latin, r) || unicode.IsDigit(r) || r == '\'' || r == '-' {
			word.WriteRune(r)
			for i+1 < len(runes) && runes[i+1] == ' ' {
				i++
				word.WriteRune(' ')
			}
			if i+1 >= len(runes) || !(unicode.Is(unicode.Latin, runes[i+1]) || unicode.IsDigit(runes[i+1]) || runes[i+1] == '\'' || runes[i+1] == '-') {
				flush()
			}
			continue
		}
		flush()
		units = append(units, string(r))
	}
	flush()
	return units
}

// RenderFx converts prepared cues and optional AI notes into a complete ASS document using only whitelisted tags.
func RenderFx(cues []Cue, notes map[int]FxNote, cfg FxConfig) string {
	cfg = cfg.Normalize()
	var b strings.Builder

	align := positionAlign(cfg.Base.Position)
	borderStyle := 1
	backColor := "&H64000000"
	outline := cfg.Base.Outline
	shadow := cfg.Base.Shadow
	if cfg.Base.BackBox {
		borderStyle = 3
		backColor = assColorWithAlpha("#000000", assAlphaHex(cfg.Base.BackOpacity))
		if outline < 1 {
			outline = 6
		}
		shadow = 0
	}
	secSize := cfg.Base.FontSize - 4
	if secSize < 12 {
		secSize = 12
	}
	sfxSize := cfg.Base.FontSize - 5
	if sfxSize < 12 {
		sfxSize = 12
	}
	titleSize := cfg.Base.FontSize + 6
	if titleSize > 96 {
		titleSize = 96
	}

	priCol := assColor(cfg.Base.PrimaryColor)
	secCol := assColor(cfg.Base.SecondaryColor)
	hlCol := assColor(cfg.PerChar.HighlightColor)
	outCol := assColor(cfg.Base.OutlineColor)

	// In ASS karaoke (\k / \kf), PrimaryColour is the highlighted (after-sweep) color and SecondaryColour is before-sweep.
	songPriCol, songSecCol := priCol, secCol
	if cfg.PerChar.Type != "none" {
		songPriCol = hlCol
		songSecCol = priCol
	}

	fmt.Fprintf(&b, `[Script Info]
ScriptType: v4.00+
PlayResX: 1920
PlayResY: 1080
WrapStyle: 0
ScaledBorderAndShadow: yes

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Primary,%s,%d,%s,%s,%s,%s,%d,0,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: Secondary,%s,%d,%s,%s,%s,%s,%d,0,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: Song,%s,%d,%s,%s,%s,%s,%d,-1,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: Narration,%s,%d,%s,%s,%s,%s,0,-1,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: Thought,%s,%d,%s,%s,%s,%s,0,-1,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: SFX,%s,%d,%s,%s,%s,%s,0,0,0,0,100,100,0,0,%d,%.1f,%.1f,%d,40,40,%d,1
Style: Title,%s,%d,%s,%s,%s,%s,-1,0,0,0,100,100,0,0,%d,%.1f,%.1f,5,40,40,0,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`,
		cfg.Base.Font, cfg.Base.FontSize, songPriCol, songSecCol, outCol, backColor, boolInt(cfg.Base.PrimaryBold), borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, secSize, secCol, priCol, outCol, backColor, boolInt(cfg.Base.SecondaryBold), borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, cfg.Base.FontSize, songPriCol, songSecCol, outCol, backColor, boolInt(cfg.Base.PrimaryBold), borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, cfg.Base.FontSize, assColorWithAlpha(cfg.Base.PrimaryColor, "28"), secCol, outCol, backColor, borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, cfg.Base.FontSize, assColorWithAlpha(cfg.Base.PrimaryColor, "50"), secCol, outCol, backColor, borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, sfxSize, assColorWithAlpha(cfg.Base.PrimaryColor, "38"), secCol, outCol, backColor, borderStyle, outline, shadow, align, cfg.Base.MarginV,
		cfg.Base.Font, titleSize, priCol, secCol, outCol, backColor, borderStyle, outline+0.5, shadow)

	// Track active end times per layer to separate simultaneous cues cleanly.
	layerEnds := make([]int64, 6)
	lineStep := cfg.Base.FontSize + 18

	for idx, c := range cues {
		pri := strings.TrimSpace(c.PrimaryText)
		sec := strings.TrimSpace(c.SecondaryText)
		if pri == "" && sec == "" {
			pri = strings.TrimSpace(c.Text)
		}
		if pri == "" && sec == "" {
			continue
		}
		start := c.StartMs
		if start < 0 {
			start = 0
		}
		end := c.EndMs
		if end <= start {
			end = start + 2000
		}
		fx := computeCueFx(idx, pri, sec, end-start, notes, cfg)

		layer := 0
		for l := 0; l < len(layerEnds); l++ {
			if layerEnds[l] <= start {
				layer = l
				layerEnds[l] = end
				break
			}
			if l == len(layerEnds)-1 {
				layer = l
				layerEnds[l] = end
			}
		}
		layerOffset := layer * lineStep
		if sec != "" && pri != "" {
			layerOffset = layer * (lineStep + secSize + 8)
		}
		marginV := cfg.Base.MarginV + layerOffset
		if fx.Style == "Title" {
			marginV = 0
		}

		headTags := buildCueHeadTags(fx, cfg, layerOffset)
		if fx.RawTags == "" && fx.Align != align && fx.Style != "Title" && !strings.Contains(headTags, `\an`) {
			// Director moved this line (e.g. to the top): set the alignment explicitly.
			if headTags == "" {
				headTags = fmt.Sprintf(`{\an%d}`, fx.Align)
			} else {
				headTags = fmt.Sprintf(`{\an%d`, fx.Align) + headTags[1:]
			}
		}
		priRendered := renderCueLine(pri, true, fx, cfg)
		secRendered := renderCueLine(sec, false, fx, cfg)

		var bodyLines []string
		first, second := priRendered, secRendered
		if cfg.Base.Order == "secondary-first" {
			first, second = secRendered, priRendered
		}
		if first != "" {
			bodyLines = append(bodyLines, first)
		}
		if second != "" {
			bodyLines = append(bodyLines, second)
		}
		text := headTags + strings.Join(bodyLines, `\N`)
		fmt.Fprintf(&b, "Dialogue: %d,%s,%s,%s,,0,0,%d,,%s\n",
			layer, formatASSTime(start), formatASSTime(end), fx.Style, marginV, text)
	}
	return b.String()
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type textSpan struct {
	start int
	end   int
}

func applyKeywordsASS(raw string, keywords []string, baseColor string, baseBold bool, emp FxEmphasis, lineScale int) string {
	if lineScale <= 0 {
		lineScale = 100
	}
	if !emp.Enabled || len(keywords) == 0 {
		return assEscapeText(raw)
	}
	var spans []textSpan
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		idx := strings.Index(raw, kw)
		if idx < 0 {
			continue
		}
		cand := textSpan{start: idx, end: idx + len(kw)}
		overlap := false
		for _, sp := range spans {
			if cand.start < sp.end && cand.end > sp.start {
				overlap = true
				break
			}
		}
		if !overlap {
			spans = append(spans, cand)
		}
	}
	if len(spans) == 0 {
		return assEscapeText(raw)
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })

	restoreBold := `\b0`
	if baseBold {
		restoreBold = `\b1`
	}
	kwBold := restoreBold
	if emp.KeywordBold {
		kwBold = `\b1`
	}
	scale := clampInt(emp.KeywordScale, 100, 160)
	kwScale := scale * lineScale / 100
	openTag := fmt.Sprintf(`{\c%s%s\fscx%d\fscy%d}`, assColor(emp.KeywordColor), kwBold, kwScale, kwScale)
	closeTag := fmt.Sprintf(`{\c%s%s\fscx%d\fscy%d}`, assColor(baseColor), restoreBold, lineScale, lineScale)

	var sb strings.Builder
	pos := 0
	for _, sp := range spans {
		if sp.start > pos {
			sb.WriteString(assEscapeText(raw[pos:sp.start]))
		}
		sb.WriteString(openTag)
		sb.WriteString(assEscapeText(raw[sp.start:sp.end]))
		sb.WriteString(closeTag)
		pos = sp.end
	}
	if pos < len(raw) {
		sb.WriteString(assEscapeText(raw[pos:]))
	}
	return sb.String()
}

// BuildFxPreview produces 3-5 representative cues for the browser CSS preview player.
func BuildFxPreview(cues []Cue, notes map[int]FxNote, cfg FxConfig) []FxPreviewCue {
	cfg = cfg.Normalize()
	if len(cues) == 0 {
		cues = []Cue{
			{StartMs: 0, EndMs: 2600, PrimaryText: "是的主厨，我们厨房得再快一点！", SecondaryText: "Yes chef, we need to move faster in the kitchen!"},
			{StartMs: 2800, EndMs: 5400, PrimaryText: "♪ 今晚的灯火照亮整条街 ♪", SecondaryText: "♪ Tonight the lights shine down the street ♪"},
			{StartMs: 5600, EndMs: 8000, PrimaryText: "你已经做出了选择。", SecondaryText: "And you've made your choice."},
		}
	}
	limit := 5
	if len(cues) < limit {
		limit = len(cues)
	}
	startIdx := 0
	if len(cues) > 8 {
		startIdx = 2
	}
	// Prefer cues the AI actually styled so the preview shows what the director did.
	var order []int
	if len(notes) > 0 {
		for i := startIdx; i < len(cues); i++ {
			if n, ok := notes[i]; ok && (n.Dir != nil || n.Raw != "" || n.Tone != "" && n.Tone != "normal" || len(n.Keywords) > 0) {
				order = append(order, i)
			}
		}
	}
	for i := startIdx; i < len(cues); i++ {
		order = append(order, i)
	}
	seen := map[int]bool{}
	out := make([]FxPreviewCue, 0, limit)
	for _, i := range order {
		if len(out) >= limit {
			break
		}
		if seen[i] {
			continue
		}
		seen[i] = true
		c := cues[i]
		pri := strings.TrimSpace(c.PrimaryText)
		sec := strings.TrimSpace(c.SecondaryText)
		if pri == "" && sec == "" {
			pri = strings.TrimSpace(c.Text)
		}
		if pri == "" && sec == "" {
			continue
		}
		dur := c.EndMs - c.StartMs
		if dur <= 0 {
			dur = 2400
		}
		fx := computeCueFx(i, pri, sec, dur, notes, cfg)
		pos := ""
		switch fx.Align {
		case 8:
			pos = "top"
		case 5:
			pos = "center"
		default:
			pos = "bottom"
		}
		out = append(out, FxPreviewCue{
			StartMs:      c.StartMs,
			EndMs:        c.StartMs + dur,
			Primary:      pri,
			Secondary:    sec,
			LineType:     fx.LineType,
			Tone:         fx.Tone,
			Keywords:     fx.Keywords,
			KeywordsSec:  fx.KeywordsSec,
			Emphasis:     fx.Emphasis,
			Enter:        fx.Enter,
			EnterMs:      int(fx.EnterMs),
			Exit:         fx.Exit,
			ExitMs:       int(fx.ExitMs),
			PerChar:      fx.PerCharPri,
			PerCharSec:   fx.PerCharSec,
			Index:        i,
			Accent:       fx.Accent,
			Scale:        fx.Scale,
			Bold:         fx.Bold,
			Color:        fx.Color,
			OutlineColor: fx.OutColor,
			Outline:      fx.Outline,
			Position:     pos,
			Rotate:       fx.Rotate,
			Directed:     fx.Directed,
			Raw:          fx.RawTags != "",
			KwColor:      fx.KwColor,
			KwScale:      fx.KwScale,
			Glow:         fx.Glow,
			Calm:         fx.Calm,
		})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Index < out[b].Index })
	return out
}
