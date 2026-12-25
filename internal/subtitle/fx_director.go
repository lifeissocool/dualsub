package subtitle

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// AI modes for FX subtitles.
const (
	FxAIAssist   = "assist"   // AI classifies (type / tone / keywords); program maps to effects
	FxAIDirector = "director" // AI picks per-cue effect parameters from a whitelist
	FxAIRaw      = "raw"      // experimental: AI writes ASS override tags, program validates strictly
)

// Director styles constrain how expressive the AI director may be.
const (
	FxStyleAuto      = "auto"
	FxStyleCinematic = "cinematic"
	FxStyleVariety   = "variety"
)

// FxDirective is the per-cue effect plan chosen by the AI director. Every field is optional; empty / zero values
// keep the preset's own setting. All values are validated by NormalizeFxDirective before rendering.
type FxDirective struct {
	Enter        string  `json:"enter,omitempty"`
	EnterMs      int     `json:"enterMs,omitempty"`
	Exit         string  `json:"exit,omitempty"`
	ExitMs       int     `json:"exitMs,omitempty"`
	Accent       string  `json:"accent,omitempty"`       // shake / pulse / flash
	Scale        int     `json:"scale,omitempty"`        // whole-line scale percent
	Color        string  `json:"color,omitempty"`        // primary line colour
	OutlineColor string  `json:"outlineColor,omitempty"` // 花字描边色
	Outline      float64 `json:"outline,omitempty"`
	Position     string  `json:"position,omitempty"` // bottom / top / center
	Rotate       int     `json:"rotate,omitempty"`   // static tilt in degrees
	PerChar      string  `json:"perChar,omitempty"`  // none / karaoke / rainbow
	Bold         bool    `json:"bold,omitempty"`
	KwColor      string  `json:"kwColor,omitempty"` // colour of this cue's keywords
	KwScale      int     `json:"kwScale,omitempty"` // keyword scale percent
	Glow         bool    `json:"glow,omitempty"`    // neon glow around the outline
}

var (
	fxEnterTypes = map[string]bool{"none": true, "fade": true, "rise": true, "drop": true, "slide-left": true, "slide-right": true,
		"pop": true, "bounce": true, "zoom-out": true, "spin-in": true, "blur": true, "typewriter": true}
	fxEnterCinematic = map[string]bool{"none": true, "fade": true, "rise": true, "blur": true, "typewriter": true}
	fxExitTypes      = map[string]bool{"none": true, "fade": true, "shrink": true, "blur": true, "zoom": true}
	fxAccentTypes    = map[string]bool{"none": true, "shake": true, "pulse": true, "flash": true, "jelly": true}
)

func normFxMode(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case FxAIAssist:
		return FxAIAssist
	case FxAIRaw:
		return FxAIRaw
	default:
		return FxAIDirector
	}
}

func normFxStyle(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case FxStyleCinematic:
		return FxStyleCinematic
	case FxStyleVariety:
		return FxStyleVariety
	default:
		return FxStyleAuto
	}
}

func validHexColor(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	c := normalizeColor(s, "")
	return c, c != ""
}

