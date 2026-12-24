package subtitle

import (
	"strings"
	"unicode"
)

type Suggestion struct {
	Primary     *Track `json:"primary"`
	Secondary   *Track `json:"secondary"`
	AlreadyDual bool   `json:"alreadyDual"`
	Reason      string `json:"reason"`
}

func Suggest(tracks []Track, primaryLang, secondaryLang string) Suggestion {
	if primaryLang == "" {
		primaryLang = "chs"
	}
	if secondaryLang == "" {
		secondaryLang = "eng"
	}
	if len(tracks) == 0 {
		return Suggestion{Reason: "未找到内封字幕，可搜索在线字幕"}
	}
	p := pickTrack(tracks, primaryLang, true)
	s := pickTrack(tracks, secondaryLang, false)
	sug := Suggestion{Primary: p, Secondary: s}
	if p != nil && TrackIsBilingual(*p, primaryLang, secondaryLang) {
		sug.AlreadyDual = true
		sug.Secondary = nil
		sug.Reason = "已有对应语言的双语字幕，无需生成"
		return sug
	}
	if p != nil && s != nil {
		sug.Reason = "已匹配主字幕和副字幕"
		return sug
	}
	sug.Reason = "未能自动匹配两条字幕，请手动选择"
	return sug
}

func pickTrack(tracks []Track, lang string, primary bool) *Track {
	bestScore := -1 << 30
	var best *Track
	for i := range tracks {
		t := &tracks[i]
		score := scoreTrack(*t, lang, primary)
		if score > bestScore {
			bestScore = score
			best = t
		}
	}
	if bestScore < 50 {
		return nil
	}
	return best
}

func scoreTrack(t Track, lang string, primary bool) int {
	if t.Bitmap || !t.Text {
		return -1000
	}
	score := 0
	if languageMatch(t.Language, t.Name, lang) {
		score += 100
	} else {
		return -100
	}
	name := strings.ToLower(t.Name)
	switch normalizeLang(lang) {
	case "chs":
		if containsAny(name, "繁", "traditional", "cht", "zh-tw", "zh-hk", "繁體", "繁体") {
			score -= 80
		}
		if containsAny(name, "简", "simplified", "chs", "zh-cn", "简体", "簡體") {
			score += 40
		}
	case "cht":
		if containsAny(name, "简", "simplified", "chs", "zh-cn") {
			score -= 80
		}
		if containsAny(name, "繁", "traditional", "cht", "zh-tw", "zh-hk") {
			score += 40
		}
	case "eng":
		if containsAny(name, "sdh", "cc", "hearing", "字幕听障") {
			score -= 25
		}
		if t.Forced {
			score -= 15
		}
	}
	if primary && isBilingualName(t.Name) {
		score -= 20
	}
	switch strings.ToUpper(t.Codec) {
	case "S_TEXT/UTF8", "S_TEXT/ASCII":
		score += 25
	case "S_TEXT/WEBVTT":
		score += 15
	case "S_TEXT/ASS", "S_TEXT/SSA":
		score += 8
	}
	if t.Default {
		score += 2
	}
	return score
}

func languageMatch(code, name, want string) bool {
	code = strings.ToLower(strings.TrimSpace(code))
	want = normalizeLang(want)
	switch want {
	case "chs", "cht", "chi":
		if code == "chi" || code == "zho" || code == "zh" || code == "chs" || code == "cht" ||
			strings.HasPrefix(code, "zh") || code == "cmn" {
			return true
		}
		n := strings.ToLower(name)
		return containsAny(n, "chinese", "中文", "汉语", "漢語", "简体", "繁体", "國語")
	case "eng":
		if code == "eng" || code == "en" || strings.HasPrefix(code, "en-") {
			return true
		}
		if code != "" && code != "und" {
			return false
		}
		n := strings.ToLower(name)
		return containsAny(n, "english", "英语", "英文") && !containsAny(n, "chinese", "中文", "简", "繁")
	default:
		if info, ok := LangByCode(want); ok {
			if got, ok := LangByCode(code); ok {
				return got.Code == info.Code
			}
			if code != "" && code != "und" {
				return false
			}
			return LangMentioned(info, name)
		}
		return code == want || strings.HasPrefix(code, want)
	}
}

