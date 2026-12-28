package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"dualsub/internal/job"
	"dualsub/internal/media"
	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

type ScanStatus struct {
	Scanning bool      `json:"scanning"`
	LastScan time.Time `json:"lastScan"`
	JobID    string    `json:"jobId,omitempty"`
	LibRoot  string    `json:"libRoot"`
	Works    int       `json:"works"`
	Episodes int       `json:"episodes"`
	Subs     int       `json:"subs"`
}

func (l *Library) Status() ScanStatus {
	l.scanMu.Lock()
	st := ScanStatus{Scanning: l.scanning, LastScan: l.lastScan, JobID: l.scanJob}
	l.scanMu.Unlock()
	st.LibRoot = l.Settings().LibRoot
	_ = l.db.QueryRow("SELECT COUNT(*) FROM works").Scan(&st.Works)
	_ = l.db.QueryRow("SELECT COUNT(*) FROM episodes WHERE missing=0").Scan(&st.Episodes)
	_ = l.db.QueryRow("SELECT COUNT(*) FROM subtitles WHERE kind='file'").Scan(&st.Subs)
	return st
}

// StartScan runs an incremental scan of media roots and the library directory as a background task.
func (l *Library) StartScan() (job.Snapshot, error) {
	l.scanMu.Lock()
	if l.scanning {
		id := l.scanJob
		l.scanMu.Unlock()
		if s, ok := l.jobs.Get(id); ok {
			return s, nil
		}
		return job.Snapshot{}, fmt.Errorf("正在扫描中")
	}
	l.scanning = true
	l.scanMu.Unlock()
	snap, err := l.jobs.StartTask("扫描媒体库", "scan", []job.TaskItem{{Key: "scan", Label: "媒体库 + 字幕库"}},
		func(ctx context.Context, _ int, report job.Report) (job.TaskResult, error) {
			msg, err := l.scan(ctx, report)
			return job.TaskResult{Message: msg}, err
		},
		func(job.Snapshot) {
			l.scanMu.Lock()
			l.scanning = false
			l.lastScan = time.Now()
			l.scanMu.Unlock()
		})
	if err != nil {
		l.scanMu.Lock()
		l.scanning = false
		l.scanMu.Unlock()
		return snap, err
	}
	l.scanMu.Lock()
	l.scanJob = snap.ID
	l.scanMu.Unlock()
	return snap, nil
}

type dirFiles struct {
	videos []string
	subs   []string
}

var skipDirs = map[string]bool{"@eaDir": true, "#recycle": true, "$RECYCLE.BIN": true, "lost+found": true, "System Volume Information": true}

func (l *Library) scan(ctx context.Context, report job.Report) (string, error) {
	libRoot := l.Settings().LibRoot
	_ = os.MkdirAll(libRoot, 0755)
	dirs := map[string]*dirFiles{}
	var videos []string
	report(0, "正在遍历媒体目录")
	for _, root := range l.MediaRoots() {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			name := d.Name()
			if d.IsDir() {
				if p != root && (strings.HasPrefix(name, ".") || skipDirs[name] || l.inLibRoot(p)) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, ".") {
				return nil
			}
			dir := filepath.Dir(p)
			df := dirs[dir]
			if media.IsVideo(p) {
				if df == nil {
					df = &dirFiles{}
					dirs[dir] = df
				}
				df.videos = append(df.videos, p)
				videos = append(videos, p)
			} else if subtitleExt(name) != "" {
				if df == nil {
					df = &dirFiles{}
					dirs[dir] = df
				}
				df.subs = append(df.subs, p)
			}
			return nil
		})
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	known, err := l.episodesWhere("video_path != ''")
	if err != nil {
		return "", err
	}
	byPath := map[string]Episode{}
	for _, e := range known {
		byPath[e.VideoPath] = e
	}
	pl := l.newPlacer()
	for dir, df := range dirs {
		vs := append([]string(nil), df.videos...)
		sort.Strings(vs)
		pl.dirs[dir] = vs
	}
	keys := map[int64]string{}
	seen := map[string]bool{}
	probed, besideNew, regrouped := 0, 0, 0
	for i, v := range videos {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		report(0.05+0.75*float64(i)/float64(len(videos)), fmt.Sprintf("检查视频 %d/%d：%s", i+1, len(videos), filepath.Base(v)))
		seen[v] = true
		st, err := os.Stat(v)
		if err != nil {
			continue
		}
		ep, ok := byPath[v]
		place := pl.place(v)
		if !ok || ep.VideoSize != st.Size() || ep.VideoMtime != st.ModTime().Unix() {
			ep, err = l.indexVideo(ctx, v, st, ep, ok, place)
			if err != nil {
				continue
			}
			probed++
		} else {
			if ep.Missing {
				_, _ = l.db.Exec("UPDATE episodes SET missing=0 WHERE id=?", ep.ID)
				ep.Missing = false
			}
			if ne, changed, err := l.replace(ep, place, keys); err == nil && changed {
				ep = ne
				regrouped++
			}
		}
		besideNew += l.importBeside(ep, assignSubs(v, dirs[filepath.Dir(v)]))
	}
	report(0.82, "标记缺失视频")
	missingNow := 0
	for _, e := range known {
		if !seen[e.VideoPath] && !e.Missing {
			_, _ = l.db.Exec("UPDATE episodes SET missing=1, updated_at=? WHERE id=?", now(), e.ID)
			missingNow++
		}
	}
	report(0.86, "扫描字幕库目录")
	libNew := l.scanLibRoot(ctx)
	report(0.94, "清理与汇总")
	l.verifyFiles()
	l.cleanupOrphans()
	l.refreshAllStatus()
	msg := fmt.Sprintf("视频 %d 个，新索引 %d，视频旁新字幕 %d，字幕库新文件 %d，新缺失 %d", len(videos), probed, besideNew, libNew, missingNow)
	if regrouped > 0 {
		msg += fmt.Sprintf("，重新归类 %d", regrouped)
	}
	return msg, nil
}

