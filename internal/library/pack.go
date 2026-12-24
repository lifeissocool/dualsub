package library

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"dualsub/internal/job"
	"dualsub/internal/online"
)

// Pack is a set of subtitle files (from an online result or a local archive) waiting to be mapped to episodes.
type Pack struct {
	ID         string
	Name       string
	Origin     string
	Dir        string
	Persistent bool
	Cached     bool
	Files      []online.FileChoice
	Metas      []online.FileMeta
	Created    time.Time
}

type PackMap struct {
	EpisodeID int64  `json:"episodeId"`
	Code      string `json:"code"`
	File      string `json:"file,omitempty"`
	Existing  string `json:"existing,omitempty"`
}

type PackVersion struct {
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	Lang      string    `json:"lang"`
	LangLabel string    `json:"langLabel"`
	Format    string    `json:"format"`
	Count     int       `json:"count"`
	Matched   int       `json:"matched"`
	Sample    []string  `json:"sample,omitempty"`
	Example   string    `json:"example"`
	Mapping   []PackMap `json:"mapping"`
}

type PackView struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Origin   string        `json:"origin"`
	Files    int           `json:"files"`
	Cached   bool          `json:"cached,omitempty"`
	Versions []PackVersion `json:"versions"`
}

func (l *Library) putPack(p *Pack) {
	l.packMu.Lock()
	defer l.packMu.Unlock()
	cutoff := time.Now().Add(-90 * time.Minute)
	for id, old := range l.packs {
		if old.Created.Before(cutoff) {
			if !old.Persistent {
				_ = os.RemoveAll(old.Dir)
			}
			delete(l.packs, id)
		}
	}
	l.packs[p.ID] = p
}

func (l *Library) getPack(id string) (*Pack, error) {
	l.packMu.Lock()
	defer l.packMu.Unlock()
	p, ok := l.packs[id]
	if !ok {
		return nil, fmt.Errorf("字幕包已过期，请重新获取")
	}
	return p, nil
}

func newPack(name, origin string, files []online.FileChoice) (*Pack, error) {
	dir, err := os.MkdirTemp("", "dualsub-pack-*")
	if err != nil {
		return nil, err
	}
	p := &Pack{ID: fmt.Sprintf("p%d", time.Now().UnixNano()), Name: name, Origin: origin, Dir: dir, Created: time.Now()}
	for _, f := range files {
		raw, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, fmt.Sprintf("%03d_%s", len(p.Files), filepath.Base(f.Name)))
		if err := os.WriteFile(dst, raw, 0644); err != nil {
			continue
		}
		p.Files = append(p.Files, online.FileChoice{Name: f.Name, Path: dst})
	}
	if len(p.Files) == 0 {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("包里没有可用的字幕文件")
	}
	for _, f := range p.Files {
		p.Metas = append(p.Metas, online.DescribeFile(f))
	}
	return p, nil
}

type packMetaFile struct {
	Name string `json:"name"`
	File string `json:"file"`
}

func (l *Library) packCacheRoot() string {
	return filepath.Join(l.Settings().LibRoot, "_packs")
}

func packCacheKey(provider, id string) string {
	raw := strings.TrimSpace(provider) + "-" + strings.TrimSpace(id)
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := b.String()
	if s == "" {
		return fmt.Sprintf("pack-%d", time.Now().UnixNano())
	}
	return s
}

// importLegacyPacks adopts pack folders written before the index existed (<key>/meta.json)
// into online_packs, so already-downloaded packs are not fetched again. Runs once at startup.
func (l *Library) importLegacyPacks() {
	root := l.packCacheRoot()
	ents, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			continue
		}
		var m struct {
			Key       string         `json:"key"`
			Provider  string         `json:"provider"`
			CandID    string         `json:"candId"`
			Name      string         `json:"name"`
			CreatedAt int64          `json:"createdAt"`
			Files     []packMetaFile `json:"files"`
		}
		if json.Unmarshal(raw, &m) != nil || len(m.Files) == 0 {
			continue
		}
		key := e.Name()
		var bytes int64
		for _, f := range m.Files {
			if st, err := os.Stat(filepath.Join(dir, f.File)); err == nil {
				bytes += st.Size()
			}
		}
		filesJSON, _ := json.Marshal(m.Files)
		created := m.CreatedAt
		if created == 0 {
			created = now()
		}
		_, _ = l.db.Exec(`INSERT OR IGNORE INTO online_packs(key, provider, cand_id, name, files_json, bytes, created_at) VALUES(?,?,?,?,?,?,?)`,
			key, m.Provider, m.CandID, m.Name, string(filesJSON), bytes, created)
	}
}

