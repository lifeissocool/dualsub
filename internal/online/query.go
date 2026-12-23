package online

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	seasonEpRe = regexp.MustCompile(`(?i)(?:s(\d{1,2})[ ._-]*e(\d{1,3}))|(?:(\d{1,2})x(\d{1,3}))|(?:第\s*(\d{1,3})\s*[集话話])`)
	yearRe     = regexp.MustCompile(`(?:^|[^\d])((?:19|20)\d{2})(?:[^\d]|$)`)
	bracketRe  = regexp.MustCompile(`[\[【（(][^\]】）)]*[\]】）)]`)
	junkRe     = regexp.MustCompile(`(?i)\b(2160p|1080p|720p|480p|4k|uhd|hdr10\+?|hdr|dv|dovi|web dl|webrip|bluray|blu ray|hdtv|x264|x265|h264|h265|h\s*26[45]|x\s*26[45]|26[45]|hevc|avc|aac|eac3|ac3|dts|truehd|atmos|ddp(?:\s*5\s*1)?|dd|5\s+1|flac|chs|cht|eng|gb|big5|nf|amzn|dsnp|hmax|atvp|itunes)\b`)
	groupRe    = regexp.MustCompile(`(?i)-[a-z0-9]+$`)
	spaceRe    = regexp.MustCompile(`[\s._]+`)
)

func ParseName(input string) ParsedName {
	raw := strings.TrimSpace(input)
	base := filepath.Base(raw)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	parsed := ParsedName{Raw: raw, FileName: base, Title: name}

	if m := seasonEpRe.FindStringSubmatch(name); m != nil {
		parsed.TV = true
		switch {
		case m[1] != "":
			parsed.Season, _ = strconv.Atoi(m[1])
			parsed.Episode, _ = strconv.Atoi(m[2])
		case m[3] != "":
			parsed.Season, _ = strconv.Atoi(m[3])
			parsed.Episode, _ = strconv.Atoi(m[4])
		case m[5] != "":
			parsed.Episode, _ = strconv.Atoi(m[5])
			parsed.Season = 1
		}
	}
	if m := yearRe.FindStringSubmatch(name); m != nil {
		parsed.Year, _ = strconv.Atoi(m[1])
	}

	cleaned := groupRe.ReplaceAllString(name, " ")
	cleaned = bracketRe.ReplaceAllString(cleaned, " ")
	cleaned = seasonEpRe.ReplaceAllString(cleaned, " ")
	cleaned = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r) {
			return r
		}
		return ' '
	}, cleaned)
	cleaned = strings.TrimSpace(spaceRe.ReplaceAllString(cleaned, " "))
	cleaned = junkRe.ReplaceAllString(cleaned, " ")
	cleaned = strings.TrimSpace(spaceRe.ReplaceAllString(cleaned, " "))
	if parsed.Year > 0 && !strings.Contains(cleaned, strconv.Itoa(parsed.Year)) {
		cleaned = strings.TrimSpace(cleaned + " " + strconv.Itoa(parsed.Year))
	}
	if parsed.TV && parsed.Episode > 0 {
		cleaned = strings.TrimSpace(cleaned + " S" + pad2(parsed.Season) + "E" + pad2(parsed.Episode))
	}
	if cleaned == "" {
		cleaned = name
	}
	parsed.Query = cleaned
	parsed.Title = cleaned
	return parsed
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func langCodes(primary, secondary string) []string {
	out := []string{}
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			return
		}
		switch v {
		case "chs", "cht", "chi", "zh":
			v = "zh"
		case "eng", "en":
			v = "en"
		}
		for _, e := range out {
			if e == v {
				return
			}
		}
		out = append(out, v)
	}
	add(primary)
	add(secondary)
	if len(out) == 0 {
		return []string{"zh", "en"}
	}
	return out
}