// assignSubs returns the subtitle files in the directory that belong to video v (longest stem wins).
func assignSubs(v string, df *dirFiles) []string {
	if df == nil {
		return nil
	}
	stem := strings.TrimSuffix(filepath.Base(v), filepath.Ext(v))
	var out []string
	for _, s := range df.subs {
		name := filepath.Base(s)
		if !strings.HasPrefix(name, stem+".") {
			continue
		}
		best := true
		for _, other := range df.videos {
			if other == v {
				continue
			}
			ostem := strings.TrimSuffix(filepath.Base(other), filepath.Ext(other))
			if len(ostem) > len(stem) && strings.HasPrefix(name, ostem+".") {
				best = false
				break
			}
		}
		if best {
			out = append(out, s)
		}
	}
	return out
}

var (
	trailingSE = regexp.MustCompile(`(?i)\s*S\d{1,2}E\d{1,3}$`)
	seasonDir  = regexp.MustCompile(`(?i)^(?:s|season\s*|第)\s*(\d{1,2})\s*季?$`)
	workDirRe  = regexp.MustCompile(`^(.*?)\s*\((\d{4})\)$`)
)

func parseVideo(path string) (title string, year int, tv bool, season, episode int) {
	base := filepath.Base(path)
	p := online.ParseName(base)
	if prefix := strings.TrimSpace(online.TitlePrefix(strings.TrimSuffix(base, filepath.Ext(base)))); prefix != "" {
		title = online.ParseName(prefix + ".mkv").Query
	}
	title = trailingSE.ReplaceAllString(title, "")
	if p.Year > 0 {
		title = strings.TrimSpace(strings.Replace(title, strconv.Itoa(p.Year), "", 1))
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || isDigits(title) {
		dir := filepath.Dir(path)
		if seasonDir.MatchString(filepath.Base(dir)) {
			dir = filepath.Dir(dir)
		}
		title = filepath.Base(dir)
		if m := workDirRe.FindStringSubmatch(title); m != nil {
			title = m[1]
			if year == 0 {
				year, _ = strconv.Atoi(m[2])
			}
		}
	}
	if year == 0 {
		year = p.Year
	}
	if p.TV {
		season = p.Season
		if s, _ := online.SeasonEpisode(base); s == 0 {
			if m := seasonDir.FindStringSubmatch(filepath.Base(filepath.Dir(path))); m != nil {
				season, _ = strconv.Atoi(m[1])
			}
		}
		return title, year, true, season, p.Episode
	}
	return title, year, false, 0, 0
}

func isDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) && r != ' ' {
			return false
		}
	}
	return true
}