// loadCachedPack looks the pack up in the library index (online_packs) by key; no directory scan.
func (l *Library) loadCachedPack(key string) (*Pack, bool) {
	var name, provider, filesJSON string
	if err := l.db.QueryRow("SELECT name, provider, files_json FROM online_packs WHERE key=?", key).Scan(&name, &provider, &filesJSON); err != nil {
		return nil, false
	}
	var meta []packMetaFile
	if json.Unmarshal([]byte(filesJSON), &meta) != nil || len(meta) == 0 {
		return nil, false
	}
	dir := filepath.Join(l.packCacheRoot(), key)
	p := &Pack{
		ID:         fmt.Sprintf("p%d", time.Now().UnixNano()),
		Name:       name,
		Origin:     provider,
		Dir:        dir,
		Persistent: true,
		Cached:     true,
		Created:    time.Now(),
	}
	for _, f := range meta {
		fp := filepath.Join(dir, f.File)
		if _, err := os.Stat(fp); err != nil {
			continue
		}
		p.Files = append(p.Files, online.FileChoice{Name: f.Name, Path: fp})
	}
	if len(p.Files) == 0 {
		// index points at files that are gone; drop the stale row so the next request re-downloads
		_, _ = l.db.Exec("DELETE FROM online_packs WHERE key=?", key)
		return nil, false
	}
	for _, f := range p.Files {
		p.Metas = append(p.Metas, online.DescribeFile(f))
	}
	return p, true
}

// saveCachedPack writes the pack files under <libRoot>/_packs/<key> and records it in online_packs.
func (l *Library) saveCachedPack(key string, cand online.Candidate, files []online.FileChoice) (*Pack, error) {
	dir := filepath.Join(l.packCacheRoot(), key)
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	name := candName(cand)
	p := &Pack{
		ID:         fmt.Sprintf("p%d", time.Now().UnixNano()),
		Name:       name,
		Origin:     cand.Provider,
		Dir:        dir,
		Persistent: true,
		Created:    time.Now(),
	}
	var meta []packMetaFile
	var bytes int64
	for _, f := range files {
		raw, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		fn := fmt.Sprintf("%03d_%s", len(p.Files), filepath.Base(f.Name))
		dst := filepath.Join(dir, fn)
		if err := os.WriteFile(dst, raw, 0644); err != nil {
			continue
		}
		bytes += int64(len(raw))
		p.Files = append(p.Files, online.FileChoice{Name: f.Name, Path: dst})
		meta = append(meta, packMetaFile{Name: f.Name, File: fn})
	}
	if len(p.Files) == 0 {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("包里没有可用的字幕文件")
	}
	filesJSON, _ := json.Marshal(meta)
	if _, err := l.db.Exec(`INSERT OR REPLACE INTO online_packs(key, provider, cand_id, name, files_json, bytes, created_at) VALUES(?,?,?,?,?,?,?)`,
		key, cand.Provider, cand.ID, name, string(filesJSON), bytes, now()); err != nil {
		return nil, err
	}
	for _, f := range p.Files {
		p.Metas = append(p.Metas, online.DescribeFile(f))
	}
	return p, nil
}

// fetchOrLoadPack returns a persistent pack from <libRoot>/_packs if already downloaded, avoiding repeat API calls.
func (l *Library) fetchOrLoadPack(ctx context.Context, cand online.Candidate) (*Pack, error) {
	key := packCacheKey(cand.Provider, cand.ID)
	if p, ok := l.loadCachedPack(key); ok {
		return p, nil
	}
	fetched, err := online.Fetch(ctx, l.onlineCfg(), cand)
	if err != nil {
		return nil, err
	}
	return l.saveCachedPack(key, cand, fetched.Files)
}

