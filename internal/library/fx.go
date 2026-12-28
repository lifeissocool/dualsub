package library

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dualsub/internal/job"
	"dualsub/internal/subtitle"
)

type FxPresetsView struct {
	Presets []subtitle.FxPreset     `json:"presets"`
	Fonts   []subtitle.CommonFxFont `json:"fonts"`
	Schema  string                  `json:"schema"`
	Version int                     `json:"version"`
}

type FxPresetSaveRequest struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Config      subtitle.FxConfig `json:"config"`
	AsCopy      bool              `json:"asCopy"`
}

type FxImportRequest struct {
	JSON     string `json:"json"`
	DryRun   bool   `json:"dryRun"`
	Conflict string `json:"conflict"` // copy / overwrite
}

type FxImportItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CustomFont  bool   `json:"customFont,omitempty"`
	Font        string `json:"font"`
	Action      string `json:"action"` // add / overwrite / copy
}

type FxImportResult struct {
	Items     []FxImportItem `json:"items"`
	Warnings  []string       `json:"warnings"`
	Conflicts int            `json:"conflicts"`
	Saved     int            `json:"saved"`
}

func (l *Library) initFxPresets() {
	base := l.Settings().Style
	for _, p := range subtitle.BuiltinFxPresets(base) {
		raw, _ := json.Marshal(p.Config)
		_, _ = l.db.Exec(`INSERT INTO fx_presets(id, name, description, config_json, source, schema_version, created_at)
			VALUES(?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name, description=excluded.description, config_json=excluded.config_json, source='builtin', schema_version=excluded.schema_version`,
			p.ID, p.Name, p.Description, string(raw), "builtin", subtitle.FxPresetSchemaVersion, 0)
	}
	if l.configDir == "" {
		return
	}
	dir := filepath.Join(l.configDir, "fx-presets")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	builtinIDs := l.builtinPresetIDs()
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		presets, _, err := subtitle.ParseFxPresetPack(raw, base)
		if err != nil {
			continue
		}
		for _, p := range presets {
			if builtinIDs[p.ID] {
				p.ID = p.ID + "-file"
			}
			var existingSource string
			if err := l.db.QueryRow("SELECT source FROM fx_presets WHERE id=?", p.ID).Scan(&existingSource); err == nil && existingSource == "user" {
				continue
			}
			cfgRaw, _ := json.Marshal(p.Config)
			_, _ = l.db.Exec(`INSERT OR REPLACE INTO fx_presets(id, name, description, config_json, source, schema_version, created_at)
				VALUES(?,?,?,?,?,?,?)`, p.ID, p.Name, p.Description, string(cfgRaw), "file", p.SchemaVersion, now())
		}
	}
}

func (l *Library) builtinPresetIDs() map[string]bool {
	out := map[string]bool{}
	for _, p := range subtitle.BuiltinFxPresets(l.Settings().Style) {
		out[p.ID] = true
	}
	return out
}

func (l *Library) ListFxPresets() (FxPresetsView, error) {
	view := FxPresetsView{
		Presets: []subtitle.FxPreset{},
		Fonts:   subtitle.CommonFxFonts,
		Schema:  subtitle.FxPresetSchema,
		Version: subtitle.FxPresetSchemaVersion,
	}
	builtins := subtitle.BuiltinFxPresets(l.Settings().Style)
	builtinOrder := map[string]int{}
	for i, b := range builtins {
		builtinOrder[b.ID] = i + 1
	}
	rows, err := l.db.Query(`SELECT id, name, description, config_json, source, schema_version, created_at FROM fx_presets`)
	if err != nil {
		view.Presets = builtins
		return view, nil
	}
	defer rows.Close()
	seenBuiltin := map[string]bool{}
	var custom []subtitle.FxPreset
	for rows.Next() {
		var p subtitle.FxPreset
		var raw string
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &raw, &p.Source, &p.SchemaVersion, &p.CreatedAt); err != nil {
			continue
		}
		cfg := subtitle.DefaultFxConfig(l.Settings().Style)
		_ = json.Unmarshal([]byte(raw), &cfg)
		p.Config = cfg.Normalize()
		p.CustomFont = !subtitle.IsCommonFxFont(p.Config.Base.Font)
		if p.Source == "builtin" {
			seenBuiltin[p.ID] = true
			continue
		}
		custom = append(custom, p)
	}
	// Always emit fresh builtin presets first (reflecting current style defaults), then custom/file presets.
	view.Presets = append(view.Presets, builtins...)
	sort.Slice(custom, func(i, j int) bool {
		if custom[i].CreatedAt != custom[j].CreatedAt {
			return custom[i].CreatedAt > custom[j].CreatedAt
		}
		return custom[i].Name < custom[j].Name
	})
	_ = builtinOrder
	_ = seenBuiltin
	view.Presets = append(view.Presets, custom...)
	return view, nil
}

