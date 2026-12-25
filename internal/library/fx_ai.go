package library

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"dualsub/internal/job"
	"dualsub/internal/subtitle"
)

const (
	fxContextBefore = 3 // preceding cues shown to the model as read-only context
	fxContextAfter  = 2 // following cues shown to the model as read-only context
)

// fxPromptKey is part of the cache key: bump the version of a mode whenever its prompt or note schema changes.
func fxPromptKey(cfg subtitle.FxConfig) string {
	cfg = cfg.Normalize()
	switch cfg.AIMode {
	case subtitle.FxAIAssist:
		return "fx3"
	case subtitle.FxAIRaw:
		return "fxr2"
	default:
		return "fxd2:" + cfg.AIStyle
	}
}

const fxInputFormat = `输入格式：
- “上文/下文”只是帮助你理解剧情的语境，不要标注；
- “待标注字幕”每行形如：编号. [时间 · 时长] 主行 || 副行。副行是另一种语言的对照（可能没有）。`

const fxCommonFields = `通用字段：
- i：待标注字幕的编号（从 1 开始）。
- type（只能取其一）：dialogue 普通对白 / song 歌词 / narration 旁白画外音 / thought 内心独白或回忆 / sfx 音效说明 / title 章节名或地点时间字卡。
- tone（只能取其一）：normal / shout 呼喊怒吼 / excited 兴奋惊喜 / whisper 低语耳语 / sad 悲伤失落。
- keywords：主行里最值得强调的 1–2 个词，必须是主行原文的精确子串（至少 2 个字符，不能是整句）；kw2：副行里对应的词，必须是副行原文的精确子串。
- emphasis：0 / 1 / 2（2 只给情绪爆点、关键反转）。
- 取默认值的字段一律省略（type 为 dialogue、tone 为 normal、emphasis 为 0、关键词为空时都不要写），输出越短越好。`

// fxAnnotateSystem: assist mode. The model only classifies; the program maps the result onto preset effects.
const fxAnnotateSystem = `你是资深影视字幕特效导演。根据作品语境、台词内容和出现节奏，为每条编号字幕输出结构化标注，程序会把它映射成 ASS 字幕动效（你绝不要输出任何 ASS 标签或样式代码）。

` + fxInputFormat + `

只输出一个 JSON 对象：
{"cues":[{"i":3,"tone":"shout","keywords":["快跑"],"emphasis":2}]}

` + fxCommonFields + `

标注原则：
- cues 里只列出有特殊类型、特殊语气或需要强调关键词的条目，完全普通的对白不要列出；若全部普通，输出 {"cues":[]}。
- 节奏线索：时长很短且连续抢话多为 excited/shout；长停顿后的低声句多为 whisper/sad。
- 一般一批里有标注的条目占 15%–35%；不确定时宁可省略。

只输出 JSON 对象本身，不要任何解释或代码块标记。`

func fxDirectorStyleGuide(style string) string {
	switch style {
	case subtitle.FxStyleCinematic:
		return `导演风格：克制电影感。只用 fade / rise / blur / typewriter 入场和 fade 出场；不要旋转、彩虹字、抖动、缩放出场；scale 保持 85–115；颜色只做细微区分（例如回忆偏暖、紧张偏冷）。有 fx 的条目占 15%–30%。`
	case subtitle.FxStyleVariety:
		return `导演风格：综艺花字。大胆使用 bounce / pop / slide-left / slide-right / zoom-out / spin-in 入场，shake / pulse / flash 强调动作，rainbow 彩虹字，亮色字配撞色粗描边（如黄字粉边、白字蓝边、粉字白边，outline 4–6），轻微倾斜 rotate ±3–8；笑点、惊讶、吐槽、尖叫、高能时刻重点处理，可配合 position:"top" 做弹幕式花字。有 fx 的条目可占 40%–60%，但相邻几句不要重复同一种组合，普通铺垫句保持简洁。`
	default:
		return `导演风格：根据作品类型自行判断——剧情 / 悬疑 / 文艺片克制（fade、blur、rise，少量强调），喜剧 / 综艺 / 动画活泼（bounce、pop、shake、彩虹字、花字描边）。有 fx 的条目占 20%–45%。`
	}
}