// searchLanguages always includes Chinese and English, plus any other default languages from settings.
func (l *Library) searchLanguages() string {
	st := l.Settings()
	parts := []string{"chs", "eng"}
	for _, c := range []string{st.PrimaryLang, st.SecondaryLang} {
		if c != "" && c != "chs" && c != "eng" {
			parts = append(parts, c)
		}
	}
	return strings.Join(parts, ",")
}

// SearchOnline caches online search results in memory for 15 minutes to cut down repeat API calls.
func (l *Library) SearchOnline(ctx context.Context, query string) (online.SearchResult, error) {
	langs := l.searchLanguages()
	key := langs + "|" + strings.ToLower(strings.TrimSpace(query))
	if key != langs+"|" {
		l.searchMu.Lock()
		if c, ok := l.searchCache[key]; ok && time.Since(c.at) < 15*time.Minute {
			l.searchMu.Unlock()
			return c.res, nil
		}
		l.searchMu.Unlock()
	}
	res, err := online.Search(ctx, l.onlineCfg(), online.Query{Text: query, Languages: langs})
	if err == nil && len(res.Items) > 0 && key != langs+"|" {
		l.searchMu.Lock()
		if l.searchCache == nil {
			l.searchCache = map[string]cachedSearch{}
		}
		l.searchCache[key] = cachedSearch{res: res, at: time.Now()}
		l.searchMu.Unlock()
	}
	return res, err
}

// OnlinePack downloads a search result (or reuses the cached pack in the library) and maps it onto the given episodes.
func (l *Library) OnlinePack(ctx context.Context, cand online.Candidate, epIDs []int64) (PackView, error) {
	p, err := l.fetchOrLoadPack(ctx, cand)
	if err != nil {
		return PackView{}, err
	}
	l.putPack(p)
	return l.packView(p, epIDs)
}

// LocalPack imports a subtitle file or archive from disk.
func (l *Library) LocalPack(paths []string, epIDs []int64) (PackView, error) {
	if len(paths) == 0 {
		return PackView{}, fmt.Errorf("请至少选择一个字幕文件或压缩包")
	}
	tmp, err := os.MkdirTemp("", "dualsub-import-*")
	if err != nil {
		return PackView{}, err
	}
	defer os.RemoveAll(tmp)
	var all []online.FileChoice
	for i, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return PackView{}, err
		}
		subTmp := filepath.Join(tmp, fmt.Sprintf("f%03d", i))
		if err := os.MkdirAll(subTmp, 0755); err != nil {
			return PackView{}, err
		}
		files, err := online.ExtractSubtitles(raw, filepath.Base(path), subTmp)
		if err != nil {
			return PackView{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		all = append(all, files...)
	}
	name := filepath.Base(paths[0])
	if len(paths) > 1 {
		name = fmt.Sprintf("%s 等 %d 个文件", name, len(paths))
	}
	p, err := newPack(name, "local", all)
	if err != nil {
		return PackView{}, err
	}
	l.putPack(p)
	return l.packView(p, epIDs)
}

func (l *Library) RemapPack(id string, epIDs []int64) (PackView, error) {
	p, err := l.getPack(id)
	if err != nil {
		return PackView{}, err
	}
	return l.packView(p, epIDs)
}

var langTagRe = regexp.MustCompile(`(?i)^(chs|cht|eng|en|zh|sc|tc|gb|big5|chs&eng|cht&eng|chs_eng|cht_eng|chs\+eng|zh-cn|zh-tw|zh-hans|zh-hant|chi|chinese|english)$`)

func versionTag(name string) string {
	stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	tokens := strings.Split(stem, ".")
	if len(tokens) < 2 {
		return ""
	}
	t := tokens[len(tokens)-1]
	if langTagRe.MatchString(t) {
		return strings.ToLower(t)
	}
	for _, r := range t {
		if unicode.Is(unicode.Han, r) {
			return t
		}
	}
	return ""
}

