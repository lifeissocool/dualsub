package online

import (
	"testing"

	"dualsub/internal/subtitle"
)

func cuesOf(texts ...string) []subtitle.Cue {
	var out []subtitle.Cue
	for i, t := range texts {
		out = append(out, subtitle.Cue{StartMs: int64(i) * 1000, EndMs: int64(i)*1000 + 800, Text: t})
	}
	return out
}

func repeat(n int, texts ...string) []subtitle.Cue {
	var all []string
	for i := 0; i < n; i++ {
		all = append(all, texts...)
	}
	return cuesOf(all...)
}

func TestDetectCueLang(t *testing.T) {
	cases := []struct {
		name string
		cues []subtitle.Cue
		want string
	}{
		{"zh", repeat(20, "你好，最近怎么样？", "我很好。"), "zh"},
		{"en", repeat(20, "Hello, how are you doing?", "I'm fine, thank you."), "en"},
		{"zh+en", repeat(20, "你好，最近怎么样？\nHello, how are you?"), "bilingual"},
		{"ja", repeat(20, "こんにちは、元気ですか？", "大丈夫です。"), "ja"},
		{"ja with a few han-only lines", append(repeat(20, "こんにちは、元気ですか？"), repeat(3, "先生")...), "ja"},
		{"ko", repeat(20, "안녕하세요, 잘 지내세요?"), "ko"},
		{"ru", repeat(20, "Привет, как дела?"), "ru"},
		{"fr", repeat(20, "Je ne suis pas sûr que vous avez raison.", "C'est une très bonne idée, mais nous n'avons pas le temps."), "fr"},
		{"de", repeat(20, "Ich weiß nicht, ob das richtig ist.", "Das ist nicht gut und wir haben keine Zeit."), "de"},
		{"es", repeat(20, "¿Qué haces aquí? No lo sé.", "Pero esto es muy importante para ti."), "es"},
		{"pt", repeat(20, "Você não sabe o que está fazendo.", "Eu não tenho uma resposta para isso, mas ele sabe."), "pt"},
		{"it", repeat(20, "Non sono sicuro che sia una buona idea.", "Ma anche questo è molto importante per voi."), "it"},
		{"zh+ja", repeat(20, "你好，最近怎么样？\nこんにちは、お元気ですか？"), "bi:zh+ja"},
		{"ja+en", repeat(20, "こんにちは、お元気ですか？\nHello, how are you doing?"), "bi:ja+en"},
		{"zh+fr", repeat(20, "你好，最近怎么样？\nJe ne suis pas sûr que vous avez raison."), "bi:zh+fr"},
		{"ko+en", repeat(20, "안녕하세요?\nHello, how are you doing?"), "bi:ko+en"},
		{"empty text", repeat(20, "♪", "..."), "other"},
	}
	for _, c := range cases {
		if got := detectCueLang(c.cues); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestLangLabelNew(t *testing.T) {
	for lang, want := range map[string]string{"ja": "日语", "bi:zh+ja": "中日双语", "bi:ja+en": "日英双语", "bilingual": "中英双语", "bi:zh-tw+ko": "繁韩双语"} {
		if got := langLabel(lang); got != want {
			t.Errorf("%s: %s want %s", lang, got, want)
		}
	}
}

func TestSearchLangFamilyNew(t *testing.T) {
	for in, want := range map[string]string{"jpn": "ja", "Japanese": "ja", "kor": "ko", "fre": "fr", "pt-BR": "pt", "chs": "zh-cn", "eng": "en"} {
		if got := langFamily(in); got != want {
			t.Errorf("langFamily(%q) = %q, want %q", in, got, want)
		}
	}
}