// NormalizeFxDirective clamps every field into its safe range. The cinematic style additionally strips the loud
// variety effects so a "克制" director can never produce spinning rainbow text.
func NormalizeFxDirective(d FxDirective, style string) FxDirective {
	style = normFxStyle(style)
	d.Enter = strings.ToLower(strings.TrimSpace(d.Enter))
	if d.Enter != "" && !fxEnterTypes[d.Enter] {
		d.Enter = "fade"
	}
	if style == FxStyleCinematic && d.Enter != "" && !fxEnterCinematic[d.Enter] {
		d.Enter = "fade"
	}
	if d.Enter != "" && d.Enter != "none" && d.EnterMs <= 0 {
		d.EnterMs = 200
	}
	d.EnterMs = clampInt(d.EnterMs, 0, 1200)

	d.Exit = strings.ToLower(strings.TrimSpace(d.Exit))
	if d.Exit != "" && !fxExitTypes[d.Exit] {
		d.Exit = "fade"
	}
	if style == FxStyleCinematic && (d.Exit == "shrink" || d.Exit == "zoom") {
		d.Exit = "fade"
	}
	if d.Exit != "" && d.Exit != "none" && d.ExitMs <= 0 {
		d.ExitMs = 150
	}
	d.ExitMs = clampInt(d.ExitMs, 0, 1000)

	d.Accent = strings.ToLower(strings.TrimSpace(d.Accent))
	if !fxAccentTypes[d.Accent] || d.Accent == "none" || style == FxStyleCinematic {
		d.Accent = ""
	}

	if d.Scale != 0 {
		lo, hi := 70, 170
		if style == FxStyleCinematic {
			lo, hi = 85, 115
		}
		d.Scale = clampInt(d.Scale, lo, hi)
	}
	if c, ok := validHexColor(d.Color); ok {
		d.Color = c
	} else {
		d.Color = ""
	}
	if c, ok := validHexColor(d.OutlineColor); ok {
		d.OutlineColor = c
	} else {
		d.OutlineColor = ""
	}
	if math.IsNaN(d.Outline) || math.IsInf(d.Outline, 0) {
		d.Outline = 0
	}
	d.Outline = clampFloat(d.Outline, 0, 8)

	switch strings.ToLower(strings.TrimSpace(d.Position)) {
	case "top", "center", "bottom":
		d.Position = strings.ToLower(strings.TrimSpace(d.Position))
	default:
		d.Position = ""
	}
	d.Rotate = clampInt(d.Rotate, -12, 12)
	if style == FxStyleCinematic {
		d.Rotate = 0
	}
	switch strings.ToLower(strings.TrimSpace(d.PerChar)) {
	case "karaoke", "rainbow", "none":
		d.PerChar = strings.ToLower(strings.TrimSpace(d.PerChar))
	default:
		d.PerChar = ""
	}
	if style == FxStyleCinematic && d.PerChar == "rainbow" {
		d.PerChar = ""
	}
	if c, ok := validHexColor(d.KwColor); ok {
		d.KwColor = c
	} else {
		d.KwColor = ""
	}
	if d.KwScale != 0 {
		hi := 160
		if style == FxStyleCinematic {
			hi = 120
		}
		d.KwScale = clampInt(d.KwScale, 100, hi)
	}
	if style == FxStyleCinematic {
		d.Glow = false
	}
	return d
}

// calmFade is the light default for cues the AI did not single out: a short fade whose length follows the mood.
func calmFade(mood string) (enterMs, exitMs int64) {
	switch mood {
	case "calm":
		return 200, 180
	case "suspense":
		return 260, 220
	case "romance":
		return 320, 280
	case "sad":
		return 380, 320
	case "comedy", "action", "variety":
		return 120, 100
	}
	return 150, 120
}

// ---- experimental raw ASS override validation ----

var (
	assColorTagRe = regexp.MustCompile(`^&H([0-9A-Fa-f]{6})&?$`)
	assAlphaTagRe = regexp.MustCompile(`^&H([0-9A-Fa-f]{2})&?$`)
)

// Tags allowed inside \t(...) and as plain static overrides.
var assAnimatable = map[string][2]float64{
	"fscx": {0, 400}, "fscy": {0, 400},
	"frz": {-720, 720}, "frx": {-720, 720}, "fry": {-720, 720},
	"blur": {0, 20}, "be": {0, 20},
	"bord": {0, 12}, "shad": {0, 12},
	"fs": {8, 150}, "fsp": {-20, 60},
}

var assColorTags = map[string]bool{"c": true, "1c": true, "2c": true, "3c": true, "4c": true}
var assAlphaTags = map[string]bool{"alpha": true, "1a": true, "2a": true, "3a": true, "4a": true}

const (
	maxRawTagLen    = 600
	maxRawTagTokens = 30
	maxRawTransform = 8
)

type assTag struct {
	name, val string
	paren     bool
}

func tokenizeASSTags(s string) ([]assTag, error) {
	var out []assTag
	i := 0
	for i < len(s) {
		if s[i] == ' ' {
			i++
			continue
		}
		if s[i] != '\\' {
			return nil, fmt.Errorf("标签必须以 \\ 开头")
		}
		i++
		start := i
		if i < len(s) && s[i] >= '1' && s[i] <= '4' {
			i++
		}
		for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
			i++
		}
		name := s[start:i]
		if name == "" {
			return nil, fmt.Errorf("空标签名")
		}
		if i < len(s) && s[i] == '(' {
			depth := 0
			j := i
			for ; j < len(s); j++ {
				if s[j] == '(' {
					depth++
				} else if s[j] == ')' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if j >= len(s) {
				return nil, fmt.Errorf("括号不匹配")
			}
			out = append(out, assTag{name: name, val: s[i+1 : j], paren: true})
			i = j + 1
			continue
		}
		j := i
		for j < len(s) && s[j] != '\\' {
			j++
		}
		out = append(out, assTag{name: name, val: strings.TrimSpace(s[i:j])})
		i = j
	}
	return out, nil
}