func (l *Library) getFxPreset(id string) (subtitle.FxPreset, bool) {
	view, err := l.ListFxPresets()
	if err != nil {
		return subtitle.FxPreset{}, false
	}
	for _, p := range view.Presets {
		if p.ID == id {
			return p, true
		}
	}
	return subtitle.FxPreset{}, false
}

func (l *Library) uniquePresetID(base string) string {
	base = strings.Trim(strings.ToLower(strings.TrimSpace(base)), "-_")
	var sb strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else if len(sb.String()) > 0 && !strings.HasSuffix(sb.String(), "-") {
			sb.WriteByte('-')
		}
	}
	id := strings.Trim(sb.String(), "-_")
	if id == "" {
		id = fmt.Sprintf("user-%d", now()%1000000)
	}
	builtins := l.builtinPresetIDs()
	cand := id
	for i := 2; ; i++ {
		if !builtins[cand] {
			var exists int
			_ = l.db.QueryRow("SELECT COUNT(*) FROM fx_presets WHERE id=?", cand).Scan(&exists)
			if exists == 0 {
				return cand
			}
		}
		cand = fmt.Sprintf("%s-%d", id, i)
	}
}

func (l *Library) SaveFxPreset(req FxPresetSaveRequest) (subtitle.FxPreset, []string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return subtitle.FxPreset{}, nil, fmt.Errorf("请填写预设名称")
	}
	builtins := l.builtinPresetIDs()
	id := strings.TrimSpace(req.ID)
	if req.AsCopy || id == "" {
		base := id
		if base == "" {
			base = "custom"
		}
		id = l.uniquePresetID(base)
	} else if builtins[id] {
		return subtitle.FxPreset{}, nil, fmt.Errorf("内置预设不能直接修改，请另存为新预设")
	}
	norm, warns := req.Config.NormalizeWithWarnings()
	raw, _ := json.Marshal(norm)
	created := now()
	if _, err := l.db.Exec(`INSERT INTO fx_presets(id, name, description, config_json, source, schema_version, created_at)
		VALUES(?,?,?,?,'user',?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, description=excluded.description, config_json=excluded.config_json, source='user', schema_version=excluded.schema_version`,
		id, name, strings.TrimSpace(req.Description), string(raw), subtitle.FxPresetSchemaVersion, created); err != nil {
		return subtitle.FxPreset{}, warns, err
	}
	return subtitle.FxPreset{
		ID:            id,
		Name:          name,
		Description:   strings.TrimSpace(req.Description),
		Config:        norm,
		Source:        "user",
		CustomFont:    !subtitle.IsCommonFxFont(norm.Base.Font),
		SchemaVersion: subtitle.FxPresetSchemaVersion,
		CreatedAt:     created,
	}, warns, nil
}

func (l *Library) DeleteFxPreset(id string) error {
	id = strings.TrimSpace(id)
	if l.builtinPresetIDs()[id] {
		return fmt.Errorf("内置预设无法删除")
	}
	var src string
	if err := l.db.QueryRow("SELECT source FROM fx_presets WHERE id=?", id).Scan(&src); err != nil {
		return fmt.Errorf("找不到预设")
	}
	if src == "builtin" {
		return fmt.Errorf("内置预设无法删除")
	}
	_, err := l.db.Exec("DELETE FROM fx_presets WHERE id=?", id)
	return err
}

