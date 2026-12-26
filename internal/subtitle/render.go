package subtitle

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Render preview: turn a finished subtitle file (ASS/SSA, SRT, VTT) into cues a browser can draw approximately,
// including the common ASS styles and override tags produced by this program and by typical fansub files.

type RenderStyle struct {
	Font           string  `json:"font"`
	Size           float64 `json:"size"` // in PlayRes units
	Color          string  `json:"color"`
	SecondaryColor string  `json:"secondaryColor,omitempty"`
	Alpha          float64 `json:"alpha"` // 0 transparent .. 1 opaque
	OutlineColor   string  `json:"outlineColor"`
	OutlineAlpha   float64 `json:"outlineAlpha"`
	BackColor      string  `json:"backColor"`
	BackAlpha      float64 `json:"backAlpha"`
	Bold           bool    `json:"bold"`
	Italic         bool    `json:"italic"`
	Spacing        float64 `json:"spacing"`
	ScaleX         float64 `json:"scaleX"`
	ScaleY         float64 `json:"scaleY"`
	Angle          float64 `json:"angle"`
	BorderStyle    int     `json:"borderStyle"`
	Outline        float64 `json:"outline"`
	Shadow         float64 `json:"shadow"`
	Align          int     `json:"align"`
	MarginL        int     `json:"marginL"`
	MarginR        int     `json:"marginR"`
	MarginV        int     `json:"marginV"`
}

type RenderSpan struct {
	Text   string        `json:"text"`
	Style  *RenderStyle  `json:"style,omitempty"` // only set when it differs from the event style
	Blur   float64       `json:"blur,omitempty"`
	Tweens []RenderTween `json:"tweens,omitempty"`
}

// RenderTween is one \t(...) animation applied to the following text.
type RenderTween struct {
	T1     int      `json:"t1"`
	T2     int      `json:"t2"`
	Alpha  *float64 `json:"alpha,omitempty"`
	ScaleX *float64 `json:"scaleX,omitempty"`
	ScaleY *float64 `json:"scaleY,omitempty"`
	Angle  *float64 `json:"angle,omitempty"`
	Blur   *float64 `json:"blur,omitempty"`
	Size   *float64 `json:"size,omitempty"`
	Color  string   `json:"color,omitempty"`
}

type RenderMove struct {
	X1 float64 `json:"x1"`
	Y1 float64 `json:"y1"`
	X2 float64 `json:"x2"`
	Y2 float64 `json:"y2"`
	T1 int     `json:"t1"`
	T2 int     `json:"t2"`
}

type RenderEvent struct {
	Layer   int          `json:"layer"`
	Style   RenderStyle  `json:"style"`
	Spans   []RenderSpan `json:"spans"`
	Pos     *[2]float64  `json:"pos,omitempty"`
	Move    *RenderMove  `json:"move,omitempty"`
	FadeIn  int          `json:"fadeIn"`
	FadeOut int          `json:"fadeOut"`
	Blur    float64      `json:"blur,omitempty"`
	Clip    *[4]float64  `json:"clip,omitempty"`
	K       []RenderKara `json:"k,omitempty"`
}

// RenderKara is a karaoke segment: the span index range it covers and when it starts filling (ms from cue start).
type RenderKara struct {
	From  int    `json:"from"`
	To    int    `json:"to"`
	At    int    `json:"at"`
	Color string `json:"color"`
}

type RenderCue struct {
	StartMs int64         `json:"startMs"`
	EndMs   int64         `json:"endMs"`
	Events  []RenderEvent `json:"events"`
}

type RenderDoc struct {
	Format   string      `json:"format"`
	PlayResX int         `json:"playResX"`
	PlayResY int         `json:"playResY"`
	Cues     []RenderCue `json:"cues"`
	Approx   bool        `json:"approx"` // true when some tags were ignored
}

var assColorRe = regexp.MustCompile(`(?i)&H([0-9A-F]{1,8})&?`)

// parseASSColor converts &HAABBGGRR to #RRGGBB and an alpha (0..1).
func parseASSColor(s string, defAlpha float64) (string, float64) {
	m := assColorRe.FindStringSubmatch(s)
	if m == nil {
		return "", defAlpha
	}
	v, err := strconv.ParseUint(m[1], 16, 64)
	if err != nil {
		return "", defAlpha
	}
	alpha := defAlpha
	if len(m[1]) > 6 {
		alpha = 1 - float64(v>>24)/255
	}
	r, g, b := v&0xFF, (v>>8)&0xFF, (v>>16)&0xFF
	return "#" + hex2(r) + hex2(g) + hex2(b), alpha
}

