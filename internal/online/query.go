package online

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"dualsub/internal/subtitle"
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
	name := base
	if isMediaExt(filepath.Ext(base)) {
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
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

func isMediaExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mkv", ".mp4", ".m4v", ".mov", ".avi", ".ts", ".m2ts", ".mts", ".webm", ".wmv", ".asf",
		".flv", ".f4v", ".rm", ".rmvb", ".mpg", ".mpeg", ".vob", ".3gp", ".ogv",
		".srt", ".ass", ".ssa", ".vtt", ".sub", ".zip", ".rar", ".7z":
		return true
	}
	return false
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
		v = langFamily(v)
		if v == "" {
			return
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
		return []string{"zh-cn", "en"}
	}
	return out
}

func splitLangs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return langCodes("chs", "eng")
	}
	parts := strings.Split(raw, ",")
	if len(parts) == 1 {
		return langCodes(parts[0], "")
	}
	out := []string{}
	for _, p := range parts {
		out = append(out, langCodes(p, "")...)
	}
	seen := map[string]bool{}
	uniq := []string{}
	for _, v := range out {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		uniq = append(uniq, v)
	}
	if len(uniq) == 0 {
		return langCodes("chs", "eng")
	}
	return uniq
}

func langFamily(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.ReplaceAll(v, "_", "-")
	switch v {
	case "":
		return ""
	case "chs", "chi", "zh", "zh-cn", "zh-hans", "zho", "chinese", "chinese simplified", "简体", "简体中文":
		return "zh-cn"
	case "cht", "zh-tw", "zh-hant", "zh-bg", "chinese traditional", "繁体", "繁体中文":
		return "zh-tw"
	case "ze", "chinese bilingual":
		return "ze"
	case "eng", "en", "english":
		return "en"
	}
	if info, ok := subtitle.LangByCode(v); ok {
		return info.Lib
	}
	if strings.Contains(v, "zh-cn") || strings.Contains(v, "chs") || strings.Contains(v, "简") {
		return "zh-cn"
	}
	if strings.Contains(v, "zh-tw") || strings.Contains(v, "cht") || strings.Contains(v, "繁") || strings.Contains(v, "zh-bg") {
		return "zh-tw"
	}
	if strings.Contains(v, "中") || strings.Contains(v, "chinese") {
		return "zh-cn"
	}
	if v == "en" || strings.HasPrefix(v, "en-") || strings.Contains(v, "english") {
		return "en"
	}
	return v
}

func languageMatches(got, want string) bool {
	g, w := langFamily(got), langFamily(want)
	if g == "" || w == "" {
		return false
	}
	if g == w {
		return true
	}
	if g == "ze" && (w == "zh-cn" || w == "zh-tw") {
		return true
	}
	return false
}

func osSearchLanguages(raw string) string {
	seen := map[string]bool{}
	out := []string{}
	for _, fam := range splitLangs(raw) {
		code := fam
		switch fam {
		case "zh-cn", "zh-tw", "en", "ze":
			code = fam
		}
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func subdlSearchLanguages(raw string) string {
	seen := map[string]bool{}
	out := []string{}
	for _, fam := range splitLangs(raw) {
		code := ""
		switch fam {
		case "zh-cn":
			code = "ZH"
		case "zh-tw":
			code = "ZH_BG"
		case "en":
			code = "EN"
		case "ze":
			code = "ZH"
		default:
			if fam != "" {
				code = strings.ToUpper(fam)
			}
		}
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return strings.Join(out, ",")
}
