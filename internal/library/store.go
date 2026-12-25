package library

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS works(
	id INTEGER PRIMARY KEY,
	key TEXT UNIQUE,
	title TEXT NOT NULL,
	year INTEGER NOT NULL DEFAULT 0,
	type TEXT NOT NULL DEFAULT 'tv',
	updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS episodes(
	id INTEGER PRIMARY KEY,
	work_id INTEGER NOT NULL,
	season INTEGER NOT NULL DEFAULT 0,
	episode INTEGER NOT NULL DEFAULT 0,
	video_path TEXT NOT NULL DEFAULT '',
	video_size INTEGER NOT NULL DEFAULT 0,
	video_mtime INTEGER NOT NULL DEFAULT 0,
	missing INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'none',
	updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ep_work ON episodes(work_id, season, episode);
CREATE INDEX IF NOT EXISTS idx_ep_video ON episodes(video_path);
CREATE TABLE IF NOT EXISTS subtitles(
	id INTEGER PRIMARY KEY,
	episode_id INTEGER NOT NULL,
	kind TEXT NOT NULL,
	track_no INTEGER NOT NULL DEFAULT -1,
	lang TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT '',
	origin TEXT NOT NULL DEFAULT '',
	label TEXT NOT NULL DEFAULT '',
	cues INTEGER NOT NULL DEFAULT 0,
	sample TEXT NOT NULL DEFAULT '',
	lib_path TEXT NOT NULL DEFAULT '',
	beside_path TEXT NOT NULL DEFAULT '',
	bitmap INTEGER NOT NULL DEFAULT 0,
	mtime INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sub_ep ON subtitles(episode_id);
CREATE INDEX IF NOT EXISTS idx_sub_lib ON subtitles(lib_path);
CREATE INDEX IF NOT EXISTS idx_sub_beside ON subtitles(beside_path);
CREATE TABLE IF NOT EXISTS glossaries(
	id INTEGER PRIMARY KEY,
	work_id INTEGER NOT NULL,
	src TEXT NOT NULL,
	dst TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_gloss_work ON glossaries(work_id);
CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS folder_rules(
	dir TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	year INTEGER NOT NULL DEFAULT 0,
	season INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS ai_cache(key TEXT PRIMARY KEY, value TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS online_packs(
	key TEXT PRIMARY KEY,
	provider TEXT NOT NULL,
	cand_id TEXT NOT NULL,
	name TEXT NOT NULL,
	files_json TEXT NOT NULL,
	bytes INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS fx_presets(
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	config_json TEXT NOT NULL,
	source TEXT NOT NULL DEFAULT 'user',
	schema_version INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL
);
`

type Work struct {
	ID        int64  `json:"id"`
	Key       string `json:"-"`
	Title     string `json:"title"`
	Year      int    `json:"year"`
	Type      string `json:"type"`
	UpdatedAt int64  `json:"updatedAt"`
}

type Episode struct {
	ID         int64  `json:"id"`
	WorkID     int64  `json:"workId"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
	VideoPath  string `json:"videoPath"`
	VideoSize  int64  `json:"-"`
	VideoMtime int64  `json:"-"`
	Missing    bool   `json:"missing"`
	Status     string `json:"status"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type Sub struct {
	ID         int64    `json:"id"`
	EpisodeID  int64    `json:"episodeId"`
	Kind       string   `json:"kind"`
	TrackNo    int      `json:"trackNo"`
	Lang       string   `json:"lang"`
	Format     string   `json:"format"`
	Origin     string   `json:"origin"`
	Label      string   `json:"label"`
	Cues       int      `json:"cues"`
	Sample     []string `json:"sample,omitempty"`
	LibPath    string   `json:"libPath,omitempty"`
	BesidePath string   `json:"besidePath,omitempty"`
	Bitmap     bool     `json:"bitmap"`
	Mtime      int64    `json:"mtime"`
}

func openDB(dir string) (*sql.DB, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "library.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(0)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化字幕库数据库失败: %w", err)
	}
	return db, nil
}

func now() int64 { return time.Now().UnixMilli() }

const epCols = "id, work_id, season, episode, video_path, video_size, video_mtime, missing, status, updated_at"

func scanEpisode(row interface{ Scan(...any) error }) (Episode, error) {
	var e Episode
	var missing int
	err := row.Scan(&e.ID, &e.WorkID, &e.Season, &e.Episode, &e.VideoPath, &e.VideoSize, &e.VideoMtime, &missing, &e.Status, &e.UpdatedAt)
	e.Missing = missing != 0
	return e, err
}

const subCols = "id, episode_id, kind, track_no, lang, format, origin, label, cues, sample, lib_path, beside_path, bitmap, mtime"

func scanSub(row interface{ Scan(...any) error }) (Sub, error) {
	var s Sub
	var sample string
	var bitmap int
	err := row.Scan(&s.ID, &s.EpisodeID, &s.Kind, &s.TrackNo, &s.Lang, &s.Format, &s.Origin, &s.Label, &s.Cues, &sample, &s.LibPath, &s.BesidePath, &bitmap, &s.Mtime)
	s.Bitmap = bitmap != 0
	if sample != "" {
		_ = json.Unmarshal([]byte(sample), &s.Sample)
	}
	return s, err
}

func (l *Library) getWork(id int64) (Work, error) {
	var w Work
	err := l.db.QueryRow("SELECT id, key, title, year, type, updated_at FROM works WHERE id=?", id).
		Scan(&w.ID, &w.Key, &w.Title, &w.Year, &w.Type, &w.UpdatedAt)
	if err == sql.ErrNoRows {
		return w, fmt.Errorf("作品不存在")
	}
	return w, err
}

func (l *Library) workByKey(key string) (Work, bool) {
	var w Work
	err := l.db.QueryRow("SELECT id, key, title, year, type, updated_at FROM works WHERE key=?", key).
		Scan(&w.ID, &w.Key, &w.Title, &w.Year, &w.Type, &w.UpdatedAt)
	return w, err == nil
}

func (l *Library) ensureWork(key, title string, year int, typ string) (Work, error) {
	if w, ok := l.workByKey(key); ok {
		if w.Year == 0 && year > 0 {
			_, _ = l.db.Exec("UPDATE works SET year=? WHERE id=?", year, w.ID)
			w.Year = year
		}
		return w, nil
	}
	res, err := l.db.Exec("INSERT INTO works(key, title, year, type, updated_at) VALUES(?,?,?,?,?)", key, title, year, typ, now())
	if err != nil {
		return Work{}, err
	}
	id, _ := res.LastInsertId()
	return Work{ID: id, Key: key, Title: title, Year: year, Type: typ, UpdatedAt: now()}, nil
}

func (l *Library) touchWork(id int64) {
	_, _ = l.db.Exec("UPDATE works SET updated_at=? WHERE id=?", now(), id)
}

func (l *Library) getEpisode(id int64) (Episode, error) {
	e, err := scanEpisode(l.db.QueryRow("SELECT "+epCols+" FROM episodes WHERE id=?", id))
	if err == sql.ErrNoRows {
		return e, fmt.Errorf("剧集不存在")
	}
	return e, err
}

func (l *Library) episodesWhere(where string, args ...any) ([]Episode, error) {
	rows, err := l.db.Query("SELECT "+epCols+" FROM episodes WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Episode
	for rows.Next() {
		e, err := scanEpisode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (l *Library) episodesByIDs(ids []int64) ([]Episode, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("请先选择剧集")
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	eps, err := l.episodesWhere("id IN ("+ph+") ORDER BY season, episode, id", args...)
	if err != nil {
		return nil, err
	}
	if len(eps) == 0 {
		return nil, fmt.Errorf("所选剧集不存在")
	}
	return eps, nil
}

func (l *Library) subsWhere(where string, args ...any) ([]Sub, error) {
	rows, err := l.db.Query("SELECT "+subCols+" FROM subtitles WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sub
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (l *Library) subsOf(epID int64) ([]Sub, error) {
	return l.subsWhere("episode_id=? ORDER BY kind='file', track_no, id", epID)
}

func (l *Library) getSub(id int64) (Sub, error) {
	s, err := scanSub(l.db.QueryRow("SELECT "+subCols+" FROM subtitles WHERE id=?", id))
	if err == sql.ErrNoRows {
		return s, fmt.Errorf("字幕不存在")
	}
	return s, err
}

func (l *Library) insertSub(s Sub) (int64, error) {
	sample, _ := json.Marshal(s.Sample)
	if len(s.Sample) == 0 {
		sample = nil
	}
	res, err := l.db.Exec(`INSERT INTO subtitles(episode_id, kind, track_no, lang, format, origin, label, cues, sample, lib_path, beside_path, bitmap, mtime, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.EpisodeID, s.Kind, s.TrackNo, s.Lang, s.Format, s.Origin, s.Label, s.Cues, string(sample), s.LibPath, s.BesidePath, boolInt(s.Bitmap), s.Mtime, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (l *Library) updateSubMeta(s Sub) error {
	sample, _ := json.Marshal(s.Sample)
	if len(s.Sample) == 0 {
		sample = nil
	}
	_, err := l.db.Exec(`UPDATE subtitles SET episode_id=?, lang=?, format=?, origin=?, label=?, cues=?, sample=?, lib_path=?, beside_path=?, mtime=? WHERE id=?`,
		s.EpisodeID, s.Lang, s.Format, s.Origin, s.Label, s.Cues, string(sample), s.LibPath, s.BesidePath, s.Mtime, s.ID)
	return err
}

func (l *Library) setBeside(id int64, path string) error {
	_, err := l.db.Exec("UPDATE subtitles SET beside_path=? WHERE id=?", path, id)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// refreshStatus recomputes and stores an episode's status.
func (l *Library) refreshStatus(epID int64) string {
	ep, err := l.getEpisode(epID)
	if err != nil {
		return ""
	}
	subs, _ := l.subsOf(epID)
	st := computeStatus(ep, subs)
	if st != ep.Status {
		_, _ = l.db.Exec("UPDATE episodes SET status=?, updated_at=? WHERE id=?", st, now(), epID)
	}
	return st
}

func computeStatus(ep Episode, subs []Sub) string {
	if ep.Missing {
		return "missing"
	}
	zh, en := false, false
	for _, s := range subs {
		if s.Bitmap {
			continue
		}
		switch langFamily(s.Lang) {
		case "bi":
			return "done"
		case "zh":
			zh = true
		case "en":
			en = true
		}
	}
	switch {
	case zh && en:
		return "merge"
	case zh:
		return "zh"
	case en:
		return "en"
	}
	return "none"
}

// langFamily folds detailed language codes: bi (any bilingual) / zh / en / a common language code / other.
func langFamily(lang string) string {
	switch lang {
	case "bi", "bi-tw":
		return "bi"
	case "zh", "zh-tw":
		return "zh"
	case "en":
		return "en"
	}
	if isBilingual(lang) {
		return "bi"
	}
	if _, ok := commonLang(lang); ok {
		return lang
	}
	return "other"
}

func (l *Library) cleanupOrphans() {
	_, _ = l.db.Exec(`DELETE FROM episodes WHERE missing=1 AND id NOT IN (SELECT DISTINCT episode_id FROM subtitles WHERE kind='file')`)
	_, _ = l.db.Exec(`DELETE FROM subtitles WHERE episode_id NOT IN (SELECT id FROM episodes)`)
	_, _ = l.db.Exec(`DELETE FROM works WHERE id NOT IN (SELECT DISTINCT work_id FROM episodes)`)
	_, _ = l.db.Exec(`DELETE FROM glossaries WHERE work_id NOT IN (SELECT id FROM works)`)
}
