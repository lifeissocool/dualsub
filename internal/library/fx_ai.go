package library

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"dualsub/internal/job"
	"dualsub/internal/subtitle"
)

const (
	fxContextBefore = 6 // preceding cues shown to the model as read-only context
	fxContextAfter  = 3 // following cues shown to the model as read-only context
)

// fxPromptKey is part of the cache key: bump the version of a mode whenever its prompt or note schema changes.
func fxPromptKey(cfg subtitle.FxConfig) string {
	cfg = cfg.Normalize()
	switch cfg.AIMode {
	case subtitle.FxAIAssist:
		return "fx4"
	case subtitle.FxAIRaw:
		return "fxr3"
	default:
		return "fxd4:" + cfg.AIStyle
	}
}

const fxInputFormat = `输入格式：
- “剧集概览”（可能没有）是整集的分场景剧情和氛围，帮助你把握这一批在全集中的位置；
- “上文/下文”只是帮助你理解剧情的语境，不要标注；
- “待标注字幕”每行形如：编号. [时间 · 时长] 主行 || 副行。副行是另一种语言的对照（可能没有）。`

const fxCommonFields = `通用字段：
- i：待标注字幕的编号（从 1 开始）。
- type（只能取其一）：dialogue 普通对白 / song 歌词 / narration 旁白画外音 / thought 内心独白或回忆 / sfx 音效说明 / title 章节名或地点时间字卡。
- tone（只能取其一）：normal / shout 呼喊怒吼 / excited 兴奋惊喜 / whisper 低语耳语 / sad 悲伤失落。
- keywords：主行里最值得强调的 1–2 个词（字符串数组），必须是主行原文的精确子串（至少 2 个字符，不能是整句）；kw2：副行里对应的词（字符串数组），必须是副行原文的精确子串。
- emphasis：0 / 1 / 2（2 只给情绪爆点、关键反转）。
- 取默认值的字段一律省略（type 为 dialogue、tone 为 normal、emphasis 为 0、关键词为空时都不要写），输出越短越好。`

const fxMoodField = `mood（这一批的整体氛围，只能取其一）：calm / suspense / comedy / action / romance / sad / variety。没有列出的句子会按 mood 做轻量淡入淡出（节奏随 mood 变化）。`

// Assist mode: the model only classifies; the program maps the result onto preset effects.
const fxAssistDefault = `你是资深影视字幕特效导演。根据作品语境、台词内容和出现节奏，为每条编号字幕输出结构化标注。

标注原则：
- 只列出有特殊类型、特殊语气或需要强调关键词的条目；完全普通的对白不要列出，程序会给它们做轻量淡入。
- 节奏线索：时长很短且连续抢话多为 excited/shout；长停顿后的低声句多为 whisper/sad。
- 一般一批里有标注的条目占 20%–40%。`

const fxAssistFixed = `程序会把你的标注映射成 ASS 字幕动效，你绝不要输出任何 ASS 标签或样式代码。

` + fxInputFormat + `

只输出一个 JSON 对象：
{"mood":"suspense","cues":[{"i":3,"tone":"shout","keywords":["快跑"],"emphasis":2}]}

` + fxMoodField + `

` + fxCommonFields + `

cues 里没列出的句子按普通对白处理。只输出 JSON 对象本身，不要任何解释或代码块标记。`

// Director mode: the model chooses per-cue effect parameters from a whitelist; the program validates and
// clamps every value before rendering, so it can never emit arbitrary ASS.
const fxDirectorDefault = `你是这一集的字幕特效导演，拥有充分的创作自由。目标：让字幕像用心制作的综艺 / MV 花字一样随剧情呼吸——该静的地方静，该炸的地方炸，而且每个特效都要和这句台词的含义、情绪或节奏有关。

先结合剧集概览判断这一批的 mood，再挑出值得设计的句子；普通铺垫句放心省略，把创意集中在重点句上。

创作方法：
- 按语义选动作：坠落、打击 → drop 或 zoom-out 加 shake；惊喜、爆笑 → bounce、jelly、rainbow；紧张、低语 → blur、scale 85–92、冷色；悲伤 → 慢 fade、blur 退场；反转、揭秘 → pop 加 flash；名场面 → zoom-out 加 glow 加大号关键词。
- 关键词是花字的灵魂：挑最有画面感的词，用 kwColor 撞色、kwScale 放大。
- 颜色要有含义：暖色温情或喜感，冷色紧张或诡异，红色危险或愤怒；描边色和字色撞色更醒目。
- 节奏：连续快速对话用短动画（enterMs ≤ 160）；停顿后的重要句可以更长、更华丽；相邻句子不要重复同一套组合。
- 地点时间字卡、章节名用 title 类型并配独特入场。`

