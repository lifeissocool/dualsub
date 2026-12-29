package library

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"dualsub/internal/job"
	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

type AIConfig struct {
	BaseURL       string  `json:"baseUrl"`
	Model         string  `json:"model"`
	FxModel       string  `json:"fxModel"` // empty: reuse Model for AI subtitle effects
	APIKey        string  `json:"apiKey"`
	BatchSize     int     `json:"batchSize"`
	Concurrency   int     `json:"concurrency"`
	FxConcurrency int     `json:"fxConcurrency"` // AI subtitle effects; shared by all episodes of one task
	TimeoutSec    int     `json:"timeoutSec"`    // per AI request; 0 means the default
	Temperature   float64 `json:"temperature"`
	AutoGlossary  bool    `json:"autoGlossary"`
	Thinking      bool    `json:"thinking"` // false: ask hybrid models to skip reasoning (much faster)
	// Prompts holds only customised prompt texts by prompt id; absent ids use the built-in default.
	Prompts map[string]string `json:"prompts,omitempty"`
}

type Settings struct {
	MediaRoots     []string `json:"mediaRoots"`
	LibRoot        string   `json:"libRoot"`
	LibRoots       []string `json:"libRoots"`
	ShowQuickMerge bool     `json:"showQuickMerge"`
	BesideDefault  bool     `json:"besideDefault"`
	Naming         string   `json:"naming"`
	Conflict       string   `json:"conflict"`
	// FxConflict decides what happens when a generated effect subtitle (.fx.ass) already exists in the library
	// or beside the video: "rename" keeps the old one and saves the new one with a number, "overwrite" replaces it.
	FxConflict    string         `json:"fxConflict"`
	PrimaryLang   string         `json:"primaryLang"`
	SecondaryLang string         `json:"secondaryLang"`
	Style         subtitle.Style `json:"style"`
	AI            AIConfig       `json:"ai"`
	DevMode       bool           `json:"devMode"`
}