func workKey(title string, year int, typ string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	k := typ + ":" + b.String()
	if typ == "movie" && year > 0 {
		k += ":" + strconv.Itoa(year)
	}
	return k
}

func (l *Library) indexVideo(ctx context.Context, path string, st os.FileInfo, old Episode, hasOld bool, p placement) (Episode, error) {
	season, episode := p.season, p.episode
	w, err := l.ensureWork(p.key(), p.title, p.year, p.typ())
	if err != nil {
		return Episode{}, err
	}
	ep := old
	if !hasOld {
		cands, _ := l.episodesWhere("work_id=? AND season=? AND episode=? AND missing=1 ORDER BY id LIMIT 1", w.ID, season, episode)
		if len(cands) > 0 {
			ep = cands[0]
			hasOld = true
		}
	}
	ep.WorkID, ep.Season, ep.Episode = w.ID, season, episode
	ep.VideoPath, ep.VideoSize, ep.VideoMtime, ep.Missing = path, st.Size(), st.ModTime().Unix(), false
	if hasOld {
		_, err = l.db.Exec("UPDATE episodes SET work_id=?, season=?, episode=?, video_path=?, video_size=?, video_mtime=?, missing=0, updated_at=? WHERE id=?",
			ep.WorkID, ep.Season, ep.Episode, ep.VideoPath, ep.VideoSize, ep.VideoMtime, now(), ep.ID)
	} else {
		var res sql.Result
		res, err = l.db.Exec("INSERT INTO episodes(work_id, season, episode, video_path, video_size, video_mtime, missing, status, updated_at) VALUES(?,?,?,?,?,?,0,'none',?)",
			ep.WorkID, ep.Season, ep.Episode, ep.VideoPath, ep.VideoSize, ep.VideoMtime, now())
		if err == nil {
			ep.ID, _ = res.LastInsertId()
		}
	}
	if err != nil {
		return Episode{}, err
	}
	_, _ = l.db.Exec("DELETE FROM subtitles WHERE episode_id=? AND kind='embedded'", ep.ID)
	if probe, err := media.ProbeContext(ctx, path); err == nil {
		for _, t := range probe.Tracks {
			label := strings.TrimSpace(t.Name)
			if label == "" {
				label = t.Language
			}
			_, _ = l.insertSub(Sub{EpisodeID: ep.ID, Kind: "embedded", TrackNo: t.Number, Lang: trackLang(t), Format: strings.ToLower(t.Codec),
				Origin: "embedded", Label: label, Bitmap: !t.Text})
		}
	}
	l.touchWork(w.ID)
	return ep, nil
}

func yearOrZero(y int) int {
	if y < 1900 || y > 2100 {
		return 0
	}
	return y
}

func trackLang(t subtitle.Track) string {
	n := strings.ToLower(t.Name + " " + t.Language)
	trad := containsAny(n, "繁", "cht", "traditional", "big5", "zh-hant", "zh-tw", "hant", "粤", "tc")
	if containsAny(n, "双语", "雙語", "中英", "简英", "繁英", "chs&eng", "cht&eng", "chs_eng", "chs-eng", "cht-eng", "bilingual", "zh-en", "chi_eng", "chs+eng") {
		if trad {
			return "bi-tw"
		}
		return "bi"
	}
	lang := strings.ToLower(strings.TrimSpace(t.Language))
	switch {
	case lang == "chi" || lang == "zho" || lang == "zh" || strings.HasPrefix(lang, "zh-") || containsAny(n, "中文", "简体", "簡體", "chs", "chinese"):
		if trad {
			return "zh-tw"
		}
		return "zh"
	case lang == "eng" || lang == "en" || strings.HasPrefix(lang, "en-") || containsAny(n, "english", "英文"):
		return "en"
	}
	if info, ok := subtitle.LangByCode(lang); ok {
		return info.Lib
	}
	if info, ok := subtitle.LangByName(n); ok {
		return info.Lib
	}
	return "other"
}