const fxDirectorFixed = `你只能使用下面白名单里的参数，程序会校验后渲染成 ASS（绝不要输出 ASS 标签）。cues 只列出你要设计的句子；没列出的句子程序统一做轻量淡入淡出。

` + fxInputFormat + `

只输出一个 JSON 对象：
{"mood":"comedy","cues":[{"i":1,"tone":"excited","keywords":["中大奖"],"kw2":["jackpot"],"emphasis":2,
  "fx":{"enter":"bounce","enterMs":260,"accent":"jelly","kwColor":"#FFE066","kwScale":145,"outlineColor":"#FF3D7F","outline":5,"glow":true,"rotate":-4,"exit":"zoom","exitMs":180}},
 {"i":4,"type":"thought","fx":{"enter":"blur","enterMs":420,"color":"#BFD7FF","scale":90,"exit":"blur","exitMs":360}}]}

` + fxMoodField + `

` + fxCommonFields + `

fx 白名单（字段都可省略，省略即用默认；鼓励自由组合）：
- enter：none / fade 淡入 / rise 上浮 / drop 从上落下 / slide-left 从右滑入 / slide-right 从左滑入 / pop 弹出 / bounce 弹跳 / zoom-out 由大缩小落定 / spin-in 旋转进入 / blur 虚化变清晰 / typewriter 逐字打出；enterMs 80–1200。
- exit：none / fade 淡出 / shrink 缩小消失 / zoom 放大消散 / blur 虚化消失；exitMs 80–1000。
- accent（入场后的强调动作）：shake 抖动 / pulse 放大回弹 / flash 闪白 / jelly 果冻弹跳。
- scale：整行缩放百分比 70–170。
- color：主行文字颜色 #RRGGBB；outlineColor：描边颜色 #RRGGBB；outline：描边粗细 0–8；glow：true 霓虹发光（描边柔化成光晕，配 outlineColor 效果最好）。
- kwColor：这句关键词的颜色 #RRGGBB；kwScale：关键词放大百分比 100–160（需要同时给 keywords）。
- position：bottom / top / center（仅特殊时刻使用）。
- rotate：倾斜角度 -12 到 12。
- perChar：none / karaoke 逐字填色（适合歌词）/ rainbow 彩虹字。
- bold：true 加粗。

只输出 JSON 对象本身，不要任何解释或代码块标记。`

// Raw mode (experimental): the model writes one ASS override block per cue; the program parses it,
// keeps only whitelisted tags, clamps numbers / times and rejects anything else.
const fxRawDefault = `你是 ASS 字幕特效师（实验模式），拥有充分的创作自由：为值得做特效的字幕直接写一段 ASS 行首覆盖标签，让特效贴合台词的含义、情绪和节奏。

创作方法：按语义组合位移（\move）、旋转（\frz \frx \fry）、缩放回弹、颜色渐变、模糊发光（\blur 配 \3c）；相邻句子不要重复同一套；参考剧集概览决定每段的力度。一般 30%–60% 的句子值得写 tags。`