func hex2(v uint64) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[(v>>4)&0xF], digits[v&0xF]})
}

func defaultRenderStyle() RenderStyle {
	return RenderStyle{
		Font: "Arial", Size: 48, Color: "#FFFFFF", Alpha: 1,
		OutlineColor: "#000000", OutlineAlpha: 1, BackColor: "#000000", BackAlpha: 0.5,
		ScaleX: 100, ScaleY: 100, BorderStyle: 1, Outline: 2, Shadow: 1, Align: 2,
		MarginL: 20, MarginR: 20, MarginV: 20,
	}
}

// plainRenderStyle is used for SRT/VTT, following the library's subtitle style settings.
func plainRenderStyle(st Style) RenderStyle {
	st = st.Normalize()
	s := defaultRenderStyle()
	s.Font = "PingFang SC"
	s.Size = float64(st.FontSize) * 2 // style font size is meant for ~ a 1080p-ish player default
	s.Outline = 0
	if st.Outline {
		s.Outline = 2.4
	}
	s.Shadow = 0
	s.Bold = st.PrimaryBold
	if st.ColorEnabled {
		s.Color = st.PrimaryColor
	}
	s.MarginV = 40
	return s
}

// BuildRenderDoc parses a subtitle file for preview rendering.
func BuildRenderDoc(name, content string, st Style) RenderDoc {
	lower := strings.ToLower(name)
	content = strings.TrimPrefix(content, "\uFEFF")
	if strings.HasSuffix(lower, ".ass") || strings.HasSuffix(lower, ".ssa") || strings.Contains(content, "[Events]") {
		return buildASSRender(content)
	}
	cues := ParseSubtitle(name, content)
	doc := RenderDoc{Format: "srt", PlayResX: 1920, PlayResY: 1080, Cues: []RenderCue{}}
	if strings.HasSuffix(lower, ".vtt") {
		doc.Format = "vtt"
	}
	style := plainRenderStyle(st)
	for _, c := range cues {
		lines := strings.Split(strings.ReplaceAll(c.Text, "\r", ""), "\n")
		var spans []RenderSpan
		for i, ln := range lines {
			if i > 0 {
				spans = append(spans, RenderSpan{Text: "\n"})
			}
			spans = append(spans, RenderSpan{Text: ln})
		}
		if len(lines) == 2 && st.ColorEnabled {
			sec := style
			sec.Color = st.SecondaryColor
			sec.Bold = st.SecondaryBold
			if len(spans) >= 3 {
				spans[2].Style = &sec
			}
		}
		doc.Cues = append(doc.Cues, RenderCue{StartMs: c.StartMs, EndMs: c.EndMs, Events: []RenderEvent{{Style: style, Spans: spans}}})
	}
	return doc
}