func (l *Library) ImportFxPresets(req FxImportRequest) (FxImportResult, error) {
	presets, warns, err := subtitle.ParseFxPresetPack([]byte(req.JSON), l.Settings().Style)
	if err != nil {
		return FxImportResult{Warnings: warns}, err
	}
	builtins := l.builtinPresetIDs()
	res := FxImportResult{Items: []FxImportItem{}, Warnings: warns}
	if res.Warnings == nil {
		res.Warnings = []string{}
	}
	conflictMode := req.Conflict
	if conflictMode != "overwrite" {
		conflictMode = "copy"
	}

	for _, p := range presets {
		action := "add"
		targetID := p.ID
		targetName := p.Name
		if builtins[targetID] {
			targetID = l.uniquePresetID(targetID + "-copy")
			action = "copy"
			res.Warnings = append(res.Warnings, fmt.Sprintf("预设「%s」与内置预设 ID 相同，不能覆盖内置预设，将另存为 %s", p.Name, targetID))
		} else {
			var existingSrc, existingName string
			if err := l.db.QueryRow("SELECT source, name FROM fx_presets WHERE id=?", targetID).Scan(&existingSrc, &existingName); err == nil {
				res.Conflicts++
				if conflictMode == "overwrite" {
					action = "overwrite"
				} else {
					action = "copy"
					targetID = l.uniquePresetID(targetID)
					if existingName == targetName {
						targetName = targetName + "（副本）"
					}
				}
			}
		}
		res.Items = append(res.Items, FxImportItem{
			ID:          targetID,
			Name:        targetName,
			Description: p.Description,
			CustomFont:  p.CustomFont,
			Font:        p.Config.Base.Font,
			Action:      action,
		})
		if !req.DryRun {
			raw, _ := json.Marshal(p.Config)
			if _, err := l.db.Exec(`INSERT INTO fx_presets(id, name, description, config_json, source, schema_version, created_at)
				VALUES(?,?,?,?,'user',?,?)
				ON CONFLICT(id) DO UPDATE SET name=excluded.name, description=excluded.description, config_json=excluded.config_json, source='user', schema_version=excluded.schema_version`,
				targetID, targetName, p.Description, string(raw), p.SchemaVersion, now()); err == nil {
				res.Saved++
			}
		}
	}
	return res, nil
}

func (l *Library) ExportFxPresets(ids []string, customOnly bool) ([]byte, error) {
	view, err := l.ListFxPresets()
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			want[id] = true
		}
	}
	var picked []subtitle.FxPreset
	for _, p := range view.Presets {
		if len(want) > 0 {
			if want[p.ID] {
				picked = append(picked, p)
			}
			continue
		}
		if customOnly && p.Source == "builtin" {
			continue
		}
		picked = append(picked, p)
	}
	if len(picked) == 0 {
		return nil, fmt.Errorf("没有可导出的预设")
	}
	return subtitle.FormatFxPresetPack(picked)
}

// ---- FX source selection, plan, preview & execution ----

type FxRequest struct {
	EpisodeIDs []int64            `json:"episodeIds"`
	SubID      int64              `json:"subId,omitempty"`
	Lang       string             `json:"lang"`
	Rule       string             `json:"rule"`
	PresetID   string             `json:"presetId"`
	PresetName string             `json:"presetName"`
	Config     *subtitle.FxConfig `json:"config,omitempty"`
	Beside     bool               `json:"beside"`
}

type FxPlanView struct {
	Rows            []PlanRow               `json:"rows"`
	Options         []RuleOption            `json:"options"`
	Counts          map[string]int          `json:"counts"`
	Cues            int                     `json:"cues"`
	TotalBatches    int                     `json:"totalBatches"`
	UncachedBatches int                     `json:"uncachedBatches"`
	AllCached       bool                    `json:"allCached"`
	Ready           string                  `json:"ready,omitempty"`
	CustomFont      bool                    `json:"customFont"`
	Preview         []subtitle.FxPreviewCue `json:"preview"`
}

type FxPreviewResult struct {
	Preview []subtitle.FxPreviewCue `json:"preview"`
	ASS     string                  `json:"ass"`
}

func (l *Library) resolveFxConfig(req FxRequest) (subtitle.FxConfig, string, string) {
	label := strings.TrimSpace(req.PresetName)
	slug := sanitizeFxSlug(req.PresetID)
	if req.PresetID == "" {
		slug = "custom"
	}
	if req.Config != nil {
		if label == "" && req.PresetID != "" {
			if p, ok := l.getFxPreset(req.PresetID); ok {
				label = p.Name
				slug = sanitizeFxSlug(p.ID)
			}
		}
		if label == "" {
			label = "自定义特效"
		}
		return req.Config.Normalize(), label, slug
	}
	if req.PresetID != "" {
		if p, ok := l.getFxPreset(req.PresetID); ok {
			if label == "" {
				label = p.Name
			}
			return p.Config.Normalize(), label, sanitizeFxSlug(p.ID)
		}
	}
	builtins := subtitle.BuiltinFxPresets(l.Settings().Style)
	return builtins[0].Config.Normalize(), builtins[0].Name, sanitizeFxSlug(builtins[0].ID)
}