func containsAny(s string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// importBeside indexes subtitle files that sit next to a video and copies new ones into the library.
func (l *Library) importBeside(ep Episode, files []string) int {
	if len(files) == 0 {
		return 0
	}
	w, err := l.getWork(ep.WorkID)
	if err != nil {
		return 0
	}
	added := 0
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		existing, _ := l.subsWhere("beside_path=? LIMIT 1", f)
		if len(existing) > 0 && existing[0].Origin != "beside" && existing[0].LibPath != "" {
			if lst, err := os.Stat(existing[0].LibPath); err == nil && lst.Size() != st.Size() {
				_ = l.setBeside(existing[0].ID, "")
				existing = nil
			}
		}
		if len(existing) > 0 {
			s := existing[0]
			if s.EpisodeID != ep.ID {
				s.EpisodeID = ep.ID
				_ = l.updateSubMeta(s)
			}
			if s.Origin == "beside" && s.Mtime != st.ModTime().Unix() {
				l.describeInto(&s, f)
				s.Mtime = st.ModTime().Unix()
				if s.LibPath != "" {
					_ = copyDecoded(f, s.LibPath)
				}
				_ = l.updateSubMeta(s)
			}
			l.repairFxRecord(&s, f)
			continue
		}
		base := filepath.Base(f)
		ext := filepath.Ext(base)
		if _, isFx := parseFxPath(f); isFx {
			if linked := l.linkBesideFx(w, ep, f, st); linked {
				continue
			}
		}
		lib := filepath.Join(l.episodeLibDir(w, ep), strings.TrimSuffix(base, ext)+".beside"+strings.ToLower(ext))
		if _, isFx := parseFxPath(f); isFx {
			// Keep the effect filename. A second ".beside" copy hides the preset slug from later scans.
			lib = filepath.Join(l.episodeLibDir(w, ep), base)
		}
		if err := copyDecoded(f, lib); err != nil {
			lib = ""
		}
		if lib != "" {
			if dup, _ := l.subsWhere("lib_path=? LIMIT 1", lib); len(dup) > 0 {
				s := dup[0]
				s.BesidePath = f
				s.EpisodeID = ep.ID
				l.describeInto(&s, f)
				s.Mtime = st.ModTime().Unix()
				l.repairFxRecord(&s, f)
				_ = l.updateSubMeta(s)
				continue
			}
		}
		besideOrigin := "beside"
		if _, isFx := parseFxPath(f); isFx {
			besideOrigin = "fx"
		}
		s := Sub{EpisodeID: ep.ID, Kind: "file", TrackNo: -1, Origin: besideOrigin, LibPath: lib, BesidePath: f, Mtime: st.ModTime().Unix()}
		l.describeInto(&s, f)
		l.repairFxRecord(&s, f)
		if _, err := l.insertSub(s); err == nil {
			added++
		}
	}
	if added > 0 {
		l.touchWork(w.ID)
	}
	return added
}

func (l *Library) describeInto(s *Sub, path string) {
	meta := online.DescribeFile(online.FileChoice{Name: filepath.Base(path), Path: path})
	s.Lang = normalizeDescribedLang(meta.Lang)
	s.Format = meta.Format
	s.Cues = meta.Cues
	s.Sample = meta.Sample
	if s.Label == "" {
		s.Label = filepath.Base(path)
	}
}

func copyDecoded(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(online.DecodeText(raw)), 0644)
}

func (l *Library) scanLibRoot(ctx context.Context) int {
	added := 0
	for _, root := range l.LibRoots() {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
					return filepath.SkipDir
				}
				return nil
			}
			if subtitleExt(p) == "" {
				return nil
			}
			st, err := d.Info()
			if err != nil {
				return nil
			}
			if existing, _ := l.subsWhere("lib_path=? LIMIT 1", p); len(existing) > 0 {
				s := existing[0]
				if s.Mtime != st.ModTime().Unix() && s.Origin != "beside" {
					l.describeInto(&s, p)
					s.Mtime = st.ModTime().Unix()
					_ = l.updateSubMeta(s)
				}
				l.repairFxRecord(&s, p)
				return nil
			}
			if l.attachLibFile(root, p, st) {
				added++
			}
			return nil
		})
	}
	return added
}

