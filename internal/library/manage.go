package library

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MissingSub is a stored subtitle file of an episode whose video has gone.
type MissingSub struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Lang        string `json:"lang"`
	LangLabel   string `json:"langLabel"`
	Origin      string `json:"origin"`
	OriginLabel string `json:"originLabel"`
	Bytes       int64  `json:"bytes"`
}

// MissingEpisode is an episode whose video is missing but whose subtitles are kept.
type MissingEpisode struct {
	ID        int64        `json:"id"`
	WorkID    int64        `json:"workId"`
	Title     string       `json:"title"`
	Year      int          `json:"year"`
	Type      string       `json:"type"`
	Code      string       `json:"code"`
	VideoPath string       `json:"videoPath"`
	Subs      []MissingSub `json:"subs"`
	Bytes     int64        `json:"bytes"`
}

// MissingEpisodes lists every missing episode that still has file subtitles, ordered by work.
func (l *Library) MissingEpisodes() ([]MissingEpisode, error) {
	eps, err := l.episodesWhere("missing=1 ORDER BY work_id, season, episode, id")
	if err != nil {
		return nil, err
	}
	works := map[int64]Work{}
	out := []MissingEpisode{}
	for _, e := range eps {
		subs, _ := l.subsWhere("episode_id=? AND kind='file' ORDER BY id", e.ID)
		if len(subs) == 0 {
			continue
		}
		w, ok := works[e.WorkID]
		if !ok {
			if w, err = l.getWork(e.WorkID); err != nil {
				continue
			}
			works[e.WorkID] = w
		}
		item := MissingEpisode{
			ID: e.ID, WorkID: w.ID, Title: w.Title, Year: w.Year, Type: w.Type,
			Code: epCode(w, e), VideoPath: e.VideoPath, Subs: []MissingSub{},
		}
		for _, s := range subs {
			p := s.LibPath
			if p == "" {
				p = s.BesidePath
			}
			var size int64
			name := "（文件已不存在）"
			if p != "" {
				name = filepath.Base(p)
				if st, err := os.Stat(p); err == nil {
					size = st.Size()
				}
			}
			item.Subs = append(item.Subs, MissingSub{
				ID: s.ID, Name: name, Lang: s.Lang, LangLabel: LangLabel(s.Lang),
				Origin: s.Origin, OriginLabel: OriginLabel(s.Origin), Bytes: size,
			})
			item.Bytes += size
		}
		out = append(out, item)
	}
	return out, nil
}

// ManageWork summarises one work's stored subtitles.
type ManageWork struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Year     int    `json:"year"`
	Type     string `json:"type"`
	Episodes int    `json:"episodes"`
	Missing  int    `json:"missing"`
	Subs     int    `json:"subs"`
	Bytes    int64  `json:"bytes"`
}

// OrphanFile is a subtitle file inside the library directory that no record points to.
type OrphanFile struct {
	Path  string `json:"path"`
	Rel   string `json:"rel"`
	Bytes int64  `json:"bytes"`
}

// CachedPack is a downloaded online subtitle pack kept under <libRoot>/_packs to avoid repeat API calls.
type CachedPack struct {
	Key           string `json:"key"`
	Provider      string `json:"provider"`
	ProviderLabel string `json:"providerLabel"`
	Name          string `json:"name"`
	Files         int    `json:"files"`
	Bytes         int64  `json:"bytes"`
	CreatedAt     int64  `json:"createdAt"`
}

// ManageReport is the library-wide overview used by the 字幕库管理 page.
type ManageReport struct {
	LibRoot     string       `json:"libRoot"`
	Works       []ManageWork `json:"works"`
	Episodes    int          `json:"episodes"`
	Subs        int          `json:"subs"`
	Bytes       int64        `json:"bytes"`
	Orphans     []OrphanFile `json:"orphans"`
	OrphanTotal int          `json:"orphanTotal"`
	OrphanBytes int64        `json:"orphanBytes"`
	Packs       []CachedPack `json:"packs"`
	PackBytes   int64        `json:"packBytes"`
}

const orphanListLimit = 300

// referencedPaths returns every library path that a subtitle record points to.
func (l *Library) referencedPaths() (map[string]bool, error) {
	subs, err := l.subsWhere("lib_path != ''")
	if err != nil {
		return nil, err
	}
	ref := make(map[string]bool, len(subs))
	for _, s := range subs {
		ref[filepath.Clean(s.LibPath)] = true
	}
	return ref, nil
}

// walkOrphans walks every configured library directory once. It returns up to limit orphan entries for display,
// plus the full count and size, and every orphan path when keepAll is set.
func (l *Library) walkOrphans(ref map[string]bool, limit int, keepAll bool) (list []OrphanFile, total int, bytes int64, all []string) {
	roots := l.LibRoots()
	if len(roots) == 0 {
		return []OrphanFile{}, 0, 0, nil
	}
	multi := len(roots) > 1
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
					return filepath.SkipDir
				}
				return nil
			}
			if subtitleExt(p) == "" || ref[filepath.Clean(p)] {
				return nil
			}
			var size int64
			if info, err := d.Info(); err == nil {
				size = info.Size()
			}
			total++
			bytes += size
			if keepAll {
				all = append(all, p)
			}
			if len(list) < limit {
				rel, _ := filepath.Rel(root, p)
				rel = filepath.ToSlash(rel)
				if multi {
					rel = filepath.Base(root) + "/" + rel
				}
				list = append(list, OrphanFile{Path: p, Rel: rel, Bytes: size})
			}
			return nil
		})
	}
	if list == nil {
		list = []OrphanFile{}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Rel < list[j].Rel })
	return list, total, bytes, all
}

