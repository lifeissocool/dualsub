package subtitle

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func FormatSRT(cues []Cue) string {
	var b strings.Builder
	n := 1
	for _, c := range cues {
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}
		end := c.EndMs
		if end <= c.StartMs {
			end = c.StartMs + 2000
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", n, formatTS(c.StartMs), formatTS(end), text)
		n++
	}
	return b.String()
}

func WriteSRT(path string, cues []Cue) error {
	return os.WriteFile(path, []byte(FormatSRT(cues)), 0644)
}

func ParseSRT(content string) []Cue {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	blocks := strings.Split(content, "\n\n")
	out := make([]Cue, 0, len(blocks))
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		if len(lines) < 2 {
			continue
		}
		timeLine := lines[0]
		textStart := 1
		if !strings.Contains(timeLine, "-->") && len(lines) >= 2 {
			timeLine = lines[1]
			textStart = 2
		}
		start, end, ok := parseTimeLine(timeLine)
		if !ok {
			continue
		}
		text := strings.TrimSpace(strings.Join(lines[textStart:], "\n"))
		if text == "" {
			continue
		}
		out = append(out, Cue{StartMs: start, EndMs: end, Text: text})
	}
	return out
}

func LoadSRT(path string) ([]Cue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var b strings.Builder
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for sc.Scan() {
		b.WriteString(sc.Text())
		b.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return ParseSRT(b.String()), nil
}

func parseTimeLine(line string) (int64, int64, bool) {
	parts := strings.Split(line, "-->")
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, ok1 := parseTS(strings.TrimSpace(parts[0]))
	end, ok2 := parseTS(strings.TrimSpace(strings.Fields(parts[1])[0]))
	return start, end, ok1 && ok2
}

func parseTS(s string) (int64, bool) {
	s = strings.ReplaceAll(s, ",", ".")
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
	ms := 0
	if len(secParts) > 1 {
		frac := secParts[1]
		for len(frac) < 3 {
			frac += "0"
		}
		if len(frac) > 3 {
			frac = frac[:3]
		}
		ms, _ = strconv.Atoi(frac)
	}
	return int64(((h*60+m)*60+sec)*1000 + ms), true
}

func formatTS(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	milli := ms % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, milli)
}
