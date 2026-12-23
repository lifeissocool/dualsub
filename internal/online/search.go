package online

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

func Search(ctx context.Context, cfg Config, q Query) (SearchResult, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" {
		text = q.FileName
	}
	if text == "" && q.VideoPath != "" {
		text = q.VideoPath
	}
	if strings.TrimSpace(text) == "" {
		return SearchResult{}, fmt.Errorf("请输入影片名，或先选择一个视频文件")
	}
	parsed := ParseName(text)
	if q.FileName != "" && parsed.FileName == "" {
		parsed.FileName = q.FileName
	}
	if q.VideoPath != "" {
		parsed.FileName = firstNonEmpty(parsed.FileName, q.VideoPath)
	}

	movieHash := ""
	if q.VideoPath != "" {
		if h, _, err := OpenSubtitlesHash(q.VideoPath); err == nil {
			movieHash = h
		}
	}

	type part struct {
		name  string
		items []Candidate
		err   error
	}
	ch := make(chan part, 4)
	var wg sync.WaitGroup
	run := func(name string, fn func() ([]Candidate, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := fn()
			ch <- part{name: name, items: items, err: err}
		}()
	}
	if cfg.EnableAssrt {
		run("Assrt", func() ([]Candidate, error) { return searchAssrt(ctx, cfg, parsed) })
	}
	if cfg.EnableOpensubtitles {
		run("OpenSubtitles", func() ([]Candidate, error) { return searchOpenSubtitles(ctx, cfg, parsed, movieHash) })
	}
	if cfg.EnableSubdl {
		run("SubDL", func() ([]Candidate, error) { return searchSubdl(ctx, cfg, parsed) })
	}
	if cfg.EnableShooter && q.VideoPath != "" {
		run("射手", func() ([]Candidate, error) {
			zh, err1 := searchShooter(ctx, q.VideoPath, "zh")
			en, err2 := searchShooter(ctx, q.VideoPath, "en")
			if err1 != nil && err2 != nil {
				return nil, err1
			}
			return append(zh, en...), nil
		})
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	result := SearchResult{Query: parsed, Items: []Candidate{}}
	enabled := 0
	if cfg.EnableAssrt {
		enabled++
	}
	if cfg.EnableOpensubtitles {
		enabled++
	}
	if cfg.EnableSubdl {
		enabled++
	}
	if cfg.EnableShooter && q.VideoPath != "" {
		enabled++
	}
	if enabled == 0 {
		return result, fmt.Errorf("没有启用任何字幕源")
	}

	shooterItems := 0
	shooterFailed := false
	for p := range ch {
		if p.err != nil {
			result.Warnings = append(result.Warnings, p.name+"： "+p.err.Error())
			if p.name == "射手" {
				shooterFailed = true
			}
			continue
		}
		if p.name == "射手" {
			shooterItems = len(p.items)
		}
		result.Items = append(result.Items, p.items...)
	}
	if cfg.EnableShooter && q.VideoPath != "" && !shooterFailed && shooterItems == 0 {
		result.Warnings = append(result.Warnings, "射手：未匹配到该视频文件的哈希")
	}
	scoreAndSort(result.Items, parsed, q.Languages)
	if len(result.Items) == 0 && len(result.Warnings) > 0 {
		return result, fmt.Errorf("没有搜到字幕。%s", strings.Join(result.Warnings, "；"))
	}
	return result, nil
}

func scoreAndSort(items []Candidate, parsed ParsedName, languages string) {
	want := langCodes("", "")
	if languages != "" {
		want = strings.Split(languages, ",")
	}
	needle := strings.ToLower(parsed.Query)
	file := strings.ToLower(parsed.FileName)
	for i := range items {
		score := 0
		if items[i].HashMatch {
			score += 1000
		}
		rel := strings.ToLower(items[i].Release + " " + items[i].Title)
		if file != "" && strings.Contains(rel, strings.TrimSuffix(file, ".mkv")) {
			score += 200
		}
		for _, token := range strings.Fields(needle) {
			if len(token) >= 2 && strings.Contains(rel, strings.ToLower(token)) {
				score += 15
			}
		}
		if parsed.Season > 0 && items[i].Season == parsed.Season {
			score += 40
		}
		if parsed.Episode > 0 && items[i].Episode == parsed.Episode {
			score += 80
		}
		lang := strings.ToLower(items[i].Language)
		for _, w := range want {
			w = strings.ToLower(strings.TrimSpace(w))
			if w != "" && (strings.Contains(lang, w) || (w == "zh" && (strings.Contains(lang, "中") || strings.Contains(lang, "chi")))) {
				score += 25
			}
		}
		if items[i].Bilingual {
			score += 20
		}
		if items[i].Downloads > 0 {
			score += min(items[i].Downloads/50, 40)
		}
		items[i].Score = score
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score == items[j].Score {
			return items[i].Downloads > items[j].Downloads
		}
		return items[i].Score > items[j].Score
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
