package library

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type ListQuery struct {
	Q      string
	Status string
	Type   string
	Sort   string
	Offset int
	Limit  int
}

type WorkItem struct {
	Work
	Seasons  int `json:"seasons"`
	Total    int `json:"total"`
	Done     int `json:"done"`
	Missing  int `json:"missing"`
	Mergable int `json:"mergeable"`
	Todo     int `json:"todo"`
}

type WorkList struct {
	Items  []WorkItem     `json:"items"`
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
}

const workAgg = `SELECT w.id, w.title, w.year, w.type, w.updated_at,
	COUNT(DISTINCT CASE WHEN e.missing=0 THEN e.season END) AS seasons,
	SUM(CASE WHEN e.missing=0 THEN 1 ELSE 0 END) AS total,
	SUM(CASE WHEN e.missing=0 AND e.status='done' THEN 1 ELSE 0 END) AS done,
	SUM(CASE WHEN e.missing=1 THEN 1 ELSE 0 END) AS miss,
	SUM(CASE WHEN e.missing=0 AND e.status='merge' THEN 1 ELSE 0 END) AS mergeable
	FROM works w JOIN episodes e ON e.work_id=w.id`

func (l *Library) ListWorks(q ListQuery) (WorkList, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 40
	}
	var where []string
	var args []any
	if s := strings.TrimSpace(q.Q); s != "" {
		const byFile = "w.id IN (SELECT work_id FROM episodes WHERE video_path LIKE ? ESCAPE '\\')"
		for _, tok := range strings.Fields(s) {
			like := "%" + likeEscape(tok) + "%"
			if y, err := strconv.Atoi(tok); err == nil && y >= 1900 && y <= 2100 {
				where = append(where, "(w.title LIKE ? ESCAPE '\\' OR w.year=? OR "+byFile+")")
				args = append(args, like, y, like)
				continue
			}
			where = append(where, "(w.title LIKE ? ESCAPE '\\' OR "+byFile+")")
			args = append(args, like, like)
		}
	}
	switch q.Type {
	case "tv", "movie":
		where = append(where, "w.type=?")
		args = append(args, q.Type)
	}
	base := workAgg
	if len(where) > 0 {
		base += " WHERE " + strings.Join(where, " AND ")
	}
	base += " GROUP BY w.id"
	having := map[string]string{
		"todo":    " HAVING total-done > 0",
		"done":    " HAVING total > 0 AND total = done",
		"missing": " HAVING miss > 0",
	}
	out := WorkList{Counts: map[string]int{}}
	for k, h := range map[string]string{"all": "", "todo": having["todo"], "done": having["done"], "missing": having["missing"]} {
		var n int
		if err := l.db.QueryRow("SELECT COUNT(*) FROM ("+base+h+")", args...).Scan(&n); err != nil {
			return out, err
		}
		out.Counts[k] = n
	}
	sql := base + having[q.Status]
	out.Total = out.Counts["all"]
	if h, ok := having[q.Status]; ok && h != "" {
		out.Total = out.Counts[q.Status]
	}
	switch q.Sort {
	case "todo":
		sql += " ORDER BY (total-done) DESC, w.updated_at DESC"
	case "name":
		sql += " ORDER BY w.title COLLATE NOCASE, w.year"
	default:
		sql += " ORDER BY w.updated_at DESC, w.id DESC"
	}
	sql += " LIMIT ? OFFSET ?"
	rows, err := l.db.Query(sql, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Items = []WorkItem{}
	for rows.Next() {
		var it WorkItem
		if err := rows.Scan(&it.ID, &it.Title, &it.Year, &it.Type, &it.UpdatedAt, &it.Seasons, &it.Total, &it.Done, &it.Missing, &it.Mergable); err != nil {
			return out, err
		}
		it.Todo = it.Total - it.Done
		out.Items = append(out.Items, it)
	}
	return out, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likeEscape(s string) string { return likeEscaper.Replace(s) }

type SeasonInfo struct {
	Season  int `json:"season"`
	Total   int `json:"total"`
	Done    int `json:"done"`
	Missing int `json:"missing"`
}

type WorkDetail struct {
	Work     Work         `json:"work"`
	Seasons  []SeasonInfo `json:"seasons"`
	LibDir   string       `json:"libDir"`
	Glossary int          `json:"glossary"`
}

func (l *Library) WorkDetail(id int64) (WorkDetail, error) {
	w, err := l.getWork(id)
	if err != nil {
		return WorkDetail{}, err
	}
	d := WorkDetail{Work: w, LibDir: filepath.Join(l.Settings().LibRoot, workDirName(w)), Seasons: []SeasonInfo{}}
	rows, err := l.db.Query(`SELECT season, SUM(CASE WHEN missing=0 THEN 1 ELSE 0 END), SUM(CASE WHEN missing=0 AND status='done' THEN 1 ELSE 0 END), SUM(missing)
		FROM episodes WHERE work_id=? GROUP BY season ORDER BY season`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var s SeasonInfo
		if err := rows.Scan(&s.Season, &s.Total, &s.Done, &s.Missing); err != nil {
			return d, err
		}
		d.Seasons = append(d.Seasons, s)
	}
	_ = l.db.QueryRow("SELECT COUNT(*) FROM glossaries WHERE work_id=?", id).Scan(&d.Glossary)
	return d, rows.Err()
}

type SubView struct {
	Sub
	Name        string `json:"name"`
	LangLabel   string `json:"langLabel"`
	OriginLabel string `json:"originLabel"`
	Beside      bool   `json:"beside"`
	InLibrary   bool   `json:"inLibrary"`
}

type EpisodeView struct {
	Episode
	VideoName string    `json:"videoName"`
	Code      string    `json:"code"`
	Subs      []SubView `json:"subs"`
}

func viewSub(s Sub) SubView {
	originLbl := OriginLabel(s.Origin)
	if s.Origin == "fx" {
		if s.Label != "" && !fxLabelIsFilename(s.Label) {
			originLbl = "特效 · " + s.Label
		} else {
			originLbl = "特效字幕"
		}
	}
	v := SubView{Sub: s, LangLabel: LangLabel(s.Lang), OriginLabel: originLbl, Beside: s.BesidePath != "", InLibrary: s.LibPath != ""}
	switch {
	case s.Kind == "embedded":
		v.Name = fmt.Sprintf("#%d %s", s.TrackNo, s.Label)
	case s.LibPath != "":
		v.Name = filepath.Base(s.LibPath)
	default:
		v.Name = filepath.Base(s.BesidePath)
	}
	return v
}

func epCode(w Work, e Episode) string {
	if w.Type == "movie" {
		return "电影"
	}
	return fmt.Sprintf("S%02dE%02d", e.Season, e.Episode)
}

func (l *Library) Episodes(workID int64, season int) ([]EpisodeView, error) {
	w, err := l.getWork(workID)
	if err != nil {
		return nil, err
	}
	var eps []Episode
	if season < 0 {
		eps, err = l.episodesWhere("work_id=? ORDER BY season, episode, id", workID)
	} else {
		eps, err = l.episodesWhere("work_id=? AND season=? ORDER BY episode, id", workID, season)
	}
	if err != nil {
		return nil, err
	}
	out := make([]EpisodeView, 0, len(eps))
	for _, e := range eps {
		out = append(out, l.episodeView(w, e))
	}
	return out, nil
}

func (l *Library) episodeView(w Work, e Episode) EpisodeView {
	subs, _ := l.subsOf(e.ID)
	v := EpisodeView{Episode: e, Code: epCode(w, e), Subs: make([]SubView, 0, len(subs))}
	if e.VideoPath != "" {
		v.VideoName = filepath.Base(e.VideoPath)
	}
	for _, s := range subs {
		v.Subs = append(v.Subs, viewSub(s))
	}
	return v
}

func (l *Library) EpisodeView(id int64) (EpisodeView, error) {
	e, err := l.getEpisode(id)
	if err != nil {
		return EpisodeView{}, err
	}
	w, err := l.getWork(e.WorkID)
	if err != nil {
		return EpisodeView{}, err
	}
	return l.episodeView(w, e), nil
}