func buildASSRender(content string) RenderDoc {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	doc := RenderDoc{Format: "ass", PlayResX: 0, PlayResY: 0, Cues: []RenderCue{}}
	styles := map[string]RenderStyle{}
	section := ""
	var styleFormat, eventFormat []string
	ssa := false
	type rawEvent struct {
		start, end int64
		layer      int
		style      string
		ml, mr, mv int
		text       string
	}
	var events []rawEvent
	for _, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, ";") {
			continue
		}
		if strings.HasPrefix(trim, "[") {
			section = strings.ToLower(trim)
			if section == "[v4 styles]" {
				ssa = true
			}
			continue
		}
		key, val, ok := strings.Cut(trim, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch section {
		case "[script info]":
			switch key {
			case "playresx":
				doc.PlayResX, _ = strconv.Atoi(val)
			case "playresy":
				doc.PlayResY, _ = strconv.Atoi(val)
			}
		case "[v4+ styles]", "[v4 styles]":
			if key == "format" {
				styleFormat = lowerFields(splitCSV(val))
				continue
			}
			if key != "style" {
				continue
			}
			f := splitCSV(val)
			get := func(name string) string {
				for i, n := range styleFormat {
					if n == name && i < len(f) {
						return f[i]
					}
				}
				return ""
			}
			st := defaultRenderStyle()
			if v := get("fontname"); v != "" {
				st.Font = v
			}
			st.Size = atofOr(get("fontsize"), st.Size)
			if c, a := parseASSColor(get("primarycolour"), 1); c != "" {
				st.Color, st.Alpha = c, a
			}
			if c, _ := parseASSColor(get("secondarycolour"), 1); c != "" {
				st.SecondaryColor = c
			}
			if c, a := parseASSColor(get("outlinecolour"), 1); c != "" {
				st.OutlineColor, st.OutlineAlpha = c, a
			}
			if c, a := parseASSColor(get("backcolour"), 0.5); c != "" {
				st.BackColor, st.BackAlpha = c, a
			}
			st.Bold = atoiOr(get("bold"), 0) != 0
			st.Italic = atoiOr(get("italic"), 0) != 0
			st.Spacing = atofOr(get("spacing"), 0)
			st.ScaleX = atofOr(get("scalex"), 100)
			st.ScaleY = atofOr(get("scaley"), 100)
			st.Angle = atofOr(get("angle"), 0)
			st.BorderStyle = atoiOr(get("borderstyle"), 1)
			st.Outline = atofOr(get("outline"), 2)
			st.Shadow = atofOr(get("shadow"), 0)
			al := atoiOr(get("alignment"), 2)
			if ssa {
				al = ssaAlign(al)
			}
			if al >= 1 && al <= 9 {
				st.Align = al
			}
			st.MarginL = atoiOr(get("marginl"), 20)
			st.MarginR = atoiOr(get("marginr"), 20)
			st.MarginV = atoiOr(get("marginv"), 20)
			styles[strings.ToLower(get("name"))] = st
		case "[events]":
			if key == "format" {
				eventFormat = lowerFields(splitCSV(val))
				continue
			}
			if key != "dialogue" {
				continue
			}
			if len(eventFormat) == 0 {
				eventFormat = []string{"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text"}
			}
			f := splitASSFields(val, len(eventFormat))
			get := func(name string) string {
				for i, n := range eventFormat {
					if n == name && i < len(f) {
						return strings.TrimSpace(f[i])
					}
				}
				return ""
			}
			start, ok1 := parseASSTime(get("start"))
			end, ok2 := parseASSTime(get("end"))
			if !ok1 || !ok2 || end <= start {
				continue
			}
			layer := get("layer")
			if layer == "" {
				layer = get("marked")
			}
			events = append(events, rawEvent{start: start, end: end, layer: atoiOr(strings.TrimPrefix(layer, "Marked="), 0),
				style: get("style"), ml: atoiOr(get("marginl"), 0), mr: atoiOr(get("marginr"), 0), mv: atoiOr(get("marginv"), 0), text: get("text")})
		}
	}
	if doc.PlayResX <= 0 || doc.PlayResY <= 0 {
		// libass defaults when PlayRes is missing
		doc.PlayResX, doc.PlayResY = 384, 288
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].start < events[j].start })
	for _, ev := range events {
		base, ok := styles[strings.ToLower(ev.style)]
		if !ok {
			base = defaultRenderStyle()
			if s, ok := styles["default"]; ok {
				base = s
			}
		}
		if ev.ml > 0 {
			base.MarginL = ev.ml
		}
		if ev.mr > 0 {
			base.MarginR = ev.mr
		}
		if ev.mv > 0 {
			base.MarginV = ev.mv
		}
		re, approx := parseASSEvent(ev.text, base, ev.end-ev.start)
		re.Layer = ev.layer
		if approx {
			doc.Approx = true
		}
		if len(re.Spans) == 0 {
			continue
		}
		// merge into an existing cue with the same timing (e.g. primary + secondary lines of this program's output)
		if n := len(doc.Cues); n > 0 && doc.Cues[n-1].StartMs == ev.start && doc.Cues[n-1].EndMs == ev.end {
			doc.Cues[n-1].Events = append(doc.Cues[n-1].Events, re)
			continue
		}
		doc.Cues = append(doc.Cues, RenderCue{StartMs: ev.start, EndMs: ev.end, Events: []RenderEvent{re}})
	}
	return doc
}

func ssaAlign(a int) int {
	switch a {
	case 1, 2, 3:
		return a
	case 5, 6, 7:
		return a + 2
	case 9, 10, 11:
		return a - 4
	}
	return 2
}

func lowerFields(f []string) []string {
	for i := range f {
		f[i] = strings.ToLower(strings.TrimSpace(f[i]))
	}
	return f
}

func atoiOr(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return def
}

func atofOr(s string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return v
	}
	return def
}

var overrideRe = regexp.MustCompile(`\{[^}]*\}`)

