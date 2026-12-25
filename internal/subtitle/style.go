package subtitle

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Style struct {
	Format         string `json:"format"`
	Order          string `json:"order"`
	ColorEnabled   bool   `json:"colorEnabled"`
	PrimaryColor   string `json:"primaryColor"`
	SecondaryColor string `json:"secondaryColor"`
	FontSize       int    `json:"fontSize"`
	PrimaryBold    bool   `json:"primaryBold"`
	SecondaryBold  bool   `json:"secondaryBold"`
	Outline        bool   `json:"outline"`
	Fade           bool   `json:"fade"`
	FadeMs         int    `json:"fadeMs"`
}

var hexColorRe = regexp.MustCompile(`(?i)^#[0-9a-f]{6}$`)

func DefaultStyle() Style {
	return Style{
		Format:         "srt",
		Order:          "primary-first",
		ColorEnabled:   false,
		PrimaryColor:   "#FFFFFF",
		SecondaryColor: "#FFE08A",
		FontSize:       22,
		PrimaryBold:    false,
		SecondaryBold:  false,
		Outline:        true,
		Fade:           false,
		FadeMs:         200,
	}
}

func (s Style) Normalize() Style {
	d := DefaultStyle()
	s.Format = strings.ToLower(strings.TrimSpace(s.Format))
	if s.Format != "ass" {
		s.Format = "srt"
	}
	s.Order = strings.ToLower(strings.TrimSpace(s.Order))
	if s.Order != "secondary-first" {
		s.Order = "primary-first"
	}
	s.PrimaryColor = normalizeColor(s.PrimaryColor, d.PrimaryColor)
	s.SecondaryColor = normalizeColor(s.SecondaryColor, d.SecondaryColor)
	if s.FontSize < 12 {
		s.FontSize = d.FontSize
	}
	if s.FontSize > 72 {
		s.FontSize = 72
	}
	if s.FadeMs <= 0 {
		s.FadeMs = d.FadeMs
	}
	if s.FadeMs < 50 {
		s.FadeMs = 50
	}
	if s.FadeMs > 1000 {
		s.FadeMs = 1000
	}
	return s
}

func (s Style) Extension() string {
	if s.Normalize().Format == "ass" {
		return ".ass"
	}
	return ".srt"
}

func (s Style) SecondaryFirst() bool {
	return s.Normalize().Order == "secondary-first"
}

func normalizeColor(v, fallback string) string {
	v = strings.TrimSpace(v)
	if hexColorRe.MatchString(v) {
		return strings.ToUpper(v)
	}
	return fallback
}

type styledPart struct {
	text    string
	primary bool
}

func cueParts(c Cue, style Style) []styledPart {
	primary := strings.TrimSpace(c.PrimaryText)
	secondary := strings.TrimSpace(c.SecondaryText)
	if primary == "" && secondary == "" {
		primary = strings.TrimSpace(c.Text)
	}
	parts := make([]styledPart, 0, 2)
	add := func(text string, isPrimary bool) {
		if text != "" {
			parts = append(parts, styledPart{text: text, primary: isPrimary})
		}
	}
	if style.SecondaryFirst() {
		add(secondary, false)
		add(primary, true)
		return parts
	}
	add(primary, true)
	add(secondary, false)
	return parts
}

func ApplySRTStyle(cues []Cue, style Style) []Cue {
	style = style.Normalize()
	out := make([]Cue, 0, len(cues))
	for _, c := range cues {
		parts := cueParts(c, style)
		if len(parts) == 0 {
			continue
		}
		lines := make([]string, 0, len(parts))
		for _, part := range parts {
			lines = append(lines, styleSRTLine(part.text, style, part.primary))
		}
		c.Text = strings.Join(lines, "\n")
		out = append(out, c)
	}
	return out
}

