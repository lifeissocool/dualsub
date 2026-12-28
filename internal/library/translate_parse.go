package library

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var translateKeyRe = regexp.MustCompile(`"(\d+)"\s*:`)

// parseTranslateMap reads a numbered translation object from a model reply.
// It accepts extra text, markdown fences, trailing commas, raw line breaks,
// unescaped quotes, array values, and a truncated object.
func parseTranslateMap(reply string) (map[string]string, error) {
	trimmed := strings.TrimSpace(reply)
	start := strings.Index(trimmed, "{")
	if start < 0 {
		if m := salvageTranslatePairs(trimmed); len(m) > 0 {
			return m, nil
		}
		return nil, fmt.Errorf("回复里没有 JSON 对象")
	}
	body := trimmed[start:]
	var strict map[string]string
	if obj, err := decodeJSONObject(body); err == nil {
		strict = normalizeTranslateMap(obj)
	}
	// Some models switch to Chinese quotes and a fullwidth colon mid-object,
	// for example 。“，“6”：. That reply can still be valid JSON, with the next
	// key swallowed into the previous string. Prefer the normalized object
	// when it recovers more numbered keys. Quotes inside an otherwise
	// complete object stay unchanged.
	alt := normalizeModelQuotes(body)
	if alt != body {
		if obj, err := decodeJSONObject(alt); err == nil {
			if got := normalizeTranslateMap(obj); len(got) > len(strict) {
				return got, nil
			}
		}
	}
	if strict != nil {
		return strict, nil
	}
	candidates := []string{body}
	if alt != body {
		candidates = append(candidates, alt)
	}
	var lastErr error
	for _, cand := range candidates {
		if obj, err := decodeJSONObject(cand); err == nil {
			return normalizeTranslateMap(obj), nil
		} else {
			lastErr = err
		}
	}
	for _, cand := range candidates {
		if !jsonObjectClosed(cand) {
			continue
		}
		if repaired := repairModelJSON(cand); repaired != "" {
			if obj, err := decodeJSONObject(repaired); err == nil {
				return normalizeTranslateMap(obj), nil
			}
		}
	}
	var best map[string]string
	for _, cand := range candidates {
		if m := salvageTranslatePairs(cand); len(m) > len(best) {
			best = m
		}
	}
	if len(best) > 0 {
		return best, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("JSON 对象不完整")
	}
	return nil, lastErr
}