const fxRawFixed = `没列出的句子程序统一做轻量淡入淡出。

` + fxInputFormat + `

画布：PlayResX 1920，PlayResY 1080；默认对齐为底部居中（\an2，基线约 y=1032，x=960）。所有时间都是相对该句开始的毫秒，不能超过该句时长。

只输出一个 JSON 对象：
{"mood":"action","cues":[{"i":1,"tone":"shout","keywords":["快跑"],"emphasis":2,
  "tags":"\\fad(80,120)\\fscx60\\fscy60\\t(0,160,\\fscx125\\fscy125)\\t(160,280,\\fscx100\\fscy100)\\3c&H3D7FFF&\\bord5"}]}

tags 规则（违反任何一条，整段会被丢弃并回退到轻量淡入）：
- 只写一个标签块的内容，不要花括号，不要写字幕文字；JSON 里反斜杠必须写成 \\。
- 允许的标签：\fad(a,b) \move(x1,y1,x2,y2[,t1,t2]) \pos(x,y) \an1–9 \b0/1 \i0/1 \fscx \fscy \frz \frx \fry \blur \be \bord \shad \fs \fsp \c \1c \2c \3c \4c（颜色写 &HBBGGRR&）\alpha \1a \2a \3a \4a（写 &HXX&）\t([t1,t2,][加速度,]标签)。
- \t 里只能放 \fscx \fscy \frz \frx \fry \blur \be \bord \shad \fs \fsp 和颜色 / 透明度标签，不能嵌套 \t、不能放 \move。
- 禁止 \p 绘图、\clip、\org、\k 等其他标签；每段最多 30 个标签、最多 8 个 \t。
- 动画要在该句时长内完成，短句用短动画。

` + fxMoodField + `

` + fxCommonFields + `

只输出 JSON 对象本身，不要任何解释或代码块标记。`

func fxSystemPrompt(ai AIConfig, cfg subtitle.FxConfig) string {
	cfg = cfg.Normalize()
	switch cfg.AIMode {
	case subtitle.FxAIAssist:
		return ai.systemPrompt(PromptFxAssist, "")
	case subtitle.FxAIRaw:
		return ai.systemPrompt(PromptFxRaw, "")
	default:
		return ai.systemPrompt(PromptFxDirector, "", ai.promptText(fxStylePromptID(cfg.AIStyle)))
	}
}

var fxMoods = map[string]bool{"calm": true, "suspense": true, "comedy": true, "action": true, "romance": true, "sad": true, "variety": true}

// fxAILine is one cue as seen by the annotation model.
type fxAILine struct {
	Pri, Sec       string
	StartMs, EndMs int64
}

func singleLine(s string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " "))
}

func fxAILines(cues []subtitle.Cue) []fxAILine {
	out := make([]fxAILine, len(cues))
	for i, c := range cues {
		pri := strings.TrimSpace(c.PrimaryText)
		if pri == "" {
			pri = strings.TrimSpace(c.Text)
		}
		out[i] = fxAILine{
			Pri:     singleLine(pri),
			Sec:     singleLine(c.SecondaryText),
			StartMs: c.StartMs,
			EndMs:   c.EndMs,
		}
	}
	return out
}

