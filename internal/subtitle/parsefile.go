package subtitle

import (
	"strconv"
	"strings"
)

func ParseSubtitle(name, content string) []Cue {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".ass") || strings.HasSuffix(lower, ".ssa") || strings.Contains(content, "[Events]"):
		return ParseASS(content)
	case strings.HasSuffix(lower, ".vtt") || strings.HasPrefix(strings.TrimSpace(content), "WEBVTT"):
		return ParseVTT(content)
	default:
		return ParseSRT(content)
	}
}

func ParseASS(content string) []Cue {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	inEvents := false
	format := []string{}
	out := []Cue{}
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.EqualFold(trim, "[Events]") {
			inEvents = true
			continue
		}
		if strings.HasPrefix(trim, "[") {
			inEvents = false
			continue
		}
		if !inEvents {
			continue
		}
		if strings.HasPrefix(strings.ToLower(trim), "format:") {
			format = splitCSV(strings.TrimSpace(trim[7:]))
			continue
		}
		if !strings.HasPrefix(strings.ToLower(trim), "dialogue:") {
			continue
		}
		payload := strings.TrimSpace(trim[9:])
		fields := splitASSFields(payload, len(format))
		startIdx, endIdx, textIdx := 1, 2, len(fields)-1
		for i, name := range format {
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "start":
				startIdx = i
			case "end":
				endIdx = i
			case "text":
				textIdx = i
			}
		}
		if startIdx >= len(fields) || endIdx >= len(fields) || textIdx >= len(fields) {
			continue
		}
		start, ok1 := parseASSTime(fields[startIdx])
		end, ok2 := parseASSTime(fields[endIdx])
		if !ok1 || !ok2 {
			continue
		}
		text := NormalizeText(stripASS(fields[textIdx]))
		if text == "" {
			continue
		}
		out = append(out, Cue{StartMs: start, EndMs: end, Text: text})
	}
	return out
}

func ParseVTT(content string) []Cue {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	blocks := strings.Split(content, "\n\n")
	out := []Cue{}
	for _, block := range blocks {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		timeLine := ""
		textStart := 0
		for i, line := range lines {
			if strings.Contains(line, "-->") {
				timeLine = line
				textStart = i + 1
				break
			}
		}
		if timeLine == "" {
			continue
		}
		start, end, ok := parseTimeLine(strings.ReplaceAll(timeLine, ".", ","))
		if !ok {
			// VTT uses dots; parseTS already accepts dots after comma replace of the whole line.
			parts := strings.Split(timeLine, "-->")
			if len(parts) != 2 {
				continue
			}
			var ok1, ok2 bool
			start, ok1 = parseTS(strings.TrimSpace(strings.Fields(parts[0])[0]))
			end, ok2 = parseTS(strings.TrimSpace(strings.Fields(parts[1])[0]))
			if !ok1 || !ok2 {
				continue
			}
		}
		text := NormalizeText(WebVTTToText(strings.Join(lines[textStart:], "\n")))
		if text == "" {
			continue
		}
		out = append(out, Cue{StartMs: start, EndMs: end, Text: text})
	}
	return out
}

func ShiftCues(cues []Cue, offsetMs int64) []Cue {
	if offsetMs == 0 {
		return cues
	}
	out := make([]Cue, len(cues))
	for i, c := range cues {
		c.StartMs += offsetMs
		c.EndMs += offsetMs
		if c.StartMs < 0 {
			c.StartMs = 0
		}
		if c.EndMs < c.StartMs {
			c.EndMs = c.StartMs
		}
		out[i] = c
	}
	return out
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func splitASSFields(payload string, n int) []string {
	if n <= 1 {
		return []string{payload}
	}
	parts := make([]string, 0, n)
	start := 0
	commas := 0
	for i := 0; i < len(payload); i++ {
		if payload[i] == ',' {
			parts = append(parts, payload[start:i])
			commas++
			start = i + 1
			if commas == n-1 {
				parts = append(parts, payload[start:])
				return parts
			}
		}
	}
	parts = append(parts, payload[start:])
	return parts
}

func parseASSTime(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	secParts := strings.Split(parts[2], ".")
	sec, err3 := strconv.Atoi(secParts[0])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	cs := 0
	if len(secParts) > 1 {
		frac := secParts[1]
		if len(frac) == 1 {
			frac += "0"
		}
		if len(frac) > 2 {
			frac = frac[:2]
		}
		cs, _ = strconv.Atoi(frac)
	}
	return int64(((h*60+m)*60+sec)*1000 + cs*10), true
}