func parseNum(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("数值无效 %q", s)
	}
	return v, nil
}

func fmtNum(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

func splitTopLevel(s string) []string {
	var parts []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		}
	}
	return append(parts, s[last:])
}

func clampMs(v float64, dur int64) int64 {
	ms := int64(math.Round(v))
	if ms < 0 {
		ms = 0
	}
	if ms > dur {
		ms = dur
	}
	return ms
}

type rawCounter struct{ tokens, transforms int }

func sanitizeAnimatable(t assTag) (string, error) {
	if t.paren {
		return "", fmt.Errorf("\\%s 不接受括号参数", t.name)
	}
	if rng, ok := assAnimatable[t.name]; ok {
		v, err := parseNum(t.val)
		if err != nil {
			return "", err
		}
		return `\` + t.name + fmtNum(clampFloat(v, rng[0], rng[1])), nil
	}
	if assColorTags[t.name] {
		m := assColorTagRe.FindStringSubmatch(t.val)
		if m == nil {
			return "", fmt.Errorf("颜色格式无效 %q", t.val)
		}
		return `\` + t.name + "&H" + strings.ToUpper(m[1]) + "&", nil
	}
	if assAlphaTags[t.name] {
		m := assAlphaTagRe.FindStringSubmatch(t.val)
		if m == nil {
			return "", fmt.Errorf("透明度格式无效 %q", t.val)
		}
		return `\` + t.name + "&H" + strings.ToUpper(m[1]) + "&", nil
	}
	return "", fmt.Errorf("不支持的标签 \\%s", t.name)
}

func sanitizeTagList(s string, dur int64, allowStatic bool, cnt *rawCounter) (string, error) {
	tags, err := tokenizeASSTags(s)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, t := range tags {
		cnt.tokens++
		if cnt.tokens > maxRawTagTokens {
			return "", fmt.Errorf("标签数量超过 %d 个", maxRawTagTokens)
		}
		if !allowStatic {
			out, err := sanitizeAnimatable(t)
			if err != nil {
				return "", err
			}
			b.WriteString(out)
			continue
		}
		switch t.name {
		case "fad":
			p := splitTopLevel(t.val)
			if !t.paren || len(p) != 2 {
				return "", fmt.Errorf("\\fad 需要 2 个参数")
			}
			a, e1 := parseNum(p[0])
			c, e2 := parseNum(p[1])
			if e1 != nil || e2 != nil {
				return "", fmt.Errorf("\\fad 参数无效")
			}
			fmt.Fprintf(&b, `\fad(%d,%d)`, clampMs(a, dur/2), clampMs(c, dur/2))
		case "move":
			p := splitTopLevel(t.val)
			if !t.paren || (len(p) != 4 && len(p) != 6) {
				return "", fmt.Errorf("\\move 需要 4 或 6 个参数")
			}
			var v [6]float64
			for k := range p {
				n, err := parseNum(p[k])
				if err != nil {
					return "", err
				}
				v[k] = n
			}
			x1, y1 := clampFloat(v[0], -400, 2320), clampFloat(v[1], -400, 1480)
			x2, y2 := clampFloat(v[2], -400, 2320), clampFloat(v[3], -400, 1480)
			if len(p) == 6 {
				t1, t2 := clampMs(v[4], dur), clampMs(v[5], dur)
				if t2 < t1 {
					t1, t2 = t2, t1
				}
				fmt.Fprintf(&b, `\move(%s,%s,%s,%s,%d,%d)`, fmtNum(x1), fmtNum(y1), fmtNum(x2), fmtNum(y2), t1, t2)
			} else {
				fmt.Fprintf(&b, `\move(%s,%s,%s,%s)`, fmtNum(x1), fmtNum(y1), fmtNum(x2), fmtNum(y2))
			}
		case "pos":
			p := splitTopLevel(t.val)
			if !t.paren || len(p) != 2 {
				return "", fmt.Errorf("\\pos 需要 2 个参数")
			}
			x, e1 := parseNum(p[0])
			y, e2 := parseNum(p[1])
			if e1 != nil || e2 != nil {
				return "", fmt.Errorf("\\pos 参数无效")
			}
			fmt.Fprintf(&b, `\pos(%s,%s)`, fmtNum(clampFloat(x, 0, 1920)), fmtNum(clampFloat(y, 0, 1080)))
		case "an":
			v, err := parseNum(t.val)
			if err != nil || t.paren || v < 1 || v > 9 {
				return "", fmt.Errorf("\\an 只能是 1–9")
			}
			fmt.Fprintf(&b, `\an%d`, int(v))
		case "b", "i":
			if t.paren || (t.val != "0" && t.val != "1") {
				return "", fmt.Errorf("\\%s 只能是 0 或 1", t.name)
			}
			b.WriteString(`\` + t.name + t.val)
		case "t":
			cnt.transforms++
			if cnt.transforms > maxRawTransform {
				return "", fmt.Errorf("\\t 超过 %d 个", maxRawTransform)
			}
			if !t.paren {
				return "", fmt.Errorf("\\t 需要括号参数")
			}
			p := splitTopLevel(t.val)
			inner := strings.TrimSpace(p[len(p)-1])
			nums := p[:len(p)-1]
			if len(nums) > 3 || len(nums) == 0 && inner == "" {
				return "", fmt.Errorf("\\t 参数无效")
			}
			var vals []float64
			for _, n := range nums {
				v, err := parseNum(n)
				if err != nil {
					return "", err
				}
				vals = append(vals, v)
			}
			body, err := sanitizeTagList(inner, dur, false, cnt)
			if err != nil {
				return "", err
			}
			if body == "" {
				return "", fmt.Errorf("\\t 内没有标签")
			}
			switch len(vals) {
			case 0:
				fmt.Fprintf(&b, `\t(%s)`, body)
			case 1:
				fmt.Fprintf(&b, `\t(%s,%s)`, fmtNum(clampFloat(vals[0], 0.1, 5)), body)
			case 2:
				t1, t2 := clampMs(vals[0], dur), clampMs(vals[1], dur)
				if t2 < t1 {
					t1, t2 = t2, t1
				}
				fmt.Fprintf(&b, `\t(%d,%d,%s)`, t1, t2, body)
			case 3:
				t1, t2 := clampMs(vals[0], dur), clampMs(vals[1], dur)
				if t2 < t1 {
					t1, t2 = t2, t1
				}
				fmt.Fprintf(&b, `\t(%d,%d,%s,%s)`, t1, t2, fmtNum(clampFloat(vals[2], 0.1, 5)), body)
			}
		default:
			out, err := sanitizeAnimatable(t)
			if err != nil {
				return "", err
			}
			b.WriteString(out)
		}
	}
	return b.String(), nil
}

// SanitizeASSOverride validates an AI-written ASS override block for one cue of durMs and rebuilds it from parsed
// tokens. Only a whitelist of tags is accepted (no drawing \p, no \clip, no \k, no \org), numbers are clamped,
// times are clamped into the cue, and the total size / tag count / \t count are bounded. Any violation rejects the
// whole block so the caller can fall back to the preset rendering.
func SanitizeASSOverride(raw string, durMs int64) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("空标签")
	}
	if len(s) > maxRawTagLen {
		return "", fmt.Errorf("标签过长")
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		s = s[1 : len(s)-1]
	}
	if strings.ContainsAny(s, "{}\n\r") {
		return "", fmt.Errorf("只允许一个标签块")
	}
	if durMs <= 0 {
		durMs = 2000
	}
	var cnt rawCounter
	out, err := sanitizeTagList(s, durMs, true, &cnt)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", fmt.Errorf("没有有效标签")
	}
	return "{" + out + "}", nil
}

// ---- shared per-cue plan ----

// cueFx is the fully resolved rendering plan for one cue; RenderFx and BuildFxPreview both use it so the CSS
// preview and the ASS output never disagree.
type cueFx struct {
	fxResolved
	Dur        int64
	Style      string
	Align      int
	Enter      string
	EnterMs    int64
	Exit       string
	ExitMs     int64
	Accent     string
	Scale      int
	Bold       bool
	Alpha      string
	Color      string // primary colour override ("" = preset)
	OutColor   string // outline colour override
	Outline    float64
	Rotate     int
	PerCharPri string // none / karaoke / highlight / rainbow
	PerCharSec string
	Directed   bool
	RawTags    string
	KwColor    string
	KwScale    int
	Glow       bool
	Calm       bool // plain cue under AI: light fade only
}

var rainbowPalette = []string{"#FF5A5A", "#FFB347", "#FFE066", "#5CE07A", "#4FC3FF", "#B57BFF"}

func computeCueFx(idx int, pri, sec string, dur int64, notes map[int]FxNote, cfg FxConfig) cueFx {
	note := resolveNote(idx, pri, sec, notes, cfg)
	fx := cueFx{fxResolved: note, Dur: dur, Scale: 100, Align: positionAlign(cfg.Base.Position)}
	toneOn := cfg.Emphasis.Enabled && cfg.Emphasis.ToneStyle

	switch note.LineType {
	case "song":
		fx.Style = "Song"
	case "narration":
		fx.Style = "Narration"
	case "thought":
		fx.Style = "Thought"
	case "sfx":
		fx.Style = "SFX"
	case "title":
		fx.Style = "Title"
		fx.Align = 5
	default:
		fx.Style = "Primary"
	}
	if pri == "" && sec != "" {
		fx.Style = "Secondary"
	}

	fx.Enter, fx.EnterMs = cfg.Enter.Type, int64(cfg.Enter.Ms)
	fx.Exit, fx.ExitMs = cfg.Exit.Type, int64(cfg.Exit.Ms)
	if toneOn {
		fx.Scale = toneScale(note.Tone)
		fx.Bold = note.Tone == "shout"
		switch note.Tone {
		case "whisper":
			fx.Alpha = "45"
		case "sad":
			fx.Alpha = "30"
		}
	}

	n, hasNote := notes[idx]
	mode := normFxMode(cfg.AIMode)
	directed := cfg.UseAI && mode == FxAIDirector && hasNote && n.Dir != nil
	if !directed {
		fx.Enter, fx.EnterMs, fx.Exit, fx.ExitMs = toneAnimation(cfg, note.LineType, note.Tone, fx.Enter, fx.EnterMs, fx.Exit, fx.ExitMs)
		loud := note.Tone == "shout" || note.Tone == "excited" || note.Emphasis >= 2
		if cfg.Accent != "" && cfg.Accent != "none" && loud && (note.LineType == "dialogue" || note.LineType == "narration") {
			fx.Accent = cfg.Accent
		}
	}

	pcPri := "none"
	if cfg.PerChar.Type != "none" && (cfg.PerChar.Target == "primary" || cfg.PerChar.Target == "both" || (cfg.PerChar.Target == "song" && note.LineType == "song")) {
		pcPri = cfg.PerChar.Type
	}
	pcSec := "none"
	if cfg.PerChar.Type != "none" && cfg.PerChar.Target == "both" {
		pcSec = cfg.PerChar.Type
	}

	if directed {
		d := NormalizeFxDirective(*n.Dir, cfg.AIStyle)
		fx.Directed = true
		if d.Enter != "" {
			fx.Enter, fx.EnterMs = d.Enter, int64(d.EnterMs)
		}
		if d.Exit != "" {
			fx.Exit, fx.ExitMs = d.Exit, int64(d.ExitMs)
		}
		fx.Accent = d.Accent
		if d.Scale > 0 {
			fx.Scale = d.Scale
		}
		fx.Color = d.Color
		fx.OutColor = d.OutlineColor
		fx.Outline = d.Outline
		if d.Position != "" && note.LineType != "title" {
			fx.Align = positionAlign(d.Position)
		}
		fx.Rotate = d.Rotate
		if d.Bold {
			fx.Bold = true
		}
		if d.PerChar != "" {
			pcPri = d.PerChar
		}
	}
	if directed {
		d := NormalizeFxDirective(*n.Dir, cfg.AIStyle)
		fx.KwColor, fx.KwScale, fx.Glow = d.KwColor, d.KwScale, d.Glow
	}
	if cfg.UseAI && mode == FxAIRaw && hasNote && n.Raw != "" {
		if tags, err := SanitizeASSOverride(n.Raw, dur); err == nil {
			fx.RawTags = tags
		}
	}
	if cfg.UseAI && !directed && fx.RawTags == "" && note.LineType == "dialogue" && note.Tone == "normal" &&
		note.Emphasis == 0 && len(note.Keywords) == 0 && len(note.KeywordsSec) == 0 {
		mood := ""
		if hasNote {
			mood = n.Mood
		}
		in, out := calmFade(mood)
		fx.Calm = true
		fx.Enter, fx.EnterMs, fx.Exit, fx.ExitMs = "fade", in, "fade", out
		fx.Accent, fx.Scale, fx.Bold = "", 100, false
	}

	if note.LineType == "title" && fx.Enter == "none" {
		fx.Enter, fx.EnterMs = "fade", 300
	}
	if fx.Enter == "none" {
		fx.EnterMs = 0
	}
	if fx.Exit == "none" {
		fx.ExitMs = 0
	}
	half := dur / 2
	if total := fx.EnterMs + fx.ExitMs; total > half && total > 0 {
		fx.EnterMs = fx.EnterMs * half / total
		fx.ExitMs = half - fx.EnterMs
	}

	tooFast := func(text string) bool {
		units := splitKaraokeUnits(text)
		return len(units) == 0 || dur/int64(len(units)) < 40
	}
	if fx.Enter == "typewriter" && pri != "" && tooFast(pri) {
		fx.Enter = "fade"
		if fx.EnterMs == 0 {
			fx.EnterMs = min64(150, half)
		}
	}
	if (pcPri == "karaoke" || pcPri == "highlight") && (pri == "" || tooFast(pri)) {
		pcPri = "none"
	}
	if (pcSec == "karaoke" || pcSec == "highlight") && (sec == "" || tooFast(sec)) {
		pcSec = "none"
	}
	fx.PerCharPri, fx.PerCharSec = pcPri, pcSec

	if fx.Accent != "" && fx.EnterMs+80+260 > dur-fx.ExitMs {
		fx.Accent = ""
	}
	return fx
}

func enterFades(t string) bool {
	switch t {
	case "fade", "rise", "drop", "slide-left", "slide-right", "spin-in", "zoom-out", "blur":
		return true
	}
	return false
}

func scaleTag(s int) string { return fmt.Sprintf(`\fscx%d\fscy%d`, s, s) }

// buildCueHeadTags renders the line-level override block (entrance, exit, accent and static styling).
func buildCueHeadTags(fx cueFx, cfg FxConfig, layerOffset int) string {
	if fx.RawTags != "" {
		return fx.RawTags
	}
	var tags strings.Builder
	S := fx.Scale
	if S <= 0 {
		S = 100
	}
	fadeIn := int64(0)
	if enterFades(fx.Enter) {
		fadeIn = fx.EnterMs
	} else if fx.Enter == "bounce" {
		fadeIn = min64(fx.EnterMs/2, 120)
	}
	fadeOut := int64(0)
	switch fx.Exit {
	case "fade", "shrink", "blur", "zoom":
		fadeOut = fx.ExitMs
	}
	if fadeIn > 0 || fadeOut > 0 {
		fmt.Fprintf(&tags, `\fad(%d,%d)`, fadeIn, fadeOut)
	}

	ms := fx.EnterMs
	scaled := false
	if ms > 0 {
		x, y := anchorCoords(fx.Align, cfg.Base.MarginV, layerOffset)
		switch fx.Enter {
		case "rise", "drop":
			dy := 26
			if fx.Enter == "drop" {
				dy = -40
			}
			if fx.Align == 8 {
				dy = -dy
			}
			fmt.Fprintf(&tags, `\an%d\move(%d,%d,%d,%d,0,%d)`, fx.Align, x, y+dy, x, y, ms)
		case "slide-left", "slide-right":
			dx := 240
			if fx.Enter == "slide-right" {
				dx = -240
			}
			fmt.Fprintf(&tags, `\an%d\move(%d,%d,%d,%d,0,%d)`, fx.Align, x+dx, y, x, y, ms)
		case "pop":
			t1 := max64(ms*65/100, 1)
			fmt.Fprintf(&tags, `%s\t(0,%d,%s)\t(%d,%d,%s)`, scaleTag(S*80/100), t1, scaleTag(S*106/100), t1, ms, scaleTag(S))
			scaled = true
		case "bounce":
			a, c := max64(ms*45/100, 1), max64(ms*75/100, 2)
			fmt.Fprintf(&tags, `%s\t(0,%d,%s)\t(%d,%d,%s)\t(%d,%d,%s)`, scaleTag(S*40/100), a, scaleTag(S*118/100), a, c, scaleTag(S*92/100), c, ms, scaleTag(S))
			scaled = true
		case "zoom-out":
			fmt.Fprintf(&tags, `%s\t(0,%d,%s)`, scaleTag(S*170/100), ms, scaleTag(S))
			scaled = true
		case "spin-in":
			fmt.Fprintf(&tags, `\frz%d\t(0,%d,\frz%d)`, fx.Rotate-25, ms, fx.Rotate)
		case "blur":
			fmt.Fprintf(&tags, `\blur6\t(0,%d,\blur0)`, ms)
		}
	}
	if !scaled && S != 100 {
		tags.WriteString(scaleTag(S))
	}
	if fx.Rotate != 0 && fx.Enter != "spin-in" {
		fmt.Fprintf(&tags, `\frz%d`, fx.Rotate)
	}
	if fx.Bold {
		tags.WriteString(`\b1`)
	}
	if fx.Alpha != "" {
		fmt.Fprintf(&tags, `\alpha&H%s&`, fx.Alpha)
	}
	if fx.Color != "" {
		fmt.Fprintf(&tags, `\1c%s`, assColor(fx.Color))
	}
	if fx.OutColor != "" {
		fmt.Fprintf(&tags, `\3c%s`, assColor(fx.OutColor))
	}
	if fx.Outline > 0 {
		fmt.Fprintf(&tags, `\bord%s`, fmtNum(fx.Outline))
	}
	if fx.Glow {
		if fx.OutColor == "" {
			glow := fx.Color
			if glow == "" {
				glow = "#4FC3FF"
			}
			fmt.Fprintf(&tags, `\3c%s`, assColor(glow))
		}
		if fx.Outline <= 0 {
			tags.WriteString(`\bord4`)
		}
		tags.WriteString(`\blur4`)
	}
	if fx.LineType == "thought" && fx.Enter != "blur" {
		tags.WriteString(`\blur0.8`)
	}

	if fx.Accent != "" {
		t0 := fx.EnterMs + 80
		switch fx.Accent {
		case "shake":
			r := fx.Rotate
			fmt.Fprintf(&tags, `\t(%d,%d,\frz%d)\t(%d,%d,\frz%d)\t(%d,%d,\frz%d)\t(%d,%d,\frz%d)`,
				t0, t0+60, r+5, t0+60, t0+120, r-5, t0+120, t0+180, r+3, t0+180, t0+240, r)
		case "pulse":
			fmt.Fprintf(&tags, `\t(%d,%d,%s)\t(%d,%d,%s)`, t0, t0+120, scaleTag(S*112/100), t0+120, t0+260, scaleTag(S))
		case "jelly":
			fmt.Fprintf(&tags, `\t(%d,%d,\fscx%d\fscy%d)\t(%d,%d,\fscx%d\fscy%d)\t(%d,%d,%s)`,
				t0, t0+90, S*116/100, S*88/100, t0+90, t0+180, S*92/100, S*110/100, t0+180, t0+280, scaleTag(S))
		case "flash":
			base := fx.Color
			if base == "" {
				base = cfg.Base.PrimaryColor
			}
			fmt.Fprintf(&tags, `\t(%d,%d,\1c&H00FFFFFF)\t(%d,%d,\1c%s)`, t0, t0+80, t0+80, t0+240, assColor(base))
		}
	}
	if fx.ExitMs > 0 {
		switch fx.Exit {
		case "shrink":
			fmt.Fprintf(&tags, `\t(%d,%d,%s)`, fx.Dur-fx.ExitMs, fx.Dur, scaleTag(S*10/100))
		case "zoom":
			fmt.Fprintf(&tags, `\t(%d,%d,%s)`, fx.Dur-fx.ExitMs, fx.Dur, scaleTag(S*145/100))
		case "blur":
			fmt.Fprintf(&tags, `\t(%d,%d,\blur10)`, fx.Dur-fx.ExitMs, fx.Dur)
		}
	}
	if tags.Len() == 0 {
		return ""
	}
	return "{" + tags.String() + "}"
}

// renderCueLine renders the text of one line (primary or secondary) with per-char effects or keyword spans.
func renderCueLine(raw string, primary bool, fx cueFx, cfg FxConfig) string {
	if raw == "" {
		return ""
	}
	baseColor, baseBold := cfg.Base.PrimaryColor, cfg.Base.PrimaryBold || fx.Bold
	mode, keywords := fx.PerCharPri, fx.Keywords
	if !primary {
		baseColor, baseBold = cfg.Base.SecondaryColor, cfg.Base.SecondaryBold
		mode, keywords = fx.PerCharSec, fx.KeywordsSec
	} else if fx.Color != "" {
		baseColor = fx.Color
	}
	emp := cfg.Emphasis
	if primary && (fx.KwColor != "" || fx.KwScale > 0) {
		emp.Enabled = true
		if fx.KwColor != "" {
			emp.KeywordColor = fx.KwColor
		}
		if fx.KwScale > 0 {
			emp.KeywordScale = fx.KwScale
		}
	}
	if fx.Emphasis >= 2 {
		emp.KeywordScale = clampInt(emp.KeywordScale+10, 100, 160)
		emp.KeywordBold = true
	}
	S := fx.Scale
	if S <= 0 {
		S = 100
	}

	var prefix string
	if !primary && fx.Style != "Secondary" {
		secSize := cfg.Base.FontSize - 4
		if secSize < 12 {
			secSize = 12
		}
		bTag := `\b0`
		if baseBold {
			bTag = `\b1`
		}
		prefix = fmt.Sprintf(`{\fs%d%s\c%s}`, secSize, bTag, assColor(baseColor))
	} else if primary && cfg.PerChar.Type != "none" && mode != "karaoke" && mode != "highlight" && fx.Color == "" {
		// Style PrimaryColour was swapped for karaoke; restore normal primary color on non-karaoke lines.
		prefix = fmt.Sprintf(`{\c%s}`, assColor(baseColor))
	}

	switch mode {
	case "karaoke", "highlight":
		units := splitKaraokeUnits(raw)
		totalCs := fx.Dur / 10
		if totalCs < int64(len(units)) {
			totalCs = int64(len(units))
		}
		tag := `\kf`
		if mode == "highlight" {
			tag = `\k`
		}
		var sb strings.Builder
		sb.WriteString(prefix)
		// \k sweeps from SecondaryColour to PrimaryColour: set both explicitly so it works regardless of style.
		fmt.Fprintf(&sb, `{\1c%s\2c%s}`, assColor(cfg.PerChar.HighlightColor), assColor(baseColor))
		usedCs := int64(0)
		for i, u := range units {
			if u == "\n" {
				sb.WriteString(`\N`)
				continue
			}
			cs := totalCs / int64(len(units))
			if i == len(units)-1 && totalCs > usedCs {
				cs = totalCs - usedCs
			}
			if cs < 1 {
				cs = 1
			}
			usedCs += cs
			fmt.Fprintf(&sb, "{%s%d}%s", tag, cs, assEscapeText(u))
		}
		return sb.String()
	case "rainbow":
		var sb strings.Builder
		sb.WriteString(prefix)
		k := 0
		for _, u := range splitKaraokeUnits(raw) {
			if u == "\n" {
				sb.WriteString(`\N`)
				continue
			}
			if strings.TrimSpace(u) == "" {
				sb.WriteString(assEscapeText(u))
				continue
			}
			fmt.Fprintf(&sb, `{\1c%s}%s`, assColor(rainbowPalette[k%len(rainbowPalette)]), assEscapeText(u))
			k++
		}
		return sb.String()
	}

	if fx.Enter == "typewriter" && primary {
		units := splitKaraokeUnits(raw)
		revealDur := fx.Dur * 65 / 100
		if fx.EnterMs > 0 && int64(len(units))*fx.EnterMs/4 < revealDur {
			revealDur = min64(revealDur, max64(fx.EnterMs*2, int64(len(units))*45))
		}
		step := revealDur / int64(maxInt(1, len(units)))
		if step < 30 {
			step = 30
		}
		var sb strings.Builder
		sb.WriteString(prefix)
		for i, u := range units {
			if u == "\n" {
				sb.WriteString(`\N`)
				continue
			}
			t0 := int64(i) * step
			fmt.Fprintf(&sb, `{\alpha&HFF&\t(%d,%d,\alpha&H00&)}%s`, t0, t0+step, assEscapeText(u))
		}
		return sb.String()
	}
	return prefix + applyKeywordsASS(raw, keywords, baseColor, baseBold, emp, S)
}