func fxClock(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	s := ms / 1000
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func fxBatchRanges(n, size int) [][2]int {
	if size <= 0 {
		size = 40
	}
	var out [][2]int
	for s := 0; s < n; s += size {
		e := s + size
		if e > n {
			e = n
		}
		out = append(out, [2]int{s, e})
	}
	return out
}

// fxBatchBody renders one batch (plus read-only context cues) into the user prompt body.
// The body (without the work title) is what the cache key is derived from.
func fxBatchBody(lines []fxAILine, s, e int) string {
	var b strings.Builder
	ctxFrom := s - fxContextBefore
	if ctxFrom < 0 {
		ctxFrom = 0
	}
	if ctxFrom < s {
		b.WriteString("上文（仅供理解语境，不要标注）：\n")
		for i := ctxFrom; i < s; i++ {
			fmt.Fprintf(&b, "- [%s] %s\n", fxClock(lines[i].StartMs), lines[i].Pri)
		}
		b.WriteString("\n")
	}
	b.WriteString("待标注字幕：\n")
	for i := s; i < e; i++ {
		l := lines[i]
		dur := float64(l.EndMs-l.StartMs) / 1000
		if dur < 0 {
			dur = 0
		}
		fmt.Fprintf(&b, "%d. [%s · %.1fs] %s", i-s+1, fxClock(l.StartMs), dur, l.Pri)
		if l.Sec != "" {
			fmt.Fprintf(&b, " || %s", l.Sec)
		}
		b.WriteString("\n")
	}
	ctxTo := e + fxContextAfter
	if ctxTo > len(lines) {
		ctxTo = len(lines)
	}
	if e < ctxTo {
		b.WriteString("\n下文（仅供理解语境，不要标注）：\n")
		for i := e; i < ctxTo; i++ {
			fmt.Fprintf(&b, "- [%s] %s\n", fxClock(lines[i].StartMs), lines[i].Pri)
		}
	}
	return b.String()
}

func fxBatchKey(cfg subtitle.FxConfig, model, body string) string {
	h := sha1.Sum([]byte(fxPromptKey(cfg) + "\n" + model + "\n" + body))
	return "fx:" + hex.EncodeToString(h[:])
}

func (l *Library) fxCachedBatch(key string) ([]subtitle.FxNote, bool) {
	var raw string
	if err := l.db.QueryRow("SELECT value FROM ai_cache WHERE key=?", key).Scan(&raw); err != nil {
		return nil, false
	}
	var notes []subtitle.FxNote
	if json.Unmarshal([]byte(raw), &notes) != nil {
		return nil, false
	}
	return notes, true
}

func (l *Library) countFxBatches(cues []subtitle.Cue, cfg subtitle.FxConfig, ai AIConfig, batchSize int) (total, uncached int) {
	lines := fxAILines(cues)
	ranges := fxBatchRanges(len(lines), batchSize)
	overview, ok := l.cachedFxOverview(ai, lines)
	if fxNeedsOverview(ranges) && !ok {
		total++
		uncached++
	}
	for _, r := range ranges {
		total++
		if _, ok := l.fxCachedBatch(fxBatchKey(cfg, ai.fxCacheModel(cfg), overview+fxBatchBody(lines, r[0], r[1]))); !ok {
			uncached++
		}
	}
	return total, uncached
}

func (l *Library) cachedFxNotesForCues(cues []subtitle.Cue, cfg subtitle.FxConfig, ai AIConfig, batchSize int) map[int]subtitle.FxNote {
	lines := fxAILines(cues)
	out := map[int]subtitle.FxNote{}
	overview, _ := l.cachedFxOverview(ai, lines)
	for _, r := range fxBatchRanges(len(lines), batchSize) {
		notes, ok := l.fxCachedBatch(fxBatchKey(cfg, ai.fxCacheModel(cfg), overview+fxBatchBody(lines, r[0], r[1])))
		if !ok {
			continue
		}
		for _, n := range notes {
			if n.Index >= 0 && n.Index < r[1]-r[0] {
				n.Index += r[0]
				out[n.Index] = n
			}
		}
	}
	return out
}

// validFxKeyword accepts only a real, non-trivial substring of the line (never the whole line).
func validFxKeyword(kw, text string) bool {
	n := utf8.RuneCountInString(kw)
	if n < 2 || n > 24 || kw == text {
		return false
	}
	return strings.Contains(text, kw)
}

func cleanFxKeywords(cands []string, text string) []string {
	var out []string
	for _, kw := range cands {
		kw = strings.TrimSpace(kw)
		if !validFxKeyword(kw, text) {
			continue
		}
		dup := false
		for _, o := range out {
			if o == kw {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		out = append(out, kw)
		if len(out) >= 2 {
			break
		}
	}
	return out
}

// fxAIItem is one raw cue entry from the model, before validation. Field types are lenient because models
// mix strings, numbers and arrays; every value is still validated by sanitizeBatchNotes.
type fxAIItem struct {
	I        flexInt        `json:"i"`
	Type     flexStr        `json:"type"`
	Tone     flexStr        `json:"tone"`
	Keywords flexStrings    `json:"keywords"`
	KW2      flexStrings    `json:"kw2"`
	Emphasis flexInt        `json:"emphasis"`
	Fx       *fxAIDirective `json:"fx"`
	Tags     flexStr        `json:"tags"`
}

type fxAIDirective struct {
	Enter        flexStr   `json:"enter"`
	EnterMs      flexInt   `json:"enterMs"`
	Exit         flexStr   `json:"exit"`
	ExitMs       flexInt   `json:"exitMs"`
	Accent       flexStr   `json:"accent"`
	Scale        flexInt   `json:"scale"`
	Color        flexStr   `json:"color"`
	OutlineColor flexStr   `json:"outlineColor"`
	Outline      flexFloat `json:"outline"`
	Position     flexStr   `json:"position"`
	Rotate       flexInt   `json:"rotate"`
	PerChar      flexStr   `json:"perChar"`
	Bold         flexBool  `json:"bold"`
	KwColor      flexStr   `json:"kwColor"`
	KwScale      flexInt   `json:"kwScale"`
	Glow         flexBool  `json:"glow"`
}

func (d fxAIDirective) directive() subtitle.FxDirective {
	return subtitle.FxDirective{
		Enter: string(d.Enter), EnterMs: int(d.EnterMs), Exit: string(d.Exit), ExitMs: int(d.ExitMs),
		Accent: string(d.Accent), Scale: int(d.Scale), Color: string(d.Color), OutlineColor: string(d.OutlineColor),
		Outline: float64(d.Outline), Position: string(d.Position), Rotate: int(d.Rotate), PerChar: string(d.PerChar),
		Bold: bool(d.Bold), KwColor: string(d.KwColor), KwScale: int(d.KwScale), Glow: bool(d.Glow),
	}
}

type flexStr string

func (f *flexStr) UnmarshalJSON(b []byte) error {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		*f = flexStr(x)
	case float64:
		*f = flexStr(strconv.FormatFloat(x, 'f', -1, 64))
	case bool:
		*f = flexStr(strconv.FormatBool(x))
	case []any:
		if len(x) > 0 {
			if s, ok := x[0].(string); ok {
				*f = flexStr(s)
			}
		}
	}
	return nil
}

type flexStrings []string

func (f *flexStrings) UnmarshalJSON(b []byte) error {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		for _, p := range strings.FieldsFunc(x, func(r rune) bool { return r == ',' || r == '，' || r == '、' || r == ';' || r == '；' }) {
			if p = strings.TrimSpace(p); p != "" {
				*f = append(*f, p)
			}
		}
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				*f = append(*f, s)
			}
		}
	}
	return nil
}

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		*f = flexFloat(x)
	case string:
		if n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(x), "%msMSpx")), 64); err == nil {
			*f = flexFloat(n)
		}
	case bool:
		if x {
			*f = 1
		}
	}
	return nil
}