func (l *Library) attachLibFile(root, p string, st os.FileInfo) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) < 2 {
		return false
	}
	title, year := parts[0], 0
	if m := workDirRe.FindStringSubmatch(title); m != nil {
		title = m[1]
		year, _ = strconv.Atoi(m[2])
	}
	name := parts[len(parts)-1]
	fs, fe := online.SeasonEpisode(name)
	season := -1
	if len(parts) >= 3 {
		if m := seasonDir.FindStringSubmatch(parts[len(parts)-2]); m != nil {
			season, _ = strconv.Atoi(m[1])
		}
	}
	typ := "movie"
	if season >= 0 || fe > 0 {
		typ = "tv"
		if season < 0 {
			season = fs
		}
		if season <= 0 && fs > 0 {
			season = fs
		}
	} else {
		season = 0
	}
	// A show file without an episode number can't be placed; leave it unattached so it shows up as an orphan.
	if typ == "tv" && fe <= 0 {
		return false
	}
	key := workKey(title, year, typ)
	w, ok := l.workByKey(key)
	if !ok && typ == "tv" {
		w, ok = l.workByKey(workKey(title, 0, typ))
	}
	if !ok {
		w, err = l.ensureWork(key, title, year, typ)
		if err != nil {
			return false
		}
	}
	var eps []Episode
	if typ == "tv" {
		eps, _ = l.episodesWhere("work_id=? AND season=? AND episode=? ORDER BY missing, id LIMIT 1", w.ID, season, fe)
	} else {
		eps, _ = l.episodesWhere("work_id=? ORDER BY missing, id LIMIT 1", w.ID)
	}
	var ep Episode
	if len(eps) > 0 {
		ep = eps[0]
	} else {
		res, err := l.db.Exec("INSERT INTO episodes(work_id, season, episode, missing, status, updated_at) VALUES(?,?,?,1,'missing',?)", w.ID, season, fe, now())
		if err != nil {
			return false
		}
		ep.ID, _ = res.LastInsertId()
	}
	origin := "local"
	tokens := strings.Split(strings.TrimSuffix(name, filepath.Ext(name)), ".")
	if len(tokens) >= 2 {
		if _, ok := originLabels[tokens[len(tokens)-1]]; ok && tokens[len(tokens)-1] != "embedded" {
			origin = tokens[len(tokens)-1]
		}
	}
	if _, isFx := parseFxPath(p); isFx {
		origin = "fx"
	}
	s := Sub{EpisodeID: ep.ID, Kind: "file", TrackNo: -1, Origin: origin, LibPath: p, Mtime: st.ModTime().Unix()}
	l.describeInto(&s, p)
	l.repairFxRecord(&s, p)
	if _, err := l.insertSub(s); err != nil {
		return false
	}
	l.touchWork(w.ID)
	return true
}

// verifyFiles drops records whose files are gone and clears stale beside flags.
func (l *Library) verifyFiles() {
	subs, err := l.subsWhere("kind='file'")
	if err != nil {
		return
	}
	for _, s := range subs {
		libOK := s.LibPath != "" && fileExists(s.LibPath)
		besideOK := s.BesidePath != "" && fileExists(s.BesidePath)
		switch {
		case !libOK && !besideOK:
			_, _ = l.db.Exec("DELETE FROM subtitles WHERE id=?", s.ID)
		case !libOK && s.LibPath != "":
			_, _ = l.db.Exec("UPDATE subtitles SET lib_path='' WHERE id=?", s.ID)
		case !besideOK && s.BesidePath != "":
			_, _ = l.db.Exec("UPDATE subtitles SET beside_path='' WHERE id=?", s.ID)
		}
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (l *Library) refreshAllStatus() {
	eps, err := l.episodesWhere("1=1")
	if err != nil {
		return
	}
	subs, _ := l.subsWhere("1=1")
	by := map[int64][]Sub{}
	for _, s := range subs {
		by[s.EpisodeID] = append(by[s.EpisodeID], s)
	}
	for _, e := range eps {
		if st := computeStatus(e, by[e.ID]); st != e.Status {
			_, _ = l.db.Exec("UPDATE episodes SET status=? WHERE id=?", st, e.ID)
		}
	}
}

// RefreshVideos re-indexes beside subtitles of the given videos (used after classic jobs).
func (l *Library) RefreshVideos(paths []string) {
	for _, v := range paths {
		eps, _ := l.episodesWhere("video_path=? LIMIT 1", v)
		if len(eps) == 0 {
			continue
		}
		dir := filepath.Dir(v)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		df := &dirFiles{}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if media.IsVideo(p) {
				df.videos = append(df.videos, p)
			} else if subtitleExt(p) != "" {
				df.subs = append(df.subs, p)
			}
		}
		l.importBeside(eps[0], assignSubs(v, df))
		l.refreshStatus(eps[0].ID)
	}
}