func styleSRTLine(text string, style Style, primary bool) string {
	if !style.ColorEnabled && !style.PrimaryBold && !style.SecondaryBold {
		return text
	}
	bold := style.PrimaryBold
	color := style.PrimaryColor
	if !primary {
		bold = style.SecondaryBold
		color = style.SecondaryColor
	}
	if bold {
		text = "<b>" + text + "</b>"
	}
	if style.ColorEnabled {
		text = `<font color="` + color + `">` + text + `</font>`
	}
	return text
}

func WriteStyled(path string, cues []Cue, style Style) error {
	style = style.Normalize()
	if style.Format == "ass" {
		return os.WriteFile(path, []byte(FormatASS(cues, style)), 0644)
	}
	return WriteSRT(path, ApplySRTStyle(cues, style))
}

func FormatASS(cues []Cue, style Style) string {
	style = style.Normalize()
	var b strings.Builder
	primarySize := style.FontSize
	secondarySize := style.FontSize - 2
	if secondarySize < 12 {
		secondarySize = 12
	}
	outline := 0
	if style.Outline {
		outline = 2
	}
	fmt.Fprintf(&b, `[Script Info]
ScriptType: v4.00+
PlayResX: 1920
PlayResY: 1080
WrapStyle: 0
ScaledBorderAndShadow: yes

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Primary,Arial,%d,%s,&H000000FF,&H00000000,&H64000000,%d,0,0,0,100,100,0,0,1,%d,0,2,40,40,48,1
Style: Secondary,Arial,%d,%s,&H000000FF,&H00000000,&H64000000,%d,0,0,0,100,100,0,0,1,%d,0,2,40,40,48,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`, primarySize, assColor(style.PrimaryColor), boolInt(style.PrimaryBold), outline,
		secondarySize, assColor(style.SecondaryColor), boolInt(style.SecondaryBold), outline)

	for _, c := range cues {
		parts := cueParts(c, style)
		if len(parts) == 0 {
			continue
		}
		end := c.EndMs
		if end <= c.StartMs {
			end = c.StartMs + 2000
		}
		text := assDialogueText(parts, style)
		if style.Fade {
			fade := int64(style.FadeMs)
			if half := (end - c.StartMs) / 2; fade > half {
				fade = half
			}
			if fade > 0 {
				text = fmt.Sprintf(`{\fad(%d,%d)}`, fade, fade) + text
			}
		}
		styleName := "Primary"
		if len(parts) == 1 && !parts[0].primary {
			styleName = "Secondary"
		}
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,%s,,0,0,0,,%s\n", formatASSTime(c.StartMs), formatASSTime(end), styleName, text)
	}
	return b.String()
}

func assDialogueText(parts []styledPart, style Style) string {
	escape := func(s string) string {
		return strings.ReplaceAll(s, "\n", `\N`)
	}
	render := func(part styledPart) string {
		text := escape(part.text)
		needStyle := style.ColorEnabled || style.PrimaryBold || style.SecondaryBold
		if !needStyle {
			return text
		}
		bold := `\b0`
		color := style.PrimaryColor
		if part.primary && style.PrimaryBold || !part.primary && style.SecondaryBold {
			bold = `\b1`
		}
		if !part.primary {
			color = style.SecondaryColor
		}
		if !style.ColorEnabled {
			return fmt.Sprintf(`{%s}%s`, bold, text)
		}
		return fmt.Sprintf(`{%s\c%s}%s`, bold, assColor(color), text)
	}
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, render(part))
	}
	return strings.Join(lines, `\N`)
}

func assColor(hex string) string {
	hex = strings.TrimPrefix(normalizeColor(hex, "#FFFFFF"), "#")
	if len(hex) != 6 {
		return "&H00FFFFFF"
	}
	r, g, b := hex[0:2], hex[2:4], hex[4:6]
	return "&H00" + b + g + r
}

func formatASSTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	cs := (ms % 1000) / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs)
}

func boolInt(v bool) int {
	if v {
		return -1
	}
	return 0
}