func (l *Library) packView(p *Pack, epIDs []int64) (PackView, error) {
	view := PackView{ID: p.ID, Name: p.Name, Origin: p.Origin, Files: len(p.Files), Cached: p.Cached}
	var eps []Episode
	var w Work
	if len(epIDs) > 0 {
		var err error
		eps, err = l.episodesByIDs(epIDs)
		if err != nil {
			return view, err
		}
		w, _ = l.getWork(eps[0].WorkID)
	}
	groups := map[string]*PackVersion{}
	members := map[string][]int{}
	var order []string
	for i, m := range p.Metas {
		lang := normalizeDescribedLang(m.Lang)
		tag := versionTag(m.Name)
		key := lang + "|" + m.Format + "|" + tag
		g, ok := groups[key]
		if !ok {
			label := LangLabel(lang)
			if tag != "" {
				label += " · " + tag
			}
			g = &PackVersion{Key: key, Label: label, Lang: lang, LangLabel: LangLabel(lang), Format: m.Format, Sample: m.Sample, Example: m.Name}
			groups[key] = g
			order = append(order, key)
		}
		g.Count++
		members[key] = append(members[key], i)
	}
	existing := map[int64][]Sub{}
	for _, e := range eps {
		existing[e.ID], _ = l.subsWhere("episode_id=? AND kind='file'", e.ID)
	}
	for _, key := range order {
		g := groups[key]
		for _, e := range eps {
			pm := PackMap{EpisodeID: e.ID, Code: epCode(w, e)}
			best := -1
			for _, idx := range members[key] {
				m := p.Metas[idx]
				if w.Type == "movie" || (len(eps) == 1 && m.Episode == 0 && len(members[key]) == 1) {
					if best < 0 || m.Cues > p.Metas[best].Cues {
						best = idx
					}
					continue
				}
				if m.Episode == e.Episode && (m.Season == 0 || m.Season == e.Season) {
					best = idx
					break
				}
			}
			if best >= 0 {
				pm.File = p.Metas[best].Name
				g.Matched++
				for _, s := range existing[e.ID] {
					if s.Lang == g.Lang && s.Origin == p.Origin {
						pm.Existing = filepath.Base(s.LibPath)
						break
					}
				}
			}
			g.Mapping = append(g.Mapping, pm)
		}
		view.Versions = append(view.Versions, *g)
	}
	sort.SliceStable(view.Versions, func(i, j int) bool {
		a, b := view.Versions[i], view.Versions[j]
		if a.Matched != b.Matched {
			return a.Matched > b.Matched
		}
		ra, rb := langRank(a.Lang), langRank(b.Lang)
		if ra != rb {
			return ra < rb
		}
		return a.Count > b.Count
	})
	return view, nil
}

func langRank(l string) int {
	if strings.HasPrefix(l, "bi:") {
		return 1
	}
	switch l {
	case "bi":
		return 0
	case "bi-tw":
		return 1
	case "zh":
		return 2
	case "zh-tw":
		return 3
	case "en":
		return 4
	}
	return 5
}

type ApplyRequest struct {
	PackID     string   `json:"packId"`
	Version    string   `json:"version"`
	Versions   []string `json:"versions"`
	EpisodeIDs []int64  `json:"episodeIds"`
	Beside     bool     `json:"beside"`
}

