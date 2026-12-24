package online

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"dualsub/internal/subtitle"
)

type FileMeta struct {
	Name      string   `json:"name"`
	Format    string   `json:"format"`
	Season    int      `json:"season,omitempty"`
	Episode   int      `json:"episode,omitempty"`
	Match     string   `json:"match"`
	Lang      string   `json:"lang"`
	LangLabel string   `json:"langLabel"`
	Cues      int      `json:"cues"`
	Sample    []string `json:"sample,omitempty"`
}

const (
	MatchEpisode = "episode"
	MatchOther   = "other"
	MatchUnknown = "unknown"
)

func DescribeFiles(files []FileChoice, video ParsedName) []FileMeta {
	out := make([]FileMeta, 0, len(files))
	for _, f := range files {
		out = append(out, describeFile(f, video))
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := matchRank(out[i].Match), matchRank(out[j].Match)
		if a != b {
			return a < b
		}
		la, lb := langRank(out[i].Lang), langRank(out[j].Lang)
		if la != lb {
			return la < lb
		}
		if out[i].Season != out[j].Season {
			return out[i].Season < out[j].Season
		}
		if out[i].Episode != out[j].Episode {
			return out[i].Episode < out[j].Episode
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// DescribeFile inspects a single subtitle file without a reference video.
func DescribeFile(f FileChoice) FileMeta { return describeFile(f, ParsedName{}) }

// DetectLang guesses the language family of parsed cues (bilingual/zh/en/other).
func DetectLang(cues []subtitle.Cue) string { return detectCueLang(cues) }

// SampleCues returns up to n representative lines.
func SampleCues(cues []subtitle.Cue, n int) []string { return sampleCues(cues, n) }

// HasTraditionalHint reports whether a file name hints at traditional Chinese.
func HasTraditionalHint(name string) bool { return hasTraditionalHint(name) }

// TitlePrefix returns the part of a release name before the season/episode marker or the year.
func TitlePrefix(name string) string {
	cut := len(name)
	if loc := seasonEpRe.FindStringIndex(name); loc != nil && loc[0] < cut {
		cut = loc[0]
	}
	if loc := yearRe.FindStringSubmatchIndex(name); loc != nil && loc[2] > 0 && loc[2] < cut {
		cut = loc[2]
	}
	return name[:cut]
}

// SeasonEpisode extracts season/episode numbers from a file name (0 when absent).
func SeasonEpisode(name string) (int, int) {
	m := seasonEpRe.FindStringSubmatch(name)
	if m == nil {
		return 0, 0
	}
	var s, e int
	switch {
	case m[1] != "":
		s, _ = strconv.Atoi(m[1])
		e, _ = strconv.Atoi(m[2])
	case m[3] != "":
		s, _ = strconv.Atoi(m[3])
		e, _ = strconv.Atoi(m[4])
	case m[5] != "":
		e, _ = strconv.Atoi(m[5])
	}
	return s, e
}

func describeFile(f FileChoice, video ParsedName) FileMeta {
	meta := FileMeta{
		Name:   f.Name,
		Format: strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), "."),
		Match:  MatchUnknown,
	}
	if m := seasonEpRe.FindStringSubmatch(f.Name); m != nil {
		switch {
		case m[1] != "":
			meta.Season, _ = strconv.Atoi(m[1])
			meta.Episode, _ = strconv.Atoi(m[2])
		case m[3] != "":
			meta.Season, _ = strconv.Atoi(m[3])
			meta.Episode, _ = strconv.Atoi(m[4])
		case m[5] != "":
			meta.Episode, _ = strconv.Atoi(m[5])
		}
	}
	if video.TV && video.Episode > 0 && meta.Episode > 0 {
		sameSeason := meta.Season == 0 || video.Season == 0 || meta.Season == video.Season
		if sameSeason && meta.Episode == video.Episode {
			meta.Match = MatchEpisode
		} else {
			meta.Match = MatchOther
		}
	}
	if raw, err := os.ReadFile(f.Path); err == nil {
		cues := subtitle.ParseSubtitle(f.Name, DecodeText(raw))
		meta.Cues = len(cues)
		meta.Lang = detectCueLang(cues)
		meta.Sample = sampleCues(cues, 3)
	}
	if hasTraditionalHint(f.Name) {
		switch meta.Lang {
		case "zh":
			meta.Lang = "zh-tw"
		case "bilingual":
			meta.Lang = "bilingual-tw"
		default:
			if strings.HasPrefix(meta.Lang, "bi:zh+") {
				meta.Lang = "bi:zh-tw+" + strings.TrimPrefix(meta.Lang, "bi:zh+")
			}
		}
	}
	meta.LangLabel = langLabel(meta.Lang)
	return meta
}

func hasTraditionalHint(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"繁", "cht", "big5", ".tc.", "zh-tw", "zh_tw"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

func sampleCues(cues []subtitle.Cue, n int) []string {
	if len(cues) == 0 {
		return nil
	}
	start := len(cues) / 3
	out := []string{}
	for i := start; i < len(cues) && len(out) < n; i++ {
		text := strings.TrimSpace(strings.ReplaceAll(cues[i].Text, "\n", " / "))
		if text == "" {
			continue
		}
		if r := []rune(text); len(r) > 80 {
			text = string(r[:80]) + "…"
		}
		out = append(out, text)
	}
	return out
}

func langLabel(lang string) string {
	switch lang {
	case "bilingual":
		return "中英双语"
	case "bilingual-tw":
		return "繁英双语"
	case "zh":
		return "中文"
	case "zh-tw":
		return "繁体中文"
	case "en":
		return "英文"
	case "other":
		return "其他语言"
	}
	if a, b, ok := splitBi(lang); ok {
		return shortLang(a) + shortLang(b) + "双语"
	}
	if info, ok := subtitle.LangByLib(lang); ok {
		return info.Label
	}
	return "未知"
}

func splitBi(l string) (string, string, bool) {
	rest, ok := strings.CutPrefix(l, "bi:")
	if !ok {
		return "", "", false
	}
	a, b, ok := strings.Cut(rest, "+")
	return a, b, ok
}

func shortLang(l string) string {
	switch l {
	case "zh":
		return "中"
	case "zh-tw":
		return "繁"
	case "en":
		return "英"
	}
	if info, ok := subtitle.LangByLib(l); ok {
		return info.Short
	}
	return "?"
}

func matchRank(m string) int {
	switch m {
	case MatchEpisode:
		return 0
	case MatchUnknown:
		return 1
	}
	return 2
}

func langRank(l string) int {
	if strings.HasPrefix(l, "bi:") {
		return 0
	}
	switch l {
	case "bilingual", "bilingual-tw":
		return 0
	case "zh", "zh-tw":
		return 1
	case "en":
		return 2
	}
	return 3
}
