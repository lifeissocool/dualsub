package library

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"dualsub/internal/media"
	"dualsub/internal/online"
)

// FolderRule forces every video under Dir (including season subfolders) into one TV work.
type FolderRule struct {
	Dir    string `json:"dir"`
	Title  string `json:"title"`
	Year   int    `json:"year"`
	Season int    `json:"season"`
}

type placement struct {
	title   string
	year    int
	tv      bool
	season  int
	episode int
}

func (p placement) typ() string {
	if p.tv {
		return "tv"
	}
	return "movie"
}

func (p placement) key() string { return workKey(p.title, p.year, p.typ()) }

// placer decides which work / season / episode a video belongs to.
type placer struct {
	rules map[string]FolderRule
	dirs  map[string][]string
	nums  map[string][]int
}

func (l *Library) newPlacer() *placer {
	rules := map[string]FolderRule{}
	if list, err := l.FolderRules(); err == nil {
		for _, r := range list {
			rules[r.Dir] = r
		}
	}
	return &placer{rules: rules, dirs: map[string][]string{}, nums: map[string][]int{}}
}

func (p *placer) ruleFor(video string) (FolderRule, bool) {
	if len(p.rules) == 0 {
		return FolderRule{}, false
	}
	for d := filepath.Dir(video); ; {
		if r, ok := p.rules[d]; ok {
			return r, true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return FolderRule{}, false
		}
		d = parent
	}
}