func fxLangMatch(have, want string) int {
	if want == "" || want == "any" {
		if isBilingual(have) {
			return 0
		}
		if langFamily(have) == "zh" {
			return 1
		}
		if langFamily(have) == "en" {
			return 2
		}
		return 3
	}
	if want == "bi" {
		if have == "bi" {
			return 0
		}
		if isBilingual(have) {
			return 1
		}
		return -1
	}
	return langScore(have, want)
}

func sortSubsForFx(subs []Sub) {
	// File subtitles beat embedded tracks. Existing bilingual files stay ahead of monolingual ones.
	rank := map[string]int{
		"merge": 0, "ai": 1, "beside": 2, "local": 3, "mkv": 4, "assrt": 5,
		"opensubtitles": 6, "subdl": 7, "shooter": 8, "embedded": 9,
	}
	sort.SliceStable(subs, func(i, j int) bool {
		ri, ok := rank[subs[i].Origin]
		if !ok {
			ri = 5
		}
		rj, ok := rank[subs[j].Origin]
		if !ok {
			rj = 5
		}
		if ri != rj {
			return ri < rj
		}
		// Prefer ASS/SRT with more cues
		return subs[i].Cues > subs[j].Cues
	})
}

func pickFxSub(subs []Sub, req FxRequest) *Sub {
	if req.SubID > 0 {
		for i := range subs {
			if subs[i].ID == req.SubID && !subs[i].Bitmap {
				return &subs[i]
			}
		}
	}
	var cands []Sub
	for _, s := range subs {
		if s.Bitmap || s.Origin == "fx" {
			continue
		}
		if req.Rule != "" && req.Rule != "auto" {
			if ruleKey(s) == req.Rule {
				cands = append(cands, s)
			}
			continue
		}
		if fxLangMatch(s.Lang, req.Lang) < 0 {
			continue
		}
		cands = append(cands, s)
	}
	if len(cands) == 0 {
		return nil
	}
	sortSubsForFx(cands)
	sort.SliceStable(cands, func(i, j int) bool {
		return fxLangMatch(cands[i].Lang, req.Lang) < fxLangMatch(cands[j].Lang, req.Lang)
	})
	return &cands[0]
}

func fxRuleOptions(all map[int64][]Sub, wantLang string) []RuleOption {
	counts := map[string]int{}
	labels := map[string]string{}
	for _, subs := range all {
		seen := map[string]bool{}
		for _, s := range subs {
			if s.Bitmap || s.Origin == "fx" || fxLangMatch(s.Lang, wantLang) < 0 {
				continue
			}
			k := ruleKey(s)
			if seen[k] {
				continue
			}
			seen[k] = true
			counts[k]++
			labels[k] = OriginLabel(s.Origin) + " · " + LangLabel(s.Lang)
		}
	}
	out := []RuleOption{}
	for k, n := range counts {
		out = append(out, RuleOption{Value: k, Label: labels[k], Count: n})
	}
	sortRuleOptions(out)
	return out
}