// parseASSEvent applies the override tags of one Dialogue text on top of its style.
func parseASSEvent(text string, base RenderStyle, durMs int64) (RenderEvent, bool) {
	ev := RenderEvent{Style: base}
	cur := base
	curBlur := 0.0
	var curTweens []RenderTween
	approx := false
	secColor := "" // \2c, used as the "before" colour of karaoke
	var kara []struct {
		at, dur, span int
	}
	karaClock := 0
	flush := func(s string) {
		if s == "" {
			return
		}
		s = strings.ReplaceAll(s, `\N`, "\n")
		s = strings.ReplaceAll(s, `\n`, "\n")
		s = strings.ReplaceAll(s, `\h`, "\u00a0")
		sp := RenderSpan{Text: s, Blur: curBlur}
		cmp := cur
		cmp.Align = ev.Style.Align // alignment is stored on the event, not per span
		if cmp != ev.Style {
			c := cur
			sp.Style = &c
		}
		if len(curTweens) > 0 {
			sp.Tweens = append([]RenderTween(nil), curTweens...)
		}
		ev.Spans = append(ev.Spans, sp)
	}
	apply := func(block string) {
		for _, tag := range splitTags(block) {
			name, arg := tagName(tag)
			arg = strings.TrimSpace(arg)
			switch name {
			case "b":
				cur.Bold = arg != "" && arg != "0"
			case "i":
				cur.Italic = arg != "" && arg != "0"
			case "u", "s":
			case "fn":
				if arg != "" {
					cur.Font = arg
				}
			case "fs":
				if v := atofOr(arg, 0); v > 0 {
					cur.Size = v
					curTweens = dropTweenField(curTweens, "size")
				}
			case "fsp":
				cur.Spacing = atofOr(arg, 0)
			case "fscx":
				if v := atofOr(arg, 0); v > 0 {
					cur.ScaleX = v
					curTweens = dropTweenField(curTweens, "scaleX")
				}
			case "fscy":
				if v := atofOr(arg, 0); v > 0 {
					cur.ScaleY = v
					curTweens = dropTweenField(curTweens, "scaleY")
				}
			case "frz", "fr":
				cur.Angle = atofOr(arg, 0)
				curTweens = dropTweenField(curTweens, "angle")
			case "frx", "fry":
				if atofOr(arg, 0) != 0 {
					approx = true
				}
			case "c", "1c":
				if c, a := parseASSColor(arg, cur.Alpha); c != "" {
					cur.Color = c
					curTweens = dropTweenField(curTweens, "color")
					if strings.HasPrefix(strings.ToUpper(arg), "&H") && len(strings.Trim(arg, "&Hh")) > 6 {
						cur.Alpha = a
						curTweens = dropTweenField(curTweens, "alpha")
					}
				}
			case "2c":
				if c, _ := parseASSColor(arg, 1); c != "" {
					secColor = c
				}
			case "3c":
				if c, _ := parseASSColor(arg, cur.OutlineAlpha); c != "" {
					cur.OutlineColor = c
				}
			case "4c":
				if c, _ := parseASSColor(arg, cur.BackAlpha); c != "" {
					cur.BackColor = c
				}
			case "alpha":
				if a, ok := assAlpha(arg); ok {
					cur.Alpha, cur.OutlineAlpha, cur.BackAlpha = a, a, a
					curTweens = dropTweenField(curTweens, "alpha")
				}
			case "1a":
				if a, ok := assAlpha(arg); ok {
					cur.Alpha = a
					curTweens = dropTweenField(curTweens, "alpha")
				}
			case "3a":
				if a, ok := assAlpha(arg); ok {
					cur.OutlineAlpha = a
				}
			case "4a":
				if a, ok := assAlpha(arg); ok {
					cur.BackAlpha = a
				}
			case "bord":
				cur.Outline = atofOr(arg, cur.Outline)
			case "xbord", "ybord":
			case "shad":
				cur.Shadow = atofOr(arg, cur.Shadow)
			case "blur", "be":
				curBlur = atofOr(arg, 0)
				if curBlur > ev.Blur {
					ev.Blur = curBlur
				}
				curTweens = dropTweenField(curTweens, "blur")
			case "an":
				if v := atoiOr(arg, 0); v >= 1 && v <= 9 {
					ev.Style.Align = v
					cur.Align = v
				}
			case "a":
				if v := ssaAlign(atoiOr(arg, 0)); v >= 1 {
					ev.Style.Align = v
					cur.Align = v
				}
			case "pos":
				if x, y, ok := twoNums(arg); ok {
					ev.Pos = &[2]float64{x, y}
				}
			case "move":
				nums := numList(arg)
				if len(nums) >= 4 {
					mv := &RenderMove{X1: nums[0], Y1: nums[1], X2: nums[2], Y2: nums[3]}
					if len(nums) >= 6 {
						mv.T1, mv.T2 = int(nums[4]), int(nums[5])
					} else {
						mv.T2 = int(durMs)
					}
					ev.Move = mv
				}
			case "fad":
				nums := numList(arg)
				if len(nums) >= 2 {
					ev.FadeIn, ev.FadeOut = int(nums[0]), int(nums[1])
				}
			case "fade":
				nums := numList(arg)
				if len(nums) >= 7 {
					ev.FadeIn, ev.FadeOut = int(nums[5]), int(nums[6])
				}
			case "clip", "iclip":
				nums := numList(arg)
				if len(nums) == 4 {
					if name == "clip" {
						ev.Clip = &[4]float64{nums[0], nums[1], nums[2], nums[3]}
					} else {
						approx = true
					}
				} else {
					approx = true
				}
			case "k", "kf", "ko", "K":
				d := atoiOr(arg, 0) * 10
				kara = append(kara, struct{ at, dur, span int }{karaClock, d, len(ev.Spans)})
				karaClock += d
			case "r":
				cur = base
				curBlur = 0
				curTweens = nil
				if arg != "" {
					approx = true
				}
			case "t":
				tw, known := parseTween(arg, cur, curBlur, durMs)
				if !known {
					approx = true
				}
				if tweenUseful(tw) {
					curTweens = append(curTweens, tw)
				} else if known {
					approx = true
				}
			case "p", "pbo", "org", "fax", "fay", "q", "rnd":
				approx = true
			}
		}
	}
	last := 0
	for _, loc := range overrideRe.FindAllStringIndex(text, -1) {
		flush(text[last:loc[0]])
		apply(text[loc[0]+1 : loc[1]-1])
		last = loc[1]
	}
	flush(text[last:])
	for len(ev.Spans) > 0 && strings.TrimSpace(ev.Spans[0].Text) == "" {
		ev.Spans = ev.Spans[1:]
		for i := range kara {
			if kara[i].span > 0 {
				kara[i].span--
			}
		}
	}
	for len(ev.Spans) > 0 && strings.TrimSpace(ev.Spans[len(ev.Spans)-1].Text) == "" {
		ev.Spans = ev.Spans[:len(ev.Spans)-1]
	}
	if len(kara) > 0 {
		col := secColor
		if col == "" {
			col = base.SecondaryColor
		}
		if col == "" {
			col = base.Color
		}
		for i, k := range kara {
			from := k.span
			if from < 0 {
				from = 0
			}
			to := len(ev.Spans)
			if i+1 < len(kara) && kara[i+1].span > from {
				to = kara[i+1].span
			}
			ev.K = append(ev.K, RenderKara{From: from, To: to, At: k.at, Color: col})
		}
	}
	// the first span style may differ from the line style; keep the event style as the line's base
	return ev, approx
}