func (l *Library) StartApplyPack(req ApplyRequest) (job.Snapshot, error) {
	p, err := l.getPack(req.PackID)
	if err != nil {
		return job.Snapshot{}, err
	}
	view, err := l.packView(p, req.EpisodeIDs)
	if err != nil {
		return job.Snapshot{}, err
	}
	keys := req.Versions
	if len(keys) == 0 && req.Version != "" {
		keys = []string{req.Version}
	}
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	type entry struct {
		ep    Episode
		file  string
		lang  string
		label string
	}
	var entries []entry
	found := 0
	for i := range view.Versions {
		ver := view.Versions[i]
		if !want[ver.Key] {
			continue
		}
		found++
		for _, m := range ver.Mapping {
			if m.File == "" {
				continue
			}
			e, err := l.getEpisode(m.EpisodeID)
			if err != nil {
				continue
			}
			entries = append(entries, entry{ep: e, file: m.File, lang: ver.Lang, label: ver.Label})
		}
	}
	if found == 0 {
		return job.Snapshot{}, fmt.Errorf("找不到所选版本")
	}
	if len(entries) == 0 {
		return job.Snapshot{}, fmt.Errorf("所选版本没有对应到任何所选剧集")
	}
	eps := make([]Episode, len(entries))
	for i, en := range entries {
		eps[i] = en.ep
	}
	items, title := l.taskItems(eps)
	multi := found > 1
	for i := range items {
		items[i].Key = fmt.Sprintf("%s:%d", items[i].Key, i)
		if multi {
			items[i].Label += " · " + entries[i].label
		}
	}
	if len(entries) > 1 {
		seen := map[int64]bool{}
		var uniq []Episode
		for _, e := range eps {
			if !seen[e.ID] {
				seen[e.ID] = true
				uniq = append(uniq, e)
			}
		}
		_, title = l.taskItems(uniq)
		if len(uniq) != len(entries) {
			title = fmt.Sprintf("%s · %d 个字幕", title, len(entries))
		}
	}
	return l.jobs.StartTask(OriginLabel(p.Origin)+" 入库 · "+title, "import", items, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		en := entries[i]
		var src online.FileChoice
		for _, f := range p.Files {
			if f.Name == en.file {
				src = f
			}
		}
		if src.Path == "" {
			return job.TaskResult{}, fmt.Errorf("包里找不到 %s", en.file)
		}
		return l.storePackFile(en.ep, src, en.lang, p.Origin, req.Beside)
	}, nil)
}

func (l *Library) storePackFile(e Episode, src online.FileChoice, lang, origin string, beside bool) (job.TaskResult, error) {
	raw, err := os.ReadFile(src.Path)
	if err != nil {
		return job.TaskResult{}, err
	}
	w, err := l.getWork(e.WorkID)
	if err != nil {
		return job.TaskResult{}, err
	}
	ext := subtitleExt(src.Name)
	if ext == "" {
		ext = ".srt"
	}
	s, err := l.storeText(w, e, online.DecodeText(raw), ext, lang, origin, beside)
	if err != nil && s.ID == 0 {
		return job.TaskResult{}, err
	}
	msg := "已入库"
	if s.BesidePath != "" {
		msg = "已入库并放到视频旁"
	}
	if err != nil {
		msg = err.Error()
	}
	return job.TaskResult{Output: filepath.Base(s.LibPath), Message: msg}, nil
}

// candName is the display name of a search result; some sites put placeholders like 不知道 in the release field.
func candName(c online.Candidate) string {
	r := strings.TrimSpace(c.Release)
	switch r {
	case "", "不知道", "未知", "unknown", "Unknown", "-":
		return c.Title
	}
	return r
}

var seasonTokenRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,2})(?:-s?(\d{1,2}))?(?:e\d|[^a-z0-9]|$)|第([\d一二三四五六七八九十两]{1,3})季`)

// seasonNum parses "4", "四", "十二" (Chinese numerals up to 99).
func seasonNum(s string) int {
	if s == "" || (s[0] >= '0' && s[0] <= '9') {
		return atoiSafe(s)
	}
	digits := map[rune]int{'一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	n, cur := 0, 0
	for _, r := range s {
		if r == '十' {
			if cur == 0 {
				cur = 1
			}
			n += cur * 10
			cur = 0
			continue
		}
		cur = digits[r]
	}
	return n + cur
}

func normWords(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return " " + strings.TrimSpace(b.String()) + " "
}

// candMatches reports whether a search result looks like it belongs to the work (and season, for shows).
func candMatches(c online.Candidate, title string, season int, tv bool) bool {
	text := c.Title + " " + c.Release
	if !titleMatches(text, title) {
		return false
	}
	return !tv || seasonMatches(text, season)
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}