func (l *Library) readFileSubCues(s Sub) ([]subtitle.Cue, bool) {
	if s.Kind == "embedded" {
		return nil, false
	}
	p := s.LibPath
	if p == "" {
		p = s.BesidePath
	}
	if p == "" {
		return nil, false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	parsed := subtitle.ParseSubtitle(filepath.Base(p), string(raw))
	if len(parsed) == 0 {
		return nil, false
	}
	return subtitle.PrepareFxCues(parsed, isBilingual(s.Lang)), true
}

func (l *Library) FxPlan(req FxRequest) (FxPlanView, error) {
	eps, subs, w, err := l.loadScope(req.EpisodeIDs)
	if err != nil {
		return FxPlanView{}, err
	}
	cfg, _, _ := l.resolveFxConfig(req)
	st := l.Settings()
	st.AI = st.AI.forFx()
	batchSize := st.AI.BatchSize
	if batchSize <= 0 {
		batchSize = 40
	}

	view := FxPlanView{
		Options:    fxRuleOptions(subs, req.Lang),
		Counts:     map[string]int{},
		CustomFont: !subtitle.IsCommonFxFont(cfg.Base.Font),
	}

	var previewCues []subtitle.Cue
	var previewNotes map[int]subtitle.FxNote

	for _, e := range eps {
		src := pickFxSub(subs[e.ID], req)
		row := PlanRow{EpisodeID: e.ID, Code: epCode(w, e), Primary: brief(src)}
		switch {
		case src == nil:
			row.Action = "missing"
			if req.Lang != "" && req.Lang != "any" {
				row.Note = "没有可用的" + LangLabel(req.Lang) + "字幕"
			} else {
				row.Note = "没有可用字幕"
			}
		case src.Kind == "embedded" && e.Missing:
			row.Action, row.Note = "missing", "视频缺失，无法读取内封字幕"
		default:
			row.Action, row.Note = "fx", "生成特效 ASS"
			cuesCount := src.Cues
			if fileCues, ok := l.readFileSubCues(*src); ok {
				cuesCount = len(fileCues)
				if len(previewCues) == 0 {
					previewCues = fileCues
					if cfg.UseAI {
						previewNotes = l.cachedFxNotesForCues(fileCues, cfg, st.AI.forFx(), batchSize)
					}
				}
				if cfg.UseAI {
					totalB, uncachedB := l.countFxBatches(fileCues, cfg, st.AI.forFx(), batchSize)
					view.TotalBatches += totalB
					view.UncachedBatches += uncachedB
				}
			} else {
				if cuesCount == 0 {
					cuesCount = 600
				}
				if cfg.UseAI {
					b := (cuesCount + batchSize - 1) / batchSize
					view.TotalBatches += b
					view.UncachedBatches += b
				}
			}
			view.Cues += cuesCount
		}
		view.Counts[row.Action]++
		view.Rows = append(view.Rows, row)
	}

	if cfg.UseAI {
		if view.TotalBatches > 0 && view.UncachedBatches == 0 {
			view.AllCached = true
		} else if view.UncachedBatches > 0 {
			if err := st.AI.ready(); err != nil {
				view.Ready = err.Error()
			}
		}
	}
	view.Preview = subtitle.BuildFxPreview(previewCues, previewNotes, cfg)
	return view, nil
}

func (l *Library) FxPreview(req FxRequest) (FxPreviewResult, error) {
	cfg, _, _ := l.resolveFxConfig(req)
	st := l.Settings()
	st.AI = st.AI.forFx()
	var sampleCues []subtitle.Cue
	var notes map[int]subtitle.FxNote
	if len(req.EpisodeIDs) > 0 {
		if eps, subs, _, err := l.loadScope(req.EpisodeIDs); err == nil {
			for _, e := range eps {
				if src := pickFxSub(subs[e.ID], req); src != nil {
					if fc, ok := l.readFileSubCues(*src); ok {
						sampleCues = fc
						if cfg.UseAI {
							notes = l.cachedFxNotesForCues(fc, cfg, st.AI, st.AI.BatchSize)
						}
						break
					}
				}
			}
		}
	}
	preview := subtitle.BuildFxPreview(sampleCues, notes, cfg)
	// Build a small ASS snippet from those preview cues for inspection
	snippetCues := make([]subtitle.Cue, 0, len(preview))
	snippetNotes := map[int]subtitle.FxNote{}
	for k, pc := range preview {
		snippetCues = append(snippetCues, subtitle.Cue{
			StartMs:       pc.StartMs,
			EndMs:         pc.EndMs,
			PrimaryText:   pc.Primary,
			SecondaryText: pc.Secondary,
		})
		if n, ok := notes[pc.Index]; ok {
			n.Index = k
			snippetNotes[k] = n
		}
	}
	return FxPreviewResult{
		Preview: preview,
		ASS:     subtitle.RenderFx(snippetCues, snippetNotes, cfg),
	}, nil
}

func (l *Library) StartFx(req FxRequest) (job.Snapshot, error) {
	plan, err := l.FxPlan(req)
	if err != nil {
		return job.Snapshot{}, err
	}
	if plan.Ready != "" {
		return job.Snapshot{}, fmt.Errorf("%s", plan.Ready)
	}
	cfg, presetLabel, presetSlug := l.resolveFxConfig(req)
	var eps []Episode
	for _, r := range plan.Rows {
		if r.Action == "fx" {
			e, _ := l.getEpisode(r.EpisodeID)
			eps = append(eps, e)
		}
	}
	if len(eps) == 0 {
		return job.Snapshot{}, fmt.Errorf("没有可转换的剧集")
	}
	items, title := l.taskItems(eps)
	// Episodes run side by side and share one pool of in-flight AI requests, so the pool never idles while
	// one episode waits for its last batches.
	sem := make(chan struct{}, max(1, l.Settings().AI.forFx().Concurrency))
	return l.jobs.StartTaskN("特效字幕 · "+title, "fx", items, fxEpisodeWorkers, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		return l.fxEpisode(ctx, eps[i], req, cfg, presetLabel, presetSlug, sem, report)
	}, nil)
}