// splitTags splits an override block like \b1\c&H00FF00&\t(0,200,\fscx120) into tags.
func splitTags(block string) []string {
	var out []string
	i := 0
	for i < len(block) {
		j := strings.IndexByte(block[i:], '\\')
		if j < 0 {
			break
		}
		start := i + j + 1
		k := start
		depth := 0
		for k < len(block) {
			if block[k] == '(' {
				depth++
			} else if block[k] == ')' {
				depth--
			} else if block[k] == '\\' && depth <= 0 {
				break
			}
			k++
		}
		out = append(out, block[start:k])
		i = k
	}
	return out
}

// tagName splits "fscx120" into "fscx" and "120"; \t(...) keeps its parentheses content as the argument.
func tagName(tag string) (string, string) {
	tag = strings.TrimSpace(tag)
	// longest names first so "fscx" wins over "fs"
	names := []string{"fscx", "fscy", "xbord", "ybord", "alpha", "iclip", "fad", "fade", "move", "pos", "clip", "blur", "bord", "shad", "fsp", "frx", "fry", "frz", "fr", "fn", "fs", "1c", "2c", "3c", "4c", "1a", "2a", "3a", "4a", "an", "be", "kf", "ko", "fe", "b", "i", "u", "s", "c", "a", "k", "K", "r", "t", "p", "q"}
	for _, n := range names {
		if strings.HasPrefix(tag, n) {
			arg := strings.TrimSpace(tag[len(n):])
			if strings.HasPrefix(arg, "(") && strings.HasSuffix(arg, ")") {
				arg = arg[1 : len(arg)-1]
			}
			return n, arg
		}
	}
	return tag, ""
}

