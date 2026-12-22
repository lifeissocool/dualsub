package subtitle

import (
	"regexp"
	"strings"
)

var (
	assTagRe   = regexp.MustCompile(`\{[^}]*\}`)
	htmlTagRe  = regexp.MustCompile(`</?[^>]+>`)
	dialogueRe = regexp.MustCompile(`(?i)^Dialogue:\s*`)
)

func CuesFromTrack(codec string, cues []Cue) []Cue {
	out := make([]Cue, 0, len(cues))
	codec = strings.ToUpper(codec)
	for _, c := range cues {
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}
		switch codec {
		case "S_TEXT/ASS", "S_TEXT/SSA":
			text = ASSPayloadToText(text)
		case "S_TEXT/WEBVTT":
			text = WebVTTToText(text)
		default:
			text = NormalizeText(text)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		c.Text = text
		out = append(out, c)
	}
	return out
}

func ASSPayloadToText(payload string) string {
	payload = strings.TrimSpace(payload)
	payload = dialogueRe.ReplaceAllString(payload, "")
	// MKV ASS payload: ReadOrder,Layer,Style,Name,MarginL,MarginR,MarginV,Effect,Text
	// Some muxers omit ReadOrder: Layer,Style,Name,MarginL,MarginR,MarginV,Effect,Text
	parts := splitASS(payload)
	text := payload
	if len(parts) >= 9 {
		text = parts[8]
	} else if len(parts) == 8 {
		text = parts[7]
	}
	return NormalizeText(stripASS(text))
}

func splitASS(s string) []string {
	parts := make([]string, 0, 9)
	start := 0
	commas := 0
	limit := 8
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			parts = append(parts, s[start:i])
			commas++
			start = i + 1
			if commas == limit {
				parts = append(parts, s[start:])
				return parts
			}
		}
	}
	if start <= len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

func stripASS(s string) string {
	s = assTagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, `\N`, "\n")
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, `\h`, " ")
	return s
}

func WebVTTToText(s string) string {
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.Contains(trim, "-->") || strings.HasPrefix(trim, "NOTE") {
			continue
		}
		kept = append(kept, line)
	}
	return NormalizeText(strings.Join(kept, "\n"))
}

func NormalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	return s
}