const fxEpisodeWorkers = 3

func (l *Library) fxEpisode(ctx context.Context, e Episode, req FxRequest, cfg subtitle.FxConfig, presetLabel, presetSlug string, sem chan struct{}, report job.Report) (job.TaskResult, error) {
	w, err := l.getWork(e.WorkID)
	if err != nil {
		return job.TaskResult{}, err
	}
	subs, _ := l.subsOf(e.ID)
	src := pickFxSub(subs, req)
	if src == nil {
		return job.TaskResult{}, fmt.Errorf("找不到可用的源字幕")
	}
	report(0.02, "读取源字幕")
	job.Logf(ctx, job.LogInfo, "特效来源：%s", brief(src).Label)
	loaded, err := l.loadCues(ctx, e, []Sub{*src}, func(f float64) { report(f*0.2, "提取内封字幕") })
	if err != nil {
		return job.TaskResult{}, err
	}
	report(0.2, "源字幕已就绪")
	cues := subtitle.PrepareFxCues(loaded[src.ID], isBilingual(src.Lang))
	if len(cues) == 0 {
		return job.TaskResult{}, fmt.Errorf("源字幕内容为空")
	}
	var notes map[int]subtitle.FxNote
	if cfg.UseAI {
		notes, err = l.annotateFxCues(ctx, w, cues, cfg, sem, func(done, total int) {
			report(0.2+0.72*float64(done)/float64(maxIntFx(1, total)), fmt.Sprintf("AI 标注 %d/%d", done, total))
		})
		if err != nil {
			return job.TaskResult{}, err
		}
	} else {
		report(0.6, "渲染 ASS 特效")
	}
	ass := subtitle.RenderFx(cues, notes, cfg)
	saved, err := l.storeFxSub(w, e, ass, src.Lang, presetSlug, presetLabel, req.Beside)
	if err != nil && saved.ID == 0 {
		return job.TaskResult{}, err
	}
	msg := "已生成特效字幕（" + presetLabel + "）"
	if saved.BesidePath != "" {
		msg += "，已放到视频旁"
	}
	if s := fxNoteStats(notes, cfg); s != "" {
		msg += "；" + s
	}
	if err != nil {
		msg += "；" + err.Error()
	}
	return job.TaskResult{Output: saved.LibPath, Message: msg}, nil
}

func maxIntFx(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (l *Library) storeFxSub(w Work, ep Episode, text, lang, presetSlug, presetLabel string, beside bool) (Sub, error) {
	lib := l.fxLibPath(w, ep, lang, presetSlug)
	if l.Settings().FxConflict != "overwrite" {
		lib = l.freeLibPath(lib)
	}
	s, err := l.storeTextAt(w, ep, text, lib, lang, "fx", false)
	if err != nil && s.ID == 0 {
		return s, err
	}
	s.Origin = "fx"
	s.Label = presetLabel
	_, _ = l.db.Exec("UPDATE subtitles SET origin='fx', label=? WHERE id=?", presetLabel, s.ID)
	if beside && !ep.Missing && ep.VideoPath != "" {
		put, bErr := l.PutBeside(s.ID)
		if bErr == nil {
			put.Label = presetLabel
			return put, nil
		}
		return s, fmt.Errorf("已入库，但放到视频旁失败：%v", bErr)
	}
	return s, nil
}