func parseTween(arg string, cur RenderStyle, curBlur float64, durMs int64) (RenderTween, bool) {
	i := strings.IndexByte(arg, '\\')
	if i < 0 {
		return RenderTween{}, false
	}
	head := strings.TrimSuffix(strings.TrimSpace(arg[:i]), ",")
	tags := arg[i:]
	nums := numList(head)
	t1, t2 := 0, int(durMs)
	switch len(nums) {
	case 0:
	case 1:
		// accel only; times default to the whole line
	case 2:
		t1, t2 = int(nums[0]), int(nums[1])
	default:
		t1, t2 = int(nums[0]), int(nums[1])
	}
	target := cur
	targetBlur := curBlur
	known := true
	for _, tag := range splitTags(tags) {
		name, val := tagName(tag)
		val = strings.TrimSpace(val)
		switch name {
		case "alpha", "1a":
			if a, ok := assAlpha(val); ok {
				target.Alpha = a
				if name == "alpha" {
					target.OutlineAlpha, target.BackAlpha = a, a
				}
			}
		case "fscx":
			if v := atofOr(val, 0); v > 0 {
				target.ScaleX = v
			}
		case "fscy":
			if v := atofOr(val, 0); v > 0 {
				target.ScaleY = v
			}
		case "frz", "fr":
			target.Angle = atofOr(val, 0)
		case "fs":
			if v := atofOr(val, 0); v > 0 {
				target.Size = v
			}
		case "c", "1c":
			if c, a := parseASSColor(val, target.Alpha); c != "" {
				target.Color = c
				if strings.HasPrefix(strings.ToUpper(val), "&H") && len(strings.Trim(val, "&Hh")) > 6 {
					target.Alpha = a
				}
			}
		case "blur", "be":
			targetBlur = atofOr(val, 0)
		case "3a", "4a", "bord", "shad", "3c", "4c":
			// accepted, but the preview keeps the starting outline
		default:
			known = false
		}
	}
	tw := RenderTween{T1: t1, T2: t2}
	if target.Alpha != cur.Alpha {
		a := target.Alpha
		tw.Alpha = &a
	}
	if target.ScaleX != cur.ScaleX {
		v := target.ScaleX
		tw.ScaleX = &v
	}
	if target.ScaleY != cur.ScaleY {
		v := target.ScaleY
		tw.ScaleY = &v
	}
	if target.Angle != cur.Angle {
		v := target.Angle
		tw.Angle = &v
	}
	if target.Size != cur.Size {
		v := target.Size
		tw.Size = &v
	}
	if target.Color != cur.Color {
		tw.Color = target.Color
	}
	if targetBlur != curBlur {
		v := targetBlur
		tw.Blur = &v
	}
	return tw, known
}

func tweenUseful(tw RenderTween) bool {
	return tw.Alpha != nil || tw.ScaleX != nil || tw.ScaleY != nil || tw.Angle != nil || tw.Blur != nil || tw.Size != nil || tw.Color != ""
}

func dropTweenField(tweens []RenderTween, field string) []RenderTween {
	if len(tweens) == 0 {
		return tweens
	}
	out := make([]RenderTween, 0, len(tweens))
	for _, tw := range tweens {
		switch field {
		case "alpha":
			tw.Alpha = nil
		case "scaleX":
			tw.ScaleX = nil
		case "scaleY":
			tw.ScaleY = nil
		case "angle":
			tw.Angle = nil
		case "blur":
			tw.Blur = nil
		case "size":
			tw.Size = nil
		case "color":
			tw.Color = ""
		}
		if tweenUseful(tw) {
			out = append(out, tw)
		}
	}
	return out
}

func assAlpha(arg string) (float64, bool) {
	arg = strings.TrimSpace(arg)
	arg = strings.TrimSuffix(strings.TrimPrefix(strings.ToUpper(arg), "&H"), "&")
	v, err := strconv.ParseUint(arg, 16, 16)
	if err != nil {
		return 0, false
	}
	return 1 - float64(v)/255, true
}

func numList(arg string) []float64 {
	var out []float64
	for _, p := range strings.Split(arg, ",") {
		if v, err := strconv.ParseFloat(strings.TrimSpace(p), 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func twoNums(arg string) (float64, float64, bool) {
	n := numList(arg)
	if len(n) < 2 {
		return 0, 0, false
	}
	return n[0], n[1], true
}