// fxDirectorSystem: director mode. The model chooses per-cue effect parameters from a whitelist; the program
// validates and clamps every value before rendering, so it can never emit arbitrary ASS.
func fxDirectorSystem(style string) string {
	return `你是资深字幕特效导演，先判断这一批字幕的整体氛围（mood），再挑出值得单独设计的句子定制动效。你只能从下面的白名单里挑选参数，程序会校验后渲染成 ASS（绝不要输出 ASS 标签）。

cues 里只列出需要特殊处理的句子（特殊类型或语气、值得强调的关键词、需要定制动效）；普通句子不要列出，程序会按 mood 自动套用默认动效。fx 里只写和默认不同的字段。

` + fxInputFormat + `

只输出一个 JSON 对象：
{"mood":"comedy","cues":[{"i":1,"type":"dialogue","tone":"excited","keywords":["冲啊"],"kw2":["Charge"],"emphasis":2,
  "fx":{"enter":"bounce","enterMs":240,"exit":"shrink","exitMs":140,"accent":"shake","scale":125,"color":"#FFE066","outlineColor":"#FF3D7F","outline":5,"rotate":-4,"bold":true}}]}

mood（这一批的整体氛围，只能取其一）：calm / suspense / comedy / action / romance / sad / variety。没有 fx 的句子会按 mood 使用默认动效。

` + fxCommonFields + `

fx 白名单（字段都可省略，省略即沿用默认）：
- enter：none / fade 淡入 / rise 上浮 / drop 从上落下 / slide-left 从右滑入 / slide-right 从左滑入 / pop 弹出 / bounce 弹跳 / zoom-out 由大缩小落定 / spin-in 旋转进入 / blur 虚化变清晰 / typewriter 逐字打出；enterMs 80–1200。
- exit：none / fade 淡出 / shrink 缩小消失；exitMs 80–1000。
- accent（入场后的强调动作）：shake 抖动 / pulse 放大回弹 / flash 闪白。
- scale：整行缩放百分比 70–170。
- color：主行文字颜色 #RRGGBB；outlineColor：描边颜色 #RRGGBB；outline：描边粗细 0–8。
- position：bottom / top / center（仅特殊时刻使用）。
- rotate：倾斜角度 -12 到 12。
- perChar：none / karaoke 逐字填色（适合歌词）/ rainbow 彩虹字。
- bold：true 加粗。

` + fxDirectorStyleGuide(style) + `

原则：动效服务于情绪和节奏；短句（<1 秒）用短动画（enterMs ≤ 160）；不确定时省略该条。
只输出 JSON 对象本身，不要任何解释或代码块标记。`
}

// fxRawSystem: experimental mode. The model writes one ASS override block per cue; the program parses it,
// keeps only whitelisted tags, clamps numbers / times and rejects anything else.
const fxRawSystem = `你是 ASS 字幕特效师（实验模式）。为值得做特效的字幕，直接写一段 ASS 行首覆盖标签。

` + fxInputFormat + `

画布：PlayResX 1920，PlayResY 1080；默认对齐为底部居中（\an2，基线约 y=1032，x=960）。所有时间都是相对该句开始的毫秒，不能超过该句时长。

只输出一个 JSON 对象：
{"cues":[{"i":1,"type":"dialogue","tone":"shout","keywords":["快跑"],"kw2":[],"emphasis":2,
  "tags":"\\fad(80,120)\\fscx60\\fscy60\\t(0,160,\\fscx125\\fscy125)\\t(160,280,\\fscx100\\fscy100)\\3c&H3D7FFF&\\bord5"}]}

tags 规则（违反任何一条，整段会被丢弃并回退到普通预设）：
- 只写一个标签块的内容，不要花括号，不要写字幕文字；JSON 里反斜杠必须写成 \\。
- 允许的标签：\fad(a,b) \move(x1,y1,x2,y2[,t1,t2]) \pos(x,y) \an1–9 \b0/1 \i0/1 \fscx \fscy \frz \frx \fry \blur \be \bord \shad \fs \fsp \c \1c \2c \3c \4c（颜色写 &HBBGGRR&）\alpha \1a \2a \3a \4a（写 &HXX&）\t([t1,t2,][加速度,]标签)。
- \t 里只能放 \fscx \fscy \frz \frx \fry \blur \be \bord \shad \fs \fsp 和颜色 / 透明度标签，不能嵌套 \t、不能放 \move。
- 禁止 \p 绘图、\clip、\org、\k 等其他标签；每段最多 30 个标签、最多 8 个 \t。
- 动画要在该句时长内完成，短句用短动画。

` + fxCommonFields + `

只给真正值得的句子写 tags（一般 20%–40%）；既没有 tags 也没有特殊标注的句子不要列出。只输出 JSON 对象本身，不要任何解释或代码块标记。`

