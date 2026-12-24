package subtitle

import "strings"

// LangInfo describes a commonly used subtitle language besides Chinese and English.
type LangInfo struct {
	Code    string   // 设置里的三字母代码，也用于 视频名.chs-jpn.ass 这类文件名
	Lib     string   // 字幕库里的语言码（ISO 639-1）
	Label   string   // 日语
	Short   string   // 日
	English string   // Japanese，用于 AI 翻译提示
	Codes   []string // 轨道 language 标记里常见的写法（小写）
	Names   []string // 轨道名、文件名、站点语言字段里的关键词（小写）
}

// CommonLangs are the languages offered next to Chinese and English.
var CommonLangs = []LangInfo{
	{"jpn", "ja", "日语", "日", "Japanese", []string{"ja", "jpn", "jp"}, []string{"japanese", "日语", "日文", "日本語", "日本语"}},
	{"kor", "ko", "韩语", "韩", "Korean", []string{"ko", "kor"}, []string{"korean", "韩语", "韩文", "韓語", "한국어"}},
	{"fra", "fr", "法语", "法", "French", []string{"fr", "fra", "fre"}, []string{"french", "法语", "法文", "français", "francais"}},
	{"deu", "de", "德语", "德", "German", []string{"de", "deu", "ger"}, []string{"german", "德语", "德文", "deutsch"}},
	{"spa", "es", "西班牙语", "西", "Spanish", []string{"es", "spa"}, []string{"spanish", "西班牙语", "西语", "español", "espanol"}},
	{"rus", "ru", "俄语", "俄", "Russian", []string{"ru", "rus"}, []string{"russian", "俄语", "俄文", "русский"}},
	{"por", "pt", "葡萄牙语", "葡", "Portuguese", []string{"pt", "por", "pt-br", "pt-pt"}, []string{"portuguese", "葡萄牙语", "葡语", "português", "portugues"}},
	{"ita", "it", "意大利语", "意", "Italian", []string{"it", "ita"}, []string{"italian", "意大利语", "意语", "italiano"}},
}

func normTag(tag string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-")))
}

// LangByCode finds a language by setting code, library code, track tag or full name (exact match, region suffix ignored).
func LangByCode(tag string) (LangInfo, bool) {
	tag = normTag(tag)
	if tag == "" {
		return LangInfo{}, false
	}
	tries := []string{tag}
	if i := strings.IndexByte(tag, '-'); i > 0 {
		tries = append(tries, tag[:i])
	}
	for _, t := range tries {
		for _, l := range CommonLangs {
			if t == l.Code || t == l.Lib {
				return l, true
			}
			for _, c := range l.Codes {
				if t == c {
					return l, true
				}
			}
			for _, n := range l.Names {
				if t == n {
					return l, true
				}
			}
		}
	}
	return LangInfo{}, false
}

// LangByLib finds a language by its library code ("ja").
func LangByLib(lib string) (LangInfo, bool) {
	for _, l := range CommonLangs {
		if l.Lib == lib {
			return l, true
		}
	}
	return LangInfo{}, false
}

// LangByName finds a language whose name keyword appears in text (a track or file name).
func LangByName(text string) (LangInfo, bool) {
	text = strings.ToLower(text)
	for _, l := range CommonLangs {
		for _, n := range l.Names {
			if strings.Contains(text, n) {
				return l, true
			}
		}
	}
	return LangInfo{}, false
}

// NameMentions reports whether the text mentions the language by name or three-letter code.
func (l LangInfo) NameMentions(text string) bool {
	text = strings.ToLower(text)
	for _, n := range l.Names {
		if strings.Contains(text, n) {
			return true
		}
	}
	return strings.Contains(text, l.Code)
}