type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	var v flexFloat
	if err := v.UnmarshalJSON(b); err != nil {
		return err
	}
	*f = flexInt(math.Round(float64(v)))
	return nil
}

type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	switch x := v.(type) {
	case bool:
		*f = flexBool(x)
	case float64:
		*f = x != 0
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "1", "yes", "y", "是":
			*f = true
		}
	}
	return nil
}

// fixASSBackslashes doubles lone backslashes before letters/digits inside the reply so ASS tags such as \fad or
// \t( survive JSON decoding even when the model forgot to escape them (\f and \t are JSON escapes otherwise).
func fixASSBackslashes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(s) && s[i+1] == '\\' {
			b.WriteString(`\\`)
			i++
			continue
		}
		if i+1 < len(s) && (s[i+1] >= 'a' && s[i+1] <= 'z' || s[i+1] >= '0' && s[i+1] <= '9') {
			b.WriteString(`\\`)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// parseFxReply accepts either {"mood":..,"cues":[..]} or a bare array. Cue entries are decoded one by one so a
// single malformed entry is skipped (counted in skipped) instead of discarding the whole batch.
func parseFxReply(reply string, raw bool) (mood string, items []fxAIItem, skipped int, err error) {
	if raw {
		reply = fixASSBackslashes(reply)
	}
	trim := strings.TrimSpace(reply)
	if objStart, objEnd := strings.Index(trim, "{"), strings.LastIndex(trim, "}"); objStart >= 0 && objEnd > objStart &&
		(strings.Index(trim, "[") < 0 || objStart < strings.Index(trim, "[")) {
		var obj struct {
			Mood flexStr           `json:"mood"`
			Cues []json.RawMessage `json:"cues"`
		}
		if err := json.Unmarshal([]byte(trim[objStart:objEnd+1]), &obj); err == nil {
			items, skipped := decodeFxItems(obj.Cues)
			mood := strings.ToLower(strings.TrimSpace(string(obj.Mood)))
			if !fxMoods[mood] {
				mood = ""
			}
			return mood, items, skipped, nil
		}
	}
	match := jsonArrRe.FindString(trim)
	if match == "" {
		return "", nil, 0, fmt.Errorf("AI 未返回 JSON")
	}
	var raws []json.RawMessage
	if err := json.Unmarshal([]byte(match), &raws); err != nil {
		return "", nil, 0, err
	}
	items, skipped = decodeFxItems(raws)
	return "", items, skipped, nil
}

func decodeFxItems(raws []json.RawMessage) ([]fxAIItem, int) {
	items := make([]fxAIItem, 0, len(raws))
	skipped := 0
	for _, r := range raws {
		var it fxAIItem
		if err := json.Unmarshal(r, &it); err != nil || it.I <= 0 {
			skipped++
			continue
		}
		items = append(items, it)
	}
	return items, skipped
}

// sanitizeBatchNotes turns raw model output (1-based "i") into safe 0-based notes. Every field is checked against
// an enum, a numeric range or the real cue text, so nothing hallucinated or unsafe can reach the renderer.
func sanitizeBatchNotes(items []fxAIItem, lines []fxAILine, cfg subtitle.FxConfig, mood string) []subtitle.FxNote {
	cfg = cfg.Normalize()
	clean := []subtitle.FxNote{}
	seen := map[int]bool{}
	for _, it := range items {
		idx := int(it.I) - 1
		if idx < 0 || idx >= len(lines) || seen[idx] {
			continue
		}
		seen[idx] = true
		it.Type = flexStr(strings.ToLower(strings.TrimSpace(string(it.Type))))
		switch it.Type {
		case "dialogue", "song", "narration", "thought", "sfx", "title":
		default:
			it.Type = "dialogue"
		}
		it.Tone = flexStr(strings.ToLower(strings.TrimSpace(string(it.Tone))))
		switch it.Tone {
		case "normal", "shout", "whisper", "excited", "sad":
		default:
			it.Tone = "normal"
		}
		if it.Emphasis < 0 {
			it.Emphasis = 0
		}
		if it.Emphasis > 2 {
			it.Emphasis = 2
		}
		n := subtitle.FxNote{
			Index:       idx,
			Type:        string(it.Type),
			Tone:        string(it.Tone),
			Keywords:    cleanFxKeywords(it.Keywords, lines[idx].Pri),
			KeywordsSec: cleanFxKeywords(it.KW2, lines[idx].Sec),
			Emphasis:    int(it.Emphasis),
			Mood:        mood,
		}
		switch cfg.AIMode {
		case subtitle.FxAIDirector:
			if it.Fx != nil {
				if d := subtitle.NormalizeFxDirective(it.Fx.directive(), cfg.AIStyle); d != (subtitle.FxDirective{}) {
					n.Dir = &d
				}
			}
		case subtitle.FxAIRaw:
			if strings.TrimSpace(string(it.Tags)) != "" {
				dur := lines[idx].EndMs - lines[idx].StartMs
				if tags, err := subtitle.SanitizeASSOverride(string(it.Tags), dur); err == nil {
					n.Raw = tags
				} else {
					n.RawErr = err.Error()
				}
			}
		}
		clean = append(clean, n)
	}
	if mood != "" {
		for idx := range lines {
			if !seen[idx] {
				clean = append(clean, subtitle.FxNote{Index: idx, Mood: mood})
			}
		}
	}
	return clean
}

func (l *Library) annotateFxBatch(ctx context.Context, aiCfg AIConfig, fxCfg subtitle.FxConfig, workTitle, overview string, lines []fxAILine, s, e int) ([]subtitle.FxNote, error) {
	body := fxBatchBody(lines, s, e)
	key := fxBatchKey(fxCfg, aiCfg.fxCacheModel(fxCfg), overview+body)
	if notes, ok := l.fxCachedBatch(key); ok {
		job.Logf(ctx, job.LogDebug, "特效批次 %d–%d 命中缓存", s+1, e)
		return notes, nil
	}
	var user strings.Builder
	if workTitle != "" {
		fmt.Fprintf(&user, "作品：%s\n\n", workTitle)
	}
	user.WriteString(overview)
	user.WriteString(body)
	raw := fxCfg.Normalize().AIMode == subtitle.FxAIRaw

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		reply, err := chatWith(ctx, aiCfg, fxSystemPrompt(aiCfg, fxCfg), user.String(), chatOpts{JSON: true, MaxTokens: fxMaxTokens(e - s)})
		if err != nil {
			lastErr = err
			continue
		}
		mood, items, skipped, err := parseFxReply(reply, raw)
		if err != nil {
			lastErr = err
			job.Logf(ctx, job.LogWarn, "特效批次 %d–%d 第 %d 次解析失败：%v。回复开头：%s", s+1, e, attempt+1, err, logSnippet(reply))
			continue
		}
		if skipped > 0 {
			job.Logf(ctx, job.LogWarn, "特效批次 %d–%d 有 %d 条格式不对，已单独跳过。回复开头：%s", s+1, e, skipped, logSnippet(reply))
		}
		clean := sanitizeBatchNotes(items, lines[s:e], fxCfg, mood)
		job.Logf(ctx, job.LogDebug, "特效批次 %d–%d：氛围 %s，AI 设计 %d/%d 句", s+1, e, firstNonEmptyStr(mood, "未给出"), len(items), e-s)
		if out, err := json.Marshal(clean); err == nil {
			_, _ = l.db.Exec("INSERT OR REPLACE INTO ai_cache(key, value, created_at) VALUES(?,?,?)", key, string(out), now())
		}
		return clean, nil
	}
	// Malformed JSON (not a network/auth error) degrades gracefully to "no special notes" for this batch.
	if lastErr != nil && ctx.Err() == nil && !strings.Contains(lastErr.Error(), "请求 AI 接口失败") && !strings.Contains(lastErr.Error(), "AI 接口返回") {
		job.Logf(ctx, job.LogWarn, "特效批次 %d–%d 放弃 AI 结果，改用预设效果：%v", s+1, e, lastErr)
		return []subtitle.FxNote{}, nil
	}
	return nil, lastErr
}