// Manage builds the library-wide overview: per-work usage and orphan files.
func (l *Library) Manage() (ManageReport, error) {
	rep := ManageReport{LibRoot: l.Settings().LibRoot, Works: []ManageWork{}}
	eps, err := l.episodesWhere("1=1")
	if err != nil {
		return rep, err
	}
	byWork := map[int64]*ManageWork{}
	workOf := map[int64]int64{}
	for _, e := range eps {
		wm := byWork[e.WorkID]
		if wm == nil {
			w, err := l.getWork(e.WorkID)
			if err != nil {
				continue
			}
			wm = &ManageWork{ID: w.ID, Title: w.Title, Year: w.Year, Type: w.Type}
			byWork[e.WorkID] = wm
		}
		workOf[e.ID] = e.WorkID
		if e.Missing {
			wm.Missing++
		} else {
			wm.Episodes++
			rep.Episodes++
		}
	}
	subs, err := l.subsWhere("kind='file'")
	if err != nil {
		return rep, err
	}
	for _, s := range subs {
		wm := byWork[workOf[s.EpisodeID]]
		if wm == nil {
			continue
		}
		var size int64
		if s.LibPath != "" {
			if st, err := os.Stat(s.LibPath); err == nil {
				size = st.Size()
			}
		}
		wm.Subs++
		wm.Bytes += size
		rep.Subs++
		rep.Bytes += size
	}
	for _, wm := range byWork {
		rep.Works = append(rep.Works, *wm)
	}
	sort.Slice(rep.Works, func(i, j int) bool {
		return strings.ToLower(rep.Works[i].Title) < strings.ToLower(rep.Works[j].Title)
	})
	ref, err := l.referencedPaths()
	if err != nil {
		return rep, err
	}
	rep.Orphans, rep.OrphanTotal, rep.OrphanBytes, _ = l.walkOrphans(ref, orphanListLimit, false)
	rep.Packs, rep.PackBytes = l.listCachedPacks()
	return rep, nil
}

func (l *Library) listCachedPacks() ([]CachedPack, int64) {
	out := []CachedPack{}
	rows, err := l.db.Query("SELECT key, provider, name, files_json, bytes, created_at FROM online_packs ORDER BY created_at DESC")
	if err != nil {
		return out, 0
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var cp CachedPack
		var filesJSON string
		if err := rows.Scan(&cp.Key, &cp.Provider, &cp.Name, &filesJSON, &cp.Bytes, &cp.CreatedAt); err != nil {
			continue
		}
		var files []packMetaFile
		_ = json.Unmarshal([]byte(filesJSON), &files)
		cp.Files = len(files)
		cp.ProviderLabel = OriginLabel(cp.Provider)
		total += cp.Bytes
		out = append(out, cp)
	}
	return out, total
}

// DeleteCachedPacks removes cached online subtitle packs: their index rows and their files.
func (l *Library) DeleteCachedPacks(keys []string, all bool) (int, error) {
	if all {
		rows, err := l.db.Query("SELECT key FROM online_packs")
		if err != nil {
			return 0, err
		}
		keys = nil
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil {
				keys = append(keys, k)
			}
		}
		rows.Close()
	}
	n := 0
	for _, k := range keys {
		k = filepath.Base(strings.TrimSpace(k))
		if k == "" || k == "." || k == ".." {
			continue
		}
		res, err := l.db.Exec("DELETE FROM online_packs WHERE key=?", k)
		if err != nil {
			return n, err
		}
		if c, _ := res.RowsAffected(); c > 0 {
			n++
		}
		dir := filepath.Join(l.packCacheRoot(), k)
		if l.inLibRoot(dir) {
			_ = os.RemoveAll(dir)
		}
	}
	return n, nil
}

// DeleteOrphans removes orphan subtitle files. With all=true it removes every orphan in the library directory;
// otherwise only the given paths, and only if they are still orphans inside the library directory.
func (l *Library) DeleteOrphans(paths []string, all bool) (int, error) {
	ref, err := l.referencedPaths()
	if err != nil {
		return 0, err
	}
	if all {
		_, _, _, paths = l.walkOrphans(ref, 0, true)
	}
	n := 0
	for _, p := range paths {
		p = filepath.Clean(p)
		if !l.inLibRoot(p) || ref[p] || subtitleExt(p) == "" {
			continue
		}
		if err := os.Remove(p); err != nil {
			continue
		}
		removeEmptyDirs(filepath.Dir(p), l.libRootOf(p))
		n++
	}
	return n, nil
}

// DeleteWorkSubs removes every file subtitle of a work (library + beside), keeping the videos and the work.
func (l *Library) DeleteWorkSubs(workID int64) (int, error) {
	if _, err := l.getWork(workID); err != nil {
		return 0, err
	}
	eps, err := l.episodesWhere("work_id=?", workID)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0, len(eps))
	for _, e := range eps {
		ids = append(ids, e.ID)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return l.DeleteEpisodeSubs(ids, "all")
}

// DeleteWorkSubsScoped is DeleteWorkSubs limited to the library or beside-video files.
func (l *Library) DeleteWorkSubsScoped(workID int64, scope string) (int, error) {
	if _, err := l.getWork(workID); err != nil {
		return 0, err
	}
	eps, err := l.episodesWhere("work_id=?", workID)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0, len(eps))
	for _, e := range eps {
		ids = append(ids, e.ID)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return l.DeleteEpisodeSubs(ids, scope)
}