// LangMentioned reports whether a track or file name names the language.
func LangMentioned(info LangInfo, name string) bool {
	n := strings.ToLower(name)
	for _, k := range info.Names {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

func normalizeLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	switch lang {
	case "chi", "zh", "zho", "zh-cn", "zh-hans", "chs", "cn":
		return "chs"
	case "cht", "zh-tw", "zh-hk", "zh-hant":
		return "cht"
	case "en", "eng", "english":
		return "eng"
	default:
		if info, ok := LangByCode(lang); ok {
			return info.Code
		}
		return lang
	}
}

func isBilingualName(name string) bool {
	n := strings.ToLower(name)
	if containsAny(n, "双语", "雙語", "bilingual") {
		return true
	}
	hasChi := containsAny(n, "chinese", "中文", "简体", "繁体", "簡體", "chs", "cht")
	hasEng := containsAny(n, "english", "英文", "英语", "eng")
	if hasChi && hasEng {
		return true
	}
	mentioned := 0
	if hasChi {
		mentioned++
	}
	if hasEng {
		mentioned++
	}
	for _, info := range CommonLangs {
		if LangMentioned(info, n) {
			mentioned++
		}
	}
	return mentioned >= 2
}

func TrackIsBilingual(t Track, primaryLang, secondaryLang string) bool {
	if !t.Text || t.Bitmap {
		return false
	}
	if !isBilingualName(t.Name) {
		return false
	}
	primary := normalizeLang(primaryLang)
	secondary := normalizeLang(secondaryLang)
	if primary == "" {
		primary = "chs"
	}
	if secondary == "" {
		secondary = "eng"
	}
	n := strings.ToLower(t.Name)
	if containsAny(n, "双语", "雙語", "bilingual") {
		return chineseEnglishPair(primary, secondary)
	}
	return nameHasLang(n, primary) && nameHasLang(n, secondary)
}

func chineseEnglishPair(a, b string) bool {
	return (isChineseLang(a) && b == "eng") || (isChineseLang(b) && a == "eng")
}

func isChineseLang(lang string) bool {
	switch normalizeLang(lang) {
	case "chs", "cht", "chi":
		return true
	}
	return false
}

func nameHasLang(name, lang string) bool {
	switch normalizeLang(lang) {
	case "chs":
		if containsAny(name, "繁", "traditional", "cht", "zh-tw", "zh-hk", "繁體", "繁体") &&
			!containsAny(name, "简", "simplified", "chs", "zh-cn", "简体", "簡體") {
			return false
		}
		return containsAny(name, "chinese", "中文", "简体", "簡體", "chs", "zh-cn", "simplified")
	case "cht":
		if containsAny(name, "简", "simplified", "chs", "zh-cn", "简体", "簡體") &&
			!containsAny(name, "繁", "traditional", "cht", "zh-tw", "zh-hk", "繁體", "繁体") {
			return false
		}
		return containsAny(name, "chinese", "中文", "繁体", "繁體", "cht", "zh-tw", "traditional")
	case "eng":
		return containsAny(name, "english", "英文", "英语", "eng")
	default:
		if info, ok := LangByCode(lang); ok {
			return info.NameMentions(name)
		}
		return strings.Contains(name, normalizeLang(lang))
	}
}

func containsAny(s string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(s, strings.ToLower(k)) {
			return true
		}
	}
	return false
}

func OutputCode(lang string) string {
	n := normalizeLang(lang)
	if n == "chi" {
		return "chs"
	}
	return n
}

func SanitizeFileToken(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "sub"
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "sub"
	}
	return strings.ToLower(b.String())
}