func fxSystemPrompt(cfg subtitle.FxConfig) string {
	cfg = cfg.Normalize()
	switch cfg.AIMode {
	case subtitle.FxAIAssist:
		return fxAnnotateSystem
	case subtitle.FxAIRaw:
		return fxRawSystem
	default:
		return fxDirectorSystem(cfg.AIStyle)
	}
}

// moodDirective is the default effect for cues the director left unannotated in a batch with the given mood.
func moodDirective(mood, style string) *subtitle.FxDirective {
	var d subtitle.FxDirective
	switch mood {
	case "calm":
		d = subtitle.FxDirective{Enter: "fade", EnterMs: 200, Exit: "fade", ExitMs: 200}
	case "suspense":
		d = subtitle.FxDirective{Enter: "blur", EnterMs: 320, Exit: "fade", ExitMs: 260}
	case "comedy":
		d = subtitle.FxDirective{Enter: "pop", EnterMs: 180, Exit: "fade", ExitMs: 120}
	case "action":
		d = subtitle.FxDirective{Enter: "rise", EnterMs: 150, Exit: "fade", ExitMs: 100}
	case "romance":
		d = subtitle.FxDirective{Enter: "fade", EnterMs: 380, Exit: "fade", ExitMs: 320}
	case "sad":
		d = subtitle.FxDirective{Enter: "fade", EnterMs: 420, Exit: "fade", ExitMs: 380, Scale: 96}
	case "variety":
		d = subtitle.FxDirective{Enter: "bounce", EnterMs: 220, Exit: "shrink", ExitMs: 130}
	default:
		return nil
	}
	d = subtitle.NormalizeFxDirective(d, style)
	return &d
}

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
			fmt.Fprintf(&b, "- %s\n", lines[i].Pri)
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
			fmt.Fprintf(&b, "- %s\n", lines[i].Pri)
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

func (l *Library) countFxBatches(cues []subtitle.Cue, cfg subtitle.FxConfig, model string, batchSize int) (total, uncached int) {
	lines := fxAILines(cues)
	for _, r := range fxBatchRanges(len(lines), batchSize) {
		total++
		if _, ok := l.fxCachedBatch(fxBatchKey(cfg, model, fxBatchBody(lines, r[0], r[1]))); !ok {
			uncached++
		}
	}
	return total, uncached
}

