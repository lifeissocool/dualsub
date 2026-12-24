package library

import (
	"fmt"
	"sort"
	"strings"

	"dualsub/internal/online"
)

// CachedPackOpen is a downloaded pack from <libRoot>/_packs opened for importing, with the work it most likely belongs to.
type CachedPackOpen struct {
	Pack       PackView `json:"pack"`
	Matched    bool     `json:"matched"`
	WorkID     int64    `json:"workId"`
	WorkTitle  string   `json:"workTitle"`
	WorkType   string   `json:"workType"`
	Season     int      `json:"season"`
	EpisodeIDs []int64  `json:"episodeIds"`
	Query      string   `json:"query"`
}

// OpenCachedPack loads a cached pack into memory and guesses the work / season it is for.
// Season -1 means every season (packs like S01-S03).
func (l *Library) OpenCachedPack(key string) (CachedPackOpen, error) {
	p, ok := l.loadCachedPack(key)
	if !ok {
		return CachedPackOpen{}, fmt.Errorf("缓存的字幕包已不存在")
	}
	l.putPack(p)
	out := CachedPackOpen{Query: packQuery(p)}
	if w, ok := l.guessPackWork(p); ok {
		out.Matched, out.WorkID, out.WorkTitle, out.WorkType = true, w.ID, w.Title, w.Type
		out.Season = -1
		if w.Type == "tv" {
			out.Season = l.guessPackSeason(p, w.ID)
		}
		ids, err := l.packTargetIDs(w.ID, out.Season)
		if err != nil {
			return out, err
		}
		out.EpisodeIDs = ids
	}
	view, err := l.packView(p, out.EpisodeIDs)
	out.Pack = view
	return out, err
}

// packTargetIDs lists the present episodes of a work (one season, or all when season < 0).
func (l *Library) packTargetIDs(workID int64, season int) ([]int64, error) {
	var eps []Episode
	var err error
	if season < 0 {
		eps, err = l.episodesWhere("work_id=? AND missing=0 ORDER BY season, episode, id", workID)
	} else {
		eps, err = l.episodesWhere("work_id=? AND season=? AND missing=0 ORDER BY episode, id", workID, season)
	}
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(eps))
	for _, e := range eps {
		ids = append(ids, e.ID)
	}
	return ids, nil
}

// packQuery is a search text for the work picker, e.g. "Stranger Things" from "Stranger.Things.S04.chs.eng.zip".
func packQuery(p *Pack) string {
	for _, name := range append([]string{p.Name}, firstFileName(p)) {
		if name == "" {
			continue
		}
		name = online.TitlePrefix(name)
		if loc := seasonTokenRe.FindStringIndex(name); loc != nil {
			name = name[:loc[0]]
		}
		t := strings.TrimSpace(strings.NewReplacer(".", " ", "_", " ", "[", " ", "]", " ").Replace(name))
		if t != "" {
			return strings.Join(strings.Fields(t), " ")
		}
	}
	return ""
}

func firstFileName(p *Pack) string {
	if len(p.Files) == 0 {
		return ""
	}
	return p.Files[0].Name
}

// guessPackWork picks the work whose title appears in the pack name (or its first file name); the longest title wins.
func (l *Library) guessPackWork(p *Pack) (Work, bool) {
	rows, err := l.db.Query("SELECT id, title FROM works")
	if err != nil {
		return Work{}, false
	}
	type cand struct {
		id    int64
		title string
	}
	var works []cand
	for rows.Next() {
		var c cand
		if rows.Scan(&c.id, &c.title) == nil {
			works = append(works, c)
		}
	}
	rows.Close()
	texts := []string{p.Name}
	for i, f := range p.Files {
		if i >= 3 {
			break
		}
		texts = append(texts, f.Name)
	}
	var best cand
	bestLen := 0
	for _, text := range texts {
		for _, c := range works {
			n := len([]rune(strings.TrimSpace(normWords(c.title))))
			if n > bestLen && titleMatches(text, c.title) {
				best, bestLen = c, n
			}
		}
		if bestLen > 0 {
			break
		}
	}
	if bestLen == 0 {
		return Work{}, false
	}
	w, err := l.getWork(best.id)
	return w, err == nil
}

// guessPackSeason reads the season from the pack name, then from its files; -1 when it spans several seasons.
func (l *Library) guessPackSeason(p *Pack, workID int64) int {
	if m := seasonTokenRe.FindStringSubmatch(p.Name); m != nil {
		lo, hi := atoiSafe(m[1]), atoiSafe(m[2])
		if m[3] != "" {
			lo = seasonNum(m[3])
		}
		if hi > lo {
			return -1
		}
		if lo > 0 {
			return lo
		}
	}
	counts := map[int]int{}
	for _, m := range p.Metas {
		if m.Season > 0 {
			counts[m.Season]++
		}
	}
	if len(counts) > 1 {
		return -1
	}
	for s := range counts {
		return s
	}
	var seasons []int
	rows, err := l.db.Query("SELECT DISTINCT season FROM episodes WHERE work_id=? AND missing=0", workID)
	if err == nil {
		for rows.Next() {
			var s int
			if rows.Scan(&s) == nil {
				seasons = append(seasons, s)
			}
		}
		rows.Close()
	}
	sort.Ints(seasons)
	if len(seasons) == 1 {
		return seasons[0]
	}
	return -1
}