func cleanPaths(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range list {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func (s Settings) normalize(defaultRoot string, defaultMedia []string) Settings {
	s.MediaRoots = cleanPaths(s.MediaRoots)
	if len(s.MediaRoots) == 0 && len(defaultMedia) > 0 {
		s.MediaRoots = cleanPaths(defaultMedia)
	}
	if s.MediaRoots == nil {
		s.MediaRoots = []string{}
	}
	libRoots := cleanPaths(s.LibRoots)
	if lr := strings.TrimSpace(s.LibRoot); lr != "" {
		lr = filepath.Clean(lr)
		if len(libRoots) == 0 {
			libRoots = []string{lr}
		}
	}
	if len(libRoots) == 0 && defaultRoot != "" {
		libRoots = []string{filepath.Clean(defaultRoot)}
	}
	s.LibRoots = libRoots
	if len(libRoots) > 0 {
		s.LibRoot = libRoots[0]
	} else {
		s.LibRoot = filepath.Clean(defaultRoot)
	}
	if s.Naming != "iso" {
		s.Naming = "code"
	}
	switch s.Conflict {
	case "overwrite", "rename", "skip":
	default:
		s.Conflict = "skip"
	}
	if s.FxConflict != "overwrite" {
		s.FxConflict = "rename"
	}
	if !validSettingLang(s.PrimaryLang) {
		s.PrimaryLang = "chs"
	}
	if !validSettingLang(s.SecondaryLang) {
		s.SecondaryLang = "eng"
	}
	if s.SecondaryLang == s.PrimaryLang {
		if s.PrimaryLang == "eng" {
			s.SecondaryLang = "chs"
		} else {
			s.SecondaryLang = "eng"
		}
	}
	s.Style = s.Style.Normalize()
	if s.AI.BatchSize <= 0 {
		s.AI.BatchSize = 40
	}
	if s.AI.BatchSize < 10 {
		s.AI.BatchSize = 10
	}
	if s.AI.BatchSize > 100 {
		s.AI.BatchSize = 100
	}
	if s.AI.Concurrency <= 0 {
		s.AI.Concurrency = 2
	}
	if s.AI.Concurrency > 8 {
		s.AI.Concurrency = 8
	}
	if s.AI.FxConcurrency <= 0 {
		s.AI.FxConcurrency = 6
	}
	if s.AI.FxConcurrency > 16 {
		s.AI.FxConcurrency = 16
	}
	if s.AI.TimeoutSec <= 0 {
		s.AI.TimeoutSec = 180
	}
	if s.AI.TimeoutSec < 30 {
		s.AI.TimeoutSec = 30
	}
	if s.AI.TimeoutSec > 3600 {
		s.AI.TimeoutSec = 3600
	}
	if s.AI.Temperature < 0 || s.AI.Temperature > 1.5 {
		s.AI.Temperature = 0.3
	}
	s.AI.BaseURL = strings.TrimRight(strings.TrimSpace(s.AI.BaseURL), "/")
	s.AI.Model = strings.TrimSpace(s.AI.Model)
	s.AI.FxModel = strings.TrimSpace(s.AI.FxModel)
	if s.AI.Prompts != nil {
		s.AI.Prompts = cleanPrompts(s.AI.Prompts)
	}
	return s
}

func defaultSettings() Settings {
	return Settings{
		BesideDefault: true,
		Naming:        "code",
		Conflict:      "skip",
		FxConflict:    "rename",
		PrimaryLang:   "chs",
		SecondaryLang: "eng",
		Style:         subtitle.DefaultStyle(),
		AI: AIConfig{
			BaseURL:       "https://api.openai.com/v1",
			Model:         "gpt-4o-mini",
			BatchSize:     40,
			Concurrency:   2,
			FxConcurrency: 6,
			TimeoutSec:    180,
			Temperature:   0.3,
			AutoGlossary:  true,
		},
	}
}

type Library struct {
	db          *sql.DB
	configDir   string
	roots       []string
	jobs        *job.Manager
	onlineCfg   func() online.Config
	defaultRoot string

	mu       sync.Mutex
	settings Settings

	scanMu   sync.Mutex
	scanning bool
	lastScan time.Time
	scanJob  string

	packMu sync.Mutex
	packs  map[string]*Pack

	searchMu    sync.Mutex
	searchCache map[string]cachedSearch
}

type cachedSearch struct {
	res online.SearchResult
	at  time.Time
}

// Open opens (or creates) the library index in configDir.
func Open(configDir string, roots []string, jobs *job.Manager, onlineCfg func() online.Config) (*Library, error) {
	db, err := openDB(configDir)
	if err != nil {
		return nil, err
	}
	def := filepath.Join(configDir, "library")
	if env := strings.TrimSpace(os.Getenv("DUALSUB_LIBRARY")); env != "" {
		def = env
	} else if len(roots) > 0 {
		def = filepath.Join(roots[0], "字幕库")
	}
	l := &Library{db: db, configDir: configDir, roots: roots, jobs: jobs, onlineCfg: onlineCfg, defaultRoot: def, packs: map[string]*Pack{}}
	l.settings = defaultSettings()
	var raw string
	if err := db.QueryRow("SELECT value FROM settings WHERE key='settings'").Scan(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &l.settings)
	}
	l.settings = l.settings.normalize(def, roots)
	l.adoptSkipConflictDefault()
	l.importLegacyPacks()
	l.initFxPresets()
	return l, nil
}

func (l *Library) Close() error { return l.db.Close() }

// adoptSkipConflictDefault moves the old built-in beside-file policy from overwrite to skip once.
// A later explicit choice of overwrite is kept, because the marker is already stored.
func (l *Library) adoptSkipConflictDefault() {
	var marker string
	if err := l.db.QueryRow("SELECT value FROM settings WHERE key='conflictDefault'").Scan(&marker); err == nil && marker == "skip" {
		return
	}
	if l.settings.Conflict == "overwrite" {
		l.settings.Conflict = "skip"
		raw, _ := json.Marshal(l.settings)
		_, _ = l.db.Exec("INSERT INTO settings(key, value) VALUES('settings', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(raw))
	}
	_, _ = l.db.Exec("INSERT INTO settings(key, value) VALUES('conflictDefault', 'skip') ON CONFLICT(key) DO UPDATE SET value=excluded.value")
}

func (l *Library) Settings() Settings {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.settings
}

// PublicSettings masks secrets for the UI.
func (l *Library) PublicSettings() Settings {
	s := l.Settings()
	s.AI.APIKey = maskKey(s.AI.APIKey)
	s.AI.Prompts = nil // edited through the prompts API
	return s
}

func (l *Library) SaveSettings(in Settings) (Settings, error) {
	l.mu.Lock()
	cur := l.settings
	l.mu.Unlock()
	if strings.HasPrefix(in.AI.APIKey, "****") {
		in.AI.APIKey = cur.AI.APIKey
	}
	in.AI.APIKey = strings.TrimSpace(in.AI.APIKey)
	// The settings form omits prompts (nil). An explicit map, including an empty one, replaces them.
	if in.AI.Prompts == nil {
		in.AI.Prompts = cur.AI.Prompts
	}
	in = in.normalize(l.defaultRoot, l.roots)
	if len(in.LibRoots) == 0 {
		return cur, fmt.Errorf("至少需要一个字幕库目录")
	}
	for _, r := range in.LibRoots {
		if !filepath.IsAbs(r) {
			return cur, fmt.Errorf("字幕库目录必须是绝对路径: %s", r)
		}
		if err := os.MkdirAll(r, 0755); err != nil {
			return cur, fmt.Errorf("无法创建字幕库目录 %s: %w", r, err)
		}
	}
	for _, r := range in.MediaRoots {
		if !filepath.IsAbs(r) {
			return cur, fmt.Errorf("媒体库目录必须是绝对路径: %s", r)
		}
	}
	raw, _ := json.Marshal(in)
	if _, err := l.db.Exec("INSERT INTO settings(key, value) VALUES('settings', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(raw)); err != nil {
		return cur, err
	}
	l.mu.Lock()
	l.settings = in
	l.mu.Unlock()
	return l.PublicSettings(), nil
}

func maskKey(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 4 {
		return "****"
	}
	return "****" + v[len(v)-4:]
}

// ---- language & naming helpers ----

// codeLang maps setting codes (chs/cht/eng/jpn/...) to library language codes.
func codeLang(code string) string {
	switch code {
	case "cht":
		return "zh-tw"
	case "eng":
		return "en"
	case "chs":
		return "zh"
	}
	if info, ok := subtitle.LangByCode(code); ok {
		return info.Lib
	}
	return "zh"
}

func normalizeDescribedLang(l string) string {
	switch l {
	case "bilingual":
		return "bi"
	case "bilingual-tw":
		return "bi-tw"
	case "zh", "zh-tw", "en":
		return l
	case "":
		return "other"
	}
	if a, b, ok := splitBi(l); ok {
		if textLangFamily(langFamily(a)) && textLangFamily(langFamily(b)) && langFamily(a) != langFamily(b) {
			return l
		}
		return "other"
	}
	if _, ok := commonLang(l); ok {
		return l
	}
	return "other"
}

var langLabels = map[string]string{
	"bi": "中英双语", "bi-tw": "繁英双语", "zh": "简体中文", "zh-tw": "繁体中文", "en": "英文", "other": "其他语言",
}

func LangLabel(l string) string {
	if v, ok := langLabels[l]; ok {
		return v
	}
	if a, b, ok := splitBi(l); ok {
		return shortLang(a) + shortLang(b) + "双语"
	}
	if info, ok := commonLang(l); ok {
		return info.Label
	}
	return "未知"
}

var originLabels = map[string]string{
	"embedded": "内封", "mkv": "内封提取", "assrt": "射手网(伪)", "opensubtitles": "OpenSubtitles", "subdl": "SubDL",
	"shooter": "射手", "local": "本地导入", "beside": "视频旁", "merge": "合并生成", "ai": "AI 翻译", "fx": "特效字幕",
}

func OriginLabel(o string) string {
	if v, ok := originLabels[o]; ok {
		return v
	}
	return o
}

func (s Settings) suffixFor(lang string) string {
	if a, b, ok := splitBi(lang); ok {
		if s.Naming == "iso" {
			// 一个文件只能标一种语言：优先标非英文的那一边
			if langFamily(a) == "en" {
				return s.suffixFor(b)
			}
			return s.suffixFor(a)
		}
		return s.suffixFor(a) + "-" + s.suffixFor(b)
	}
	if s.Naming == "iso" {
		switch lang {
		case "bi", "zh":
			return "zh"
		case "bi-tw", "zh-tw":
			return "zh-TW"
		case "en":
			return "en"
		}
		if info, ok := commonLang(lang); ok {
			return info.Lib
		}
		return "und"
	}
	zhFirst := s.PrimaryLang != "eng"
	switch lang {
	case "bi":
		if zhFirst {
			return "chs-eng"
		}
		return "eng-chs"
	case "bi-tw":
		if zhFirst {
			return "cht-eng"
		}
		return "eng-cht"
	case "zh":
		return "chs"
	case "zh-tw":
		return "cht"
	case "en":
		return "eng"
	}
	if info, ok := commonLang(lang); ok {
		return info.Code
	}
	return "und"
}

var unsafeName = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]+`)

func safeName(s string) string {
	s = strings.TrimSpace(unsafeName.ReplaceAllString(s, " "))
	s = strings.Trim(s, ". ")
	if s == "" {
		return "未命名"
	}
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}

func workDirName(w Work) string {
	name := safeName(w.Title)
	if w.Year > 0 {
		name += fmt.Sprintf(" (%d)", w.Year)
	}
	return name
}

// episodeStem is the base file name used for subtitles of an episode.
func episodeStem(w Work, ep Episode) string {
	if ep.VideoPath != "" {
		base := filepath.Base(ep.VideoPath)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	if w.Type == "movie" {
		return safeName(w.Title)
	}
	return fmt.Sprintf("%s S%02dE%02d", safeName(w.Title), ep.Season, ep.Episode)
}

func (l *Library) episodeLibDir(w Work, ep Episode) string {
	dir := filepath.Join(l.Settings().LibRoot, workDirName(w))
	if w.Type != "movie" {
		dir = filepath.Join(dir, fmt.Sprintf("S%02d", ep.Season))
	}
	return dir
}

// libPathFor builds the library file path for a new subtitle.
func (l *Library) libPathFor(w Work, ep Episode, lang, origin, ext string) string {
	st := l.Settings()
	name := episodeStem(w, ep) + "." + st.suffixFor(lang) + "." + origin + ext
	return filepath.Join(l.episodeLibDir(w, ep), name)
}

func (l *Library) besidePathFor(ep Episode, lang, ext string) string {
	if ep.VideoPath == "" {
		return ""
	}
	base := strings.TrimSuffix(ep.VideoPath, filepath.Ext(ep.VideoPath))
	return base + "." + l.Settings().suffixFor(lang) + ext
}

func (l *Library) besideFxPathFor(ep Episode, lang, slug, ext string) string {
	if ep.VideoPath == "" {
		return ""
	}
	base := strings.TrimSuffix(ep.VideoPath, filepath.Ext(ep.VideoPath))
	name := base + "." + l.Settings().suffixFor(lang) + ".fx"
	if slug != "" {
		name += "." + sanitizeFxSlug(slug)
	}
	return name + ext
}

func subtitleExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".srt":
		return ".srt"
	case ".ass":
		return ".ass"
	case ".ssa":
		return ".ssa"
	case ".vtt":
		return ".vtt"
	}
	return ""
}

func (l *Library) MediaRoots() []string {
	s := l.Settings()
	if len(s.MediaRoots) > 0 {
		return s.MediaRoots
	}
	return l.roots
}

func (l *Library) LibRoots() []string {
	s := l.Settings()
	if len(s.LibRoots) > 0 {
		return s.LibRoots
	}
	if s.LibRoot != "" {
		return []string{s.LibRoot}
	}
	return nil
}

func (l *Library) libRootOf(p string) string {
	p = filepath.Clean(p)
	for _, root := range l.LibRoots() {
		if p == root || strings.HasPrefix(p, root+string(os.PathSeparator)) {
			return root
		}
	}
	return l.Settings().LibRoot
}

func (l *Library) inLibRoot(p string) bool {
	p = filepath.Clean(p)
	for _, root := range l.LibRoots() {
		if p == root || strings.HasPrefix(p, root+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}
