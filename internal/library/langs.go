package library

import (
	"strings"

	"dualsub/internal/subtitle"
)

// Library language codes: zh, zh-tw, en and the subtitle.CommonLangs (ja, ko, fr, de, es, ru, pt, it).
// Bilingual files are "bi" (简英), "bi-tw" (繁英) or "bi:<a>+<b>" for any other pair, e.g. "bi:zh+ja".

func commonLang(lang string) (subtitle.LangInfo, bool) { return subtitle.LangByLib(lang) }

// textLangFamily reports whether the family is a single language that can be merged.
func textLangFamily(fam string) bool {
	if fam == "zh" || fam == "en" {
		return true
	}
	_, ok := commonLang(fam)
	return ok
}

func splitBi(lang string) (string, string, bool) {
	rest, ok := strings.CutPrefix(lang, "bi:")
	if !ok {
		return "", "", false
	}
	a, b, ok := strings.Cut(rest, "+")
	return a, b, ok && a != "" && b != ""
}

func isBilingual(lang string) bool {
	return lang == "bi" || lang == "bi-tw" || strings.HasPrefix(lang, "bi:")
}

func shortLang(lang string) string {
	switch lang {
	case "zh":
		return "中"
	case "zh-tw":
		return "繁"
	case "en":
		return "英"
	}
	if info, ok := commonLang(lang); ok {
		return info.Short
	}
	return "?"
}

// settingLangCodes are the values allowed for the primary / secondary language setting.
func validSettingLang(code string) bool {
	switch code {
	case "chs", "cht", "eng":
		return true
	}
	if info, ok := subtitle.LangByCode(code); ok {
		return info.Code == code
	}
	return false
}

// sameBiPair reports whether a detected bilingual language is the pair (p, s) in either order.
func sameBiPair(have, p, s string) bool {
	if have == "" {
		return false
	}
	a, _ := biLang(p, s)
	b, _ := biLang(s, p)
	if have == a || have == b {
		return true
	}
	legacy := func(x string) bool { return x == "bi" || x == "bi-tw" }
	return legacy(have) && legacy(a)
}