func (l *Library) cachedFxNotesForCues(cues []subtitle.Cue, cfg subtitle.FxConfig, model string, batchSize int) map[int]subtitle.FxNote {
	lines := fxAILines(cues)
	out := map[int]subtitle.FxNote{}
	for _, r := range fxBatchRanges(len(lines), batchSize) {
		notes, ok := l.fxCachedBatch(fxBatchKey(cfg, model, fxBatchBody(lines, r[0], r[1])))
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

// fxAIItem is one raw cue entry from the model, before validation.
type fxAIItem struct {
	I        int                   `json:"i"`
	Type     string                `json:"type"`
	Tone     string                `json:"tone"`
	Keywords []string              `json:"keywords"`
	KW2      []string              `json:"kw2"`
	Emphasis int                   `json:"emphasis"`
	Fx       *subtitle.FxDirective `json:"fx"`
	Tags     string                `json:"tags"`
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

// parseFxReply accepts either {"mood":..,"cues":[..]} or a bare array.
func parseFxReply(reply string, raw bool) (string, []fxAIItem, error) {
	if raw {
		reply = fixASSBackslashes(reply)
	}
	trim := strings.TrimSpace(reply)
	if objStart, objEnd := strings.Index(trim, "{"), strings.LastIndex(trim, "}"); objStart >= 0 && objEnd > objStart &&
		(strings.Index(trim, "[") < 0 || objStart < strings.Index(trim, "[")) {
		var obj struct {
			Mood string     `json:"mood"`
			Cues []fxAIItem `json:"cues"`
		}
		if err := json.Unmarshal([]byte(trim[objStart:objEnd+1]), &obj); err == nil {
			if obj.Cues == nil {
				obj.Cues = []fxAIItem{}
			}
			return strings.ToLower(strings.TrimSpace(obj.Mood)), obj.Cues, nil
		}
	}
	match := jsonArrRe.FindString(trim)
	if match == "" {
		return "", nil, fmt.Errorf("AI 未返回 JSON")
	}
	var items []fxAIItem
	if err := json.Unmarshal([]byte(match), &items); err != nil {
		return "", nil, err
	}
	return "", items, nil
}

// sanitizeBatchNotes turns raw model output (1-based "i") into safe 0-based notes. Every field is checked against
// an enum, a numeric range or the real cue text, so nothing hallucinated or unsafe can reach the renderer.
func sanitizeBatchNotes(items []fxAIItem, lines []fxAILine, cfg subtitle.FxConfig, mood string) []subtitle.FxNote {
	cfg = cfg.Normalize()
	clean := []subtitle.FxNote{}
	seen := map[int]bool{}
	moodDir := (*subtitle.FxDirective)(nil)
	if cfg.AIMode == subtitle.FxAIDirector {
		moodDir = moodDirective(mood, cfg.AIStyle)
	}
	for _, it := range items {
		idx := it.I - 1
		if idx < 0 || idx >= len(lines) || seen[idx] {
			continue
		}
		seen[idx] = true
		switch it.Type {
		case "dialogue", "song", "narration", "thought", "sfx", "title":
		default:
			it.Type = "dialogue"
		}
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
			Type:        it.Type,
			Tone:        it.Tone,
			Keywords:    cleanFxKeywords(it.Keywords, lines[idx].Pri),
			KeywordsSec: cleanFxKeywords(it.KW2, lines[idx].Sec),
			Emphasis:    it.Emphasis,
		}
		switch cfg.AIMode {
		case subtitle.FxAIDirector:
			if it.Fx != nil {
				d := subtitle.NormalizeFxDirective(*it.Fx, cfg.AIStyle)
				n.Dir = &d
			} else {
				n.Dir = moodDir
			}
		case subtitle.FxAIRaw:
			if strings.TrimSpace(it.Tags) != "" {
				dur := lines[idx].EndMs - lines[idx].StartMs
				if tags, err := subtitle.SanitizeASSOverride(it.Tags, dur); err == nil {
					n.Raw = tags
				} else {
					n.RawErr = err.Error()
				}
			}
		}
		clean = append(clean, n)
	}
	if moodDir != nil {
		for idx := range lines {
			if !seen[idx] {
				clean = append(clean, subtitle.FxNote{Index: idx, Dir: moodDir})
			}
		}
	}
	return clean
}

func (l *Library) annotateFxBatch(ctx context.Context, aiCfg AIConfig, fxCfg subtitle.FxConfig, workTitle string, lines []fxAILine, s, e int) ([]subtitle.FxNote, error) {
	body := fxBatchBody(lines, s, e)
	key := fxBatchKey(fxCfg, aiCfg.Model, body)
	if notes, ok := l.fxCachedBatch(key); ok {
		job.Logf(ctx, job.LogDebug, "特效批次 %d–%d 命中缓存", s+1, e)
		return notes, nil
	}
	var user strings.Builder
	if workTitle != "" {
		fmt.Fprintf(&user, "作品：%s\n\n", workTitle)
	}
	user.WriteString(body)
	raw := fxCfg.Normalize().AIMode == subtitle.FxAIRaw

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		reply, err := chatWith(ctx, aiCfg, fxSystemPrompt(fxCfg), user.String(), chatOpts{JSON: true, MaxTokens: fxMaxTokens(e - s)})
		if err != nil {
			lastErr = err
			continue
		}
		mood, items, err := parseFxReply(reply, raw)
		if err != nil {
			lastErr = err
			job.Logf(ctx, job.LogWarn, "特效批次 %d–%d 第 %d 次解析失败：%v。回复开头：%s", s+1, e, attempt+1, err, logSnippet(reply))
			continue
		}
		clean := sanitizeBatchNotes(items, lines[s:e], fxCfg, mood)
		job.Logf(ctx, job.LogDebug, "特效批次 %d–%d：氛围 %s，AI 列出 %d/%d 句", s+1, e, firstNonEmptyStr(mood, "未给出"), len(items), e-s)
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
			notes, err := l.annotateFxBatch(ctx, cfg, fxCfg, w.Title, lines, r[0], r[1])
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
		if n.Dir != nil && (len(n.Keywords) > 0 || n.Type != "" || n.Tone != "") {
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
		return fmt.Sprintf("AI 导演：%d 句定制动效，其余按场景氛围", directed)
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