// fxMaxTokens caps one batch reply; sparse output normally needs far less, the cap only stops runaway replies.
func fxMaxTokens(cues int) int {
	return min(8192, 800+cues*160)
}

// annotateFxCues runs the AI batches of one episode. sem limits in-flight requests; pass the same channel for
// every episode of a task so they share one pool. nil creates a private pool.
func (l *Library) annotateFxCues(ctx context.Context, w Work, cues []subtitle.Cue, fxCfg subtitle.FxConfig, sem chan struct{}, progress func(done, total int)) (map[int]subtitle.FxNote, error) {
	cfg := l.Settings().AI.forFx()
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 40
	}
	if sem == nil {
		sem = make(chan struct{}, max(1, cfg.Concurrency))
	}
	lines := fxAILines(cues)
	ranges := fxBatchRanges(len(lines), batchSize)
	total := len(ranges)
	if total == 0 {
		return map[int]subtitle.FxNote{}, nil
	}

	overview := ""
	if fxNeedsOverview(ranges) {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		overview = l.fxEpisodeOverview(ctx, cfg, w.Title, lines)
		<-sem
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		mu       sync.Mutex
		out      = map[int]subtitle.FxNote{}
		done     int
		firstErr error
	)
	var wg sync.WaitGroup
	for _, r := range ranges {
		r := r
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			notes, err := l.annotateFxBatch(ctx, cfg, fxCfg, w.Title, overview, lines, r[0], r[1])
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				return
			}
			for _, n := range notes {
				n.Index += r[0]
				out[n.Index] = n
			}
			done++
			if progress != nil {
				progress(done, total)
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// fxNoteStats summarises what the AI contributed, for the task message.
func fxNoteStats(notes map[int]subtitle.FxNote, cfg subtitle.FxConfig) string {
	if !cfg.UseAI || len(notes) == 0 {
		return ""
	}
	cfg = cfg.Normalize()
	var directed, raw, rawBad, tagged int
	for _, n := range notes {
		switch {
		case n.Raw != "":
			raw++
		case n.RawErr != "":
			rawBad++
		}
		if n.Dir != nil {
			directed++
		}
		if n.Type != "" || n.Tone != "" {
			tagged++
		}
	}
	switch cfg.AIMode {
	case subtitle.FxAIRaw:
		s := fmt.Sprintf("实验模式：%d 句采用 AI 原始 ASS", raw)
		if rawBad > 0 {
			s += fmt.Sprintf("，%d 句校验未通过已回退预设", rawBad)
		}
		return s
	case subtitle.FxAIDirector:
		return fmt.Sprintf("AI 导演：%d 句定制动效，其余轻量淡入", directed)
	default:
		return fmt.Sprintf("AI 标注 %d 句", tagged)
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