func normalizeModelQuotes(s string) string {
	s = strings.NewReplacer("“", "\"", "”", "\"").Replace(s)
	var b strings.Builder
	b.Grow(len(s))
	inStr := false
	escape := false
	for i := 0; i < len(s); {
		c := s[i]
		if inStr {
			b.WriteByte(c)
			if escape {
				escape = false
			} else if c == '\\' {
				escape = true
			} else if c == '"' {
				inStr = false
			}
			i++
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(c)
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "：") {
			b.WriteByte(':')
			i += len("：")
			continue
		}
		b.WriteByte(c)
		i++
	}
	// Quote bare values before rewriting fullwidth commas, so a comma inside
	// the value is kept and does not end the value early.
	quoted := quoteBareValues(b.String())
	var out strings.Builder
	out.Grow(len(quoted))
	inStr = false
	escape = false
	for i := 0; i < len(quoted); {
		c := quoted[i]
		if inStr {
			out.WriteByte(c)
			if escape {
				escape = false
			} else if c == '\\' {
				escape = true
			} else if c == '"' {
				inStr = false
			}
			i++
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			i++
			continue
		}
		if strings.HasPrefix(quoted[i:], "，") {
			out.WriteByte(',')
			i += len("，")
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

// quoteBareValues wraps a value that starts right after ':' without a quote.
func quoteBareValues(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	inStr := false
	escape := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			b.WriteByte(c)
			if escape {
				escape = false
			} else if c == '\\' {
				escape = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		b.WriteByte(c)
		if c == '"' {
			inStr = true
			continue
		}
		if c != ':' {
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == ' ' || s[j] == '\n' || s[j] == '\r' || s[j] == '\t') {
			b.WriteByte(s[j])
			j++
		}
		i = j - 1
		if j >= len(s) {
			continue
		}
		switch s[j] {
		case '"', '{', '[', '}', ']', 't', 'f', 'n', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			continue
		}
		b.WriteByte('"')
		for j < len(s) {
			if s[j] == '"' || s[j] == ',' || s[j] == '}' {
				break
			}
			b.WriteByte(s[j])
			j++
		}
		// The original text may already have the closing quote.
		if j >= len(s) || s[j] != '"' {
			b.WriteByte('"')
		}
		i = j - 1
	}
	return b.String()
}

func decodeJSONObject(s string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, fmt.Errorf("JSON 对象为空")
	}
	return obj, nil
}

func normalizeTranslateMap(obj map[string]any) map[string]string {
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		out[k] = translateValue(v)
	}
	return out
}

func translateValue(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case []any:
		parts := make([]string, 0, len(x))
		for _, p := range x {
			if s := translateValue(p); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

// jsonObjectClosed reports whether the first JSON object returns to depth 0.
func jsonObjectClosed(s string) bool {
	start := strings.Index(s, "{")
	if start < 0 {
		return false
	}
	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escape {
				escape = false
				continue
			}
			if c == '\\' {
				escape = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

// repairModelJSON escapes raw control characters and bare quotes inside strings,
// drops trailing commas, and closes a truncated object.
func repairModelJSON(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	s = s[start:]
	var b strings.Builder
	b.Grow(len(s) + 8)
	inStr := false
	escape := false
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escape {
				b.WriteByte(c)
				escape = false
				continue
			}
			if c == '\\' {
				b.WriteByte(c)
				escape = true
				continue
			}
			if c == '"' {
				if quoteClosesString(s, i+1) {
					inStr = false
					b.WriteByte(c)
				} else {
					b.WriteString(`\"`)
				}
				continue
			}
			switch c {
			case '\n':
				b.WriteString(`\n`)
			case '\r':
			case '\t':
				b.WriteString(`\t`)
			default:
				if c < 0x20 {
					fmt.Fprintf(&b, `\u%04x`, c)
				} else {
					b.WriteByte(c)
				}
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
			b.WriteByte(c)
		case '{', '[':
			depth++
			b.WriteByte(c)
		case '}', ']':
			depth--
			b.WriteByte(c)
			if depth == 0 {
				return b.String()
			}
		case ',':
			if nextSignificant(s, i+1) == '}' || nextSignificant(s, i+1) == ']' {
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	if inStr {
		b.WriteByte('"')
	}
	for depth > 0 {
		b.WriteByte('}')
		depth--
	}
	return b.String()
}

func quoteClosesString(s string, i int) bool {
	switch nextSignificant(s, i) {
	case 0, ':', ',', '}', ']':
		return true
	default:
		return false
	}
}

func nextSignificant(s string, i int) byte {
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\n' || s[i] == '\r' || s[i] == '\t' {
			i++
			continue
		}
		return s[i]
	}
	return 0
}

func salvageTranslatePairs(reply string) map[string]string {
	out := map[string]string{}
	for _, m := range translateKeyRe.FindAllStringSubmatchIndex(reply, -1) {
		key := reply[m[2]:m[3]]
		i := m[1]
		for i < len(reply) && unicode.IsSpace(rune(reply[i])) {
			i++
		}
		if i >= len(reply) {
			continue
		}
		switch reply[i] {
		case '"':
			if s, ok := readLooseString(reply, i); ok {
				out[key] = strings.TrimSpace(s)
			}
		case '[':
			if s, ok := readLooseArray(reply, i); ok {
				out[key] = s
			}
		case 'n':
			if strings.HasPrefix(reply[i:], "null") {
				out[key] = ""
			}
		}
	}
	return out
}

func readLooseString(s string, open int) (string, bool) {
	var b strings.Builder
	escape := false
	for i := open + 1; i < len(s); i++ {
		c := s[i]
		if escape {
			switch c {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(c)
			}
			escape = false
			continue
		}
		if c == '\\' {
			escape = true
			continue
		}
		if c == '"' {
			if quoteClosesString(s, i+1) {
				return b.String(), true
			}
			b.WriteByte(c)
			continue
		}
		b.WriteByte(c)
	}
	return "", false
}

func readLooseArray(s string, open int) (string, bool) {
	depth := 0
	inStr := false
	escape := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escape {
				escape = false
				continue
			}
			if c == '\\' {
				escape = true
				continue
			}
			if c == '"' && quoteClosesString(s, i+1) {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				raw := s[open : i+1]
				var arr []any
				if json.Unmarshal([]byte(raw), &arr) != nil {
					if strings.TrimSpace(raw) == "[]" {
						return "", true
					}
					return "", false
				}
				return translateValue(arr), true
			}
		}
	}
	return "", false
}

func clipReply(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func logTail(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 80 {
		return "…" + string(r[len(r)-80:])
	}
	return s
}