func (p *placer) siblings(dir string) []string {
	if v, ok := p.dirs[dir]; ok {
		return v
	}
	var out []string
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && media.IsVideo(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	sort.Strings(out)
	p.dirs[dir] = out
	return out
}

func (p *placer) numbers(path string) []int {
	if v, ok := p.nums[path]; ok {
		return v
	}
	v := numbersOf(filepath.Base(path))
	p.nums[path] = v
	return v
}

func (p *placer) place(path string) placement {
	if r, ok := p.ruleFor(path); ok {
		return p.placeByRule(path, r)
	}
	title, year, tv, season, episode := parseVideo(path)
	if !tv {
		year = yearOrZero(year)
	}
	return placement{title: title, year: year, tv: tv, season: season, episode: episode}
}

func ruleTitle(r FolderRule) (string, int) {
	title, year := strings.TrimSpace(r.Title), r.Year
	if title == "" {
		title = filepath.Base(r.Dir)
		if m := workDirRe.FindStringSubmatch(title); m != nil {
			title = m[1]
			if year == 0 {
				year, _ = strconv.Atoi(m[2])
			}
		}
	}
	return title, yearOrZero(year)
}

func (p *placer) placeByRule(path string, r FolderRule) placement {
	title, year := ruleTitle(r)
	s, e := online.SeasonEpisode(filepath.Base(path))
	if s <= 0 {
		s = r.Season
		if dir := filepath.Dir(path); dir != r.Dir {
			if m := seasonDir.FindStringSubmatch(filepath.Base(dir)); m != nil {
				s, _ = strconv.Atoi(m[1])
			}
		}
		if s <= 0 {
			s = 1
		}
	}
	if e <= 0 {
		e = p.guessEpisode(path)
	}
	return placement{title: title, year: year, tv: true, season: s, episode: e}
}

var (
	epMarkRe  = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:episode|ep|e)[\s._-]*(\d{1,4})(?:v\d)?(?:\D|$)`)
	epDashRe  = regexp.MustCompile(`\s-\s*(\d{1,4})(?:v\d)?(?:[\s\[(._]|$)`)
	epBrackRe = regexp.MustCompile(`[\[【](\d{1,4})(?:v\d)?[\]】]`)
	anyBrack  = regexp.MustCompile(`[\[【（(][^\]】）)]*[\]】）)]`)
	numNoise  = regexp.MustCompile(`(?i)\d{3,4}[pi]\b|[xh][ ._]?26[45]|\b(?:19|20)\d{2}\b|\b\d{1,2}bit\b|\b(?:ddp?|aac|ac3|dts)?\s*[257][ .][01]\b|\d+(?:\.\d+)?fps`)
	numRe     = regexp.MustCompile(`\d+`)
)

func validEp(n int) bool { return n > 0 && (n < 1900 || n > 2100) }

// numbersOf lists the numbers left in a file name after dropping brackets and technical noise.
func numbersOf(name string) []int {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	stem = anyBrack.ReplaceAllString(stem, " ")
	stem = numNoise.ReplaceAllString(stem, " ")
	var out []int
	for _, m := range numRe.FindAllString(stem, -1) {
		n := -1
		if len(m) <= 4 {
			n, _ = strconv.Atoi(m)
		}
		out = append(out, n)
	}
	return out
}

// guessEpisode finds an episode number in names without SxxEyy: EP01 / " - 01" / [01],
// then the number that differs between files of the same folder, then the sort position.
func (p *placer) guessEpisode(path string) int {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	for _, re := range []*regexp.Regexp{epMarkRe, epDashRe, epBrackRe} {
		if m := re.FindStringSubmatch(stem); m != nil {
			if n, _ := strconv.Atoi(m[1]); validEp(n) {
				return n
			}
		}
	}
	sibs := p.siblings(filepath.Dir(path))
	nums := p.numbers(path)
	if len(nums) > 0 {
		var peers [][]int
		for _, s := range sibs {
			if o := p.numbers(s); len(o) == len(nums) {
				peers = append(peers, o)
			}
		}
		if i := varyingIndex(nums, peers); i >= 0 && validEp(nums[i]) {
			return nums[i]
		}
		for i := len(nums) - 1; i >= 0; i-- {
			if validEp(nums[i]) {
				return nums[i]
			}
		}
	}
	for i, s := range sibs {
		if s == path {
			return i + 1
		}
	}
	return 1
}

// varyingIndex returns the first position whose number is not the same across all peers.
func varyingIndex(nums []int, peers [][]int) int {
	if len(peers) < 2 {
		return -1
	}
	for i := range nums {
		for _, o := range peers {
			if o[i] != nums[i] {
				return i
			}
		}
	}
	return -1
}

// ---- storage ----

func (l *Library) FolderRules() ([]FolderRule, error) {
	rows, err := l.db.Query("SELECT dir, title, year, season FROM folder_rules ORDER BY dir")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FolderRule{}
	for rows.Next() {
		var r FolderRule
		if err := rows.Scan(&r.Dir, &r.Title, &r.Year, &r.Season); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (l *Library) mediaRootOf(dir string) string {
	for _, root := range l.MediaRoots() {
		if dir == root || strings.HasPrefix(dir, root+string(os.PathSeparator)) {
			return root
		}
	}
	return ""
}

func (l *Library) checkRuleDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("请选择一个文件夹")
	}
	dir = filepath.Clean(dir)
	root := l.mediaRootOf(dir)
	if root == "" {
		return "", fmt.Errorf("文件夹不在媒体库目录里：%s", dir)
	}
	if root == dir {
		return "", fmt.Errorf("不能把媒体库根目录整个设为一部剧集，请选它下面的文件夹")
	}
	return dir, nil
}

// ---- folder info for the UI ----

type FolderCandidate struct {
	Dir    string      `json:"dir"`
	Videos int         `json:"videos"`
	Rule   *FolderRule `json:"rule,omitempty"`
	Title  string      `json:"title"`
	Year   int         `json:"year"`
}

type WorkFolders struct {
	Folders []FolderCandidate `json:"folders"`
	Default string            `json:"default"`
}

// WorkFolders lists the folders that hold this work's videos (and their parents up to the media root).
func (l *Library) WorkFolders(workID int64) (WorkFolders, error) {
	eps, err := l.episodesWhere("work_id=? AND video_path!='' AND missing=0", workID)
	if err != nil {
		return WorkFolders{}, err
	}
	rules := map[string]FolderRule{}
	if list, err := l.FolderRules(); err == nil {
		for _, r := range list {
			rules[r.Dir] = r
		}
	}
	seen := map[string]bool{}
	var dirs []string
	videoDirs := map[string]int{}
	for _, e := range eps {
		d := filepath.Dir(e.VideoPath)
		videoDirs[d]++
		root := l.mediaRootOf(d)
		for root != "" && d != root && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
			d = filepath.Dir(d)
		}
	}
	sort.Strings(dirs)
	out := WorkFolders{Folders: []FolderCandidate{}}
	for _, d := range dirs {
		var n int
		_ = l.db.QueryRow("SELECT COUNT(*) FROM episodes WHERE missing=0 AND "+underDir, d+string(os.PathSeparator)).Scan(&n)
		c := FolderCandidate{Dir: d, Videos: n}
		r := FolderRule{Dir: d}
		if rr, ok := rules[d]; ok {
			c.Rule = &rr
			r = rr
		}
		c.Title, c.Year = ruleTitle(r)
		out.Folders = append(out.Folders, c)
	}
	for _, c := range out.Folders {
		if c.Rule != nil {
			out.Default = c.Dir
			return out, nil
		}
	}
	best, bestN := "", 0
	for d, n := range videoDirs {
		if n > bestN || (n == bestN && d < best) {
			best, bestN = d, n
		}
	}
	if best != "" && seasonDir.MatchString(filepath.Base(best)) && l.mediaRootOf(filepath.Dir(best)) != filepath.Dir(best) {
		best = filepath.Dir(best)
	}
	out.Default = best
	return out, nil
}

// ---- preview / save / delete ----

type FolderPreviewItem struct {
	Video string `json:"video"`
	Code  string `json:"code"`
}

type FolderPreview struct {
	Title string              `json:"title"`
	Year  int                 `json:"year"`
	Items []FolderPreviewItem `json:"items"`
}

func (l *Library) videosUnder(dir string) []Episode {
	eps, _ := l.episodesWhere("video_path!='' AND missing=0 AND "+underDir+" ORDER BY video_path", dir+string(os.PathSeparator))
	return eps
}

// underDir matches video paths starting with the bound prefix (character-based, safe for CJK and LIKE wildcards).
const underDir = "substr(video_path, 1, length(?1))=?1"

// PreviewFolderRule shows how videos under the folder would be numbered with the rule.
func (l *Library) PreviewFolderRule(r FolderRule) (FolderPreview, error) {
	dir, err := l.checkRuleDir(r.Dir)
	if err != nil {
		return FolderPreview{}, err
	}
	r.Dir = dir
	p := l.newPlacer()
	p.rules = map[string]FolderRule{dir: r}
	out := FolderPreview{Items: []FolderPreviewItem{}}
	out.Title, out.Year = ruleTitle(r)
	eps := l.videosUnder(dir)
	for _, e := range eps {
		pl := p.place(e.VideoPath)
		rel, _ := filepath.Rel(dir, e.VideoPath)
		out.Items = append(out.Items, FolderPreviewItem{Video: rel, Code: fmt.Sprintf("S%02dE%02d", pl.season, pl.episode)})
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Code < out.Items[j].Code })
	return out, nil
}

func (l *Library) scanBusy() bool {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	return l.scanning
}

// SaveFolderRule stores the rule and regroups the videos under the folder right away.
func (l *Library) SaveFolderRule(r FolderRule) (int64, int, error) {
	if l.scanBusy() {
		return 0, 0, fmt.Errorf("正在扫描媒体库，请稍后再试")
	}
	dir, err := l.checkRuleDir(r.Dir)
	if err != nil {
		return 0, 0, err
	}
	r.Dir, r.Title = dir, strings.TrimSpace(r.Title)
	if r.Season < 0 {
		r.Season = 0
	}
	if _, err := l.db.Exec(`INSERT INTO folder_rules(dir, title, year, season) VALUES(?,?,?,?)
		ON CONFLICT(dir) DO UPDATE SET title=excluded.title, year=excluded.year, season=excluded.season`, r.Dir, r.Title, yearOrZero(r.Year), r.Season); err != nil {
		return 0, 0, err
	}
	workID, n := l.regroup(dir)
	return workID, n, nil
}

// DeleteFolderRule removes the rule and lets the videos fall back to automatic recognition.
func (l *Library) DeleteFolderRule(dir string) (int64, int, error) {
	if l.scanBusy() {
		return 0, 0, fmt.Errorf("正在扫描媒体库，请稍后再试")
	}
	dir = filepath.Clean(strings.TrimSpace(dir))
	if _, err := l.db.Exec("DELETE FROM folder_rules WHERE dir=?", dir); err != nil {
		return 0, 0, err
	}
	workID, n := l.regroup(dir)
	return workID, n, nil
}

// regroup re-places every indexed video under dir and returns the work of the first one.
func (l *Library) regroup(dir string) (int64, int) {
	p := l.newPlacer()
	keys := map[int64]string{}
	var first int64
	n := 0
	for _, e := range l.videosUnder(dir) {
		ne, changed, err := l.replace(e, p.place(e.VideoPath), keys)
		if err != nil {
			continue
		}
		if changed {
			n++
		}
		if first == 0 {
			first = ne.WorkID
		}
	}
	l.cleanupOrphans()
	return first, n
}

func (l *Library) workKeyOf(id int64, cache map[int64]string) string {
	if k, ok := cache[id]; ok {
		return k
	}
	var k string
	_ = l.db.QueryRow("SELECT key FROM works WHERE id=?", id).Scan(&k)
	cache[id] = k
	return k
}

// replace moves an episode to the work / season / episode given by p when they differ.
func (l *Library) replace(ep Episode, p placement, keys map[int64]string) (Episode, bool, error) {
	if l.workKeyOf(ep.WorkID, keys) == p.key() && ep.Season == p.season && ep.Episode == p.episode {
		return ep, false, nil
	}
	w, err := l.ensureWork(p.key(), p.title, p.year, p.typ())
	if err != nil {
		return ep, false, err
	}
	keys[w.ID] = w.Key
	if _, err := l.db.Exec("UPDATE episodes SET work_id=?, season=?, episode=?, updated_at=? WHERE id=?", w.ID, p.season, p.episode, now(), ep.ID); err != nil {
		return ep, false, err
	}
	ep.WorkID, ep.Season, ep.Episode = w.ID, p.season, p.episode
	if ghosts, _ := l.episodesWhere("work_id=? AND season=? AND episode=? AND missing=1 AND id!=?", w.ID, p.season, p.episode, ep.ID); len(ghosts) > 0 && !ep.Missing {
		for _, g := range ghosts {
			_, _ = l.db.Exec("UPDATE subtitles SET episode_id=? WHERE episode_id=? AND kind='file'", ep.ID, g.ID)
			_, _ = l.db.Exec("DELETE FROM episodes WHERE id=?", g.ID)
		}
		l.refreshStatus(ep.ID)
	}
	l.relocateSubs(w, ep)
	l.touchWork(w.ID)
	return ep, true, nil
}

// relocateSubs moves an episode's library files into the folder of its (new) work.
func (l *Library) relocateSubs(w Work, ep Episode) {
	subs, _ := l.subsWhere("episode_id=? AND kind='file' AND lib_path!=''", ep.ID)
	dir := l.episodeLibDir(w, ep)
	for _, s := range subs {
		if filepath.Dir(s.LibPath) == dir || !l.inLibRoot(s.LibPath) {
			continue
		}
		dst := filepath.Join(dir, filepath.Base(s.LibPath))
		if fileExists(dst) || os.MkdirAll(dir, 0755) != nil {
			continue
		}
		if err := os.Rename(s.LibPath, dst); err != nil {
			continue
		}
		_, _ = l.db.Exec("UPDATE subtitles SET lib_path=? WHERE id=?", dst, s.ID)
		removeEmptyDirs(filepath.Dir(s.LibPath), l.libRootOf(s.LibPath))
	}
}
