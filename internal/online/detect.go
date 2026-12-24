package online

import (
	"sort"
	"strings"
	"unicode"

	"dualsub/internal/subtitle"
)

// detectCueLang guesses the language of parsed cues.
// Single language: zh / ja / ko / ru / en / fr / de / es / pt / it, or "other".
// Two languages: "bilingual" (中英) or "bi:<a>+<b>" such as "bi:zh+ja".
func detectCueLang(cues []subtitle.Cue) string {
	if len(cues) == 0 {
		return ""
	}
	var zh, ja, ko, ru, lat int
	for _, c := range cues {
		var hasZh, hasJa, hasKo, hasRu bool
		latin := 0
		for _, line := range strings.Split(c.Text, "\n") {
			han, kana, hangul, cyr := 0, 0, 0, 0
			for _, r := range line {
				switch {
				case unicode.Is(unicode.Han, r):
					han++
				case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
					kana++
				case unicode.Is(unicode.Hangul, r):
					hangul++
				case unicode.Is(unicode.Cyrillic, r):
					cyr++
				case unicode.Is(unicode.Latin, r) && unicode.IsLetter(r):
					latin++
				}
			}
			switch {
			case kana > 0:
				hasJa = true
			case hangul > 0:
				hasKo = true
			case han > 0:
				hasZh = true
			}
			if cyr >= 2 {
				hasRu = true
			}
		}
		if hasZh {
			zh++
		}
		if hasJa {
			ja++
		}
		if hasKo {
			ko++
		}
		if hasRu {
			ru++
		}
		if latin >= 3 {
			lat++
		}
	}
	n := float64(len(cues))
	ratio := func(v int) float64 { return float64(v) / n }
	zhMin := 0.3
	if ratio(ja) >= 0.3 || ratio(ko) >= 0.3 {
		// 日文、韩文字幕里偶尔有只含汉字的行，要更多才算带中文
		zhMin = 0.5
	}
	type found struct {
		lang string
		r    float64
	}
	var fs []found
	add := func(lang string, v int, min float64) {
		if ratio(v) >= min {
			fs = append(fs, found{lang, ratio(v)})
		}
	}
	add("zh", zh, zhMin)
	add("ja", ja, 0.3)
	add("ko", ko, 0.3)
	add("ru", ru, 0.3)
	add("lat", lat, 0.3)
	if len(fs) == 0 {
		return "other"
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].r > fs[j].r })
	if len(fs) > 2 {
		fs = fs[:2]
	}
	langs := make([]string, len(fs))
	for i, f := range fs {
		langs[i] = f.lang
		if f.lang == "lat" {
			langs[i] = latinLang(cues)
		}
	}
	if len(langs) == 1 {
		return langs[0]
	}
	sort.SliceStable(langs, func(i, j int) bool { return langOrder(langs[i]) < langOrder(langs[j]) })
	if langs[0] == "zh" && langs[1] == "en" {
		return "bilingual"
	}
	return "bi:" + langs[0] + "+" + langs[1]
}

func langOrder(l string) int {
	for i, x := range []string{"zh", "ja", "ko", "ru", "fr", "de", "es", "pt", "it", "en"} {
		if x == l {
			return i
		}
	}
	return 99
}

var latinWords = map[string][]string{
	"en": {"the", "and", "you", "that", "with", "this", "what", "have", "are", "not", "for", "your", "was", "but", "they", "there", "just", "don't", "i'm", "it's"},
	"fr": {"les", "des", "est", "une", "pas", "vous", "je", "que", "dans", "pour", "c'est", "qui", "avec", "mais", "ne", "nous", "suis", "sont", "tu", "il", "elle", "très", "ça"},
	"de": {"und", "ist", "nicht", "ich", "das", "der", "die", "ein", "sie", "mit", "wir", "aber", "auch", "was", "du", "nein", "bitte", "eine", "hier"},
	"es": {"los", "las", "una", "por", "con", "para", "pero", "está", "esto", "yo", "usted", "muy", "como", "qué", "que", "el", "es", "no"},
	"pt": {"não", "uma", "você", "com", "para", "está", "isso", "mas", "muito", "ele", "eu", "são", "os", "dos", "então"},
	"it": {"che", "non", "per", "sono", "una", "questo", "ma", "gli", "anche", "molto", "voi", "ciao", "è", "il", "della", "sì"},
}

// latinLang tells English from French / German / Spanish / Portuguese / Italian by common words; English when unsure.
func latinLang(cues []subtitle.Cue) string {
	sets := map[string]map[string]bool{}
	for lang, words := range latinWords {
		m := map[string]bool{}
		for _, w := range words {
			m[w] = true
		}
		sets[lang] = m
	}
	score := map[string]int{}
	limit := len(cues)
	if limit > 500 {
		limit = 500
	}
	for _, c := range cues[:limit] {
		text := strings.ToLower(c.Text)
		score["es"] += 3 * (strings.Count(text, "¿") + strings.Count(text, "¡") + strings.Count(text, "ñ"))
		score["pt"] += 2 * (strings.Count(text, "ã") + strings.Count(text, "õ"))
		score["de"] += 3 * strings.Count(text, "ß")
		for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' }) {
			w = strings.ReplaceAll(w, "’", "'")
			for lang, set := range sets {
				if set[w] {
					score[lang]++
				}
			}
		}
	}
	best, bestScore := "en", score["en"]
	for _, lang := range []string{"fr", "de", "es", "pt", "it"} {
		if score[lang] > bestScore && float64(score[lang]) >= 1.15*float64(score["en"]) && score[lang] >= 8 {
			best, bestScore = lang, score[lang]
		}
	}
	return best
}

// IsBilingualLang reports whether a detected language code means two languages in one file.
func IsBilingualLang(l string) bool {
	return l == "bilingual" || l == "bilingual-tw" || strings.HasPrefix(l, "bi:")
}
