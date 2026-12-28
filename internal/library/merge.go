package library

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"dualsub/internal/job"
	"dualsub/internal/subtitle"
)

type Slot struct {
	Lang string `json:"lang"`
	Rule string `json:"rule"`
}

type SubBrief struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
	Cues  int    `json:"cues"`
	// Bilingual tells the UI whether this subtitle carries two languages (relevant for FX secondary-line settings).
	Bilingual bool `json:"bilingual"`
}

type RuleOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

func brief(s *Sub) *SubBrief {
	if s == nil {
		return nil
	}
	label := OriginLabel(s.Origin) + " · " + LangLabel(s.Lang)
	if s.Kind == "embedded" {
		label = fmt.Sprintf("内封 #%d · %s", s.TrackNo, LangLabel(s.Lang))
		if s.Label != "" {
			label += "（" + s.Label + "）"
		}
	}
	return &SubBrief{ID: s.ID, Label: label, Cues: s.Cues, Bilingual: isBilingual(s.Lang)}
}

func langScore(have, want string) int {
	if have == want {
		return 0
	}
	if langFamily(have) == langFamily(want) && langFamily(want) != "other" && langFamily(want) != "bi" {
		return 1
	}
	return -1
}

func ruleKey(s Sub) string { return s.Kind + "|" + s.Origin + "|" + s.Lang }

func pickSub(subs []Sub, slot Slot) *Sub {
	var cands []Sub
	for _, s := range subs {
		if s.Bitmap {
			continue
		}
		if slot.Rule != "" && slot.Rule != "auto" {
			if ruleKey(s) == slot.Rule {
				cands = append(cands, s)
			}
			continue
		}
		if s.Origin == "merge" || s.Origin == "fx" || langScore(s.Lang, slot.Lang) < 0 {
			continue
		}
		cands = append(cands, s)
	}
	if len(cands) == 0 {
		return nil
	}
	sortSubsForAuto(cands)
	sort.SliceStable(cands, func(i, j int) bool { return langScore(cands[i].Lang, slot.Lang) < langScore(cands[j].Lang, slot.Lang) })
	return &cands[0]
}

func ruleOptions(all map[int64][]Sub, lang string) []RuleOption {
	counts := map[string]int{}
	labels := map[string]string{}
	for _, subs := range all {
		seen := map[string]bool{}
		for _, s := range subs {
			if s.Bitmap || s.Origin == "merge" || s.Origin == "fx" || langScore(s.Lang, lang) < 0 {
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

// sortRuleOptions lists existing file subtitles before embedded tracks, matching auto pick order.
func sortRuleOptions(out []RuleOption) {
	sort.Slice(out, func(i, j int) bool {
		ei := strings.HasPrefix(out[i].Value, "embedded|")
		ej := strings.HasPrefix(out[j].Value, "embedded|")
		if ei != ej {
			return !ei
		}
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
}

func biLang(a, b string) (string, error) {
	fa, fb := langFamily(a), langFamily(b)
	if !textLangFamily(fa) || !textLangFamily(fb) {
		return "", fmt.Errorf("不支持的语言，请从列表里选择")
	}
	if fa == fb {
		return "", fmt.Errorf("主字幕和副字幕不能是同一种语言")
	}
	if (fa == "zh" && fb == "en") || (fa == "en" && fb == "zh") {
		if a == "zh-tw" || b == "zh-tw" {
			return "bi-tw", nil
		}
		return "bi", nil
	}
	return "bi:" + a + "+" + b, nil
}

// ---- merge ----

type MergeRequest struct {
	EpisodeIDs []int64 `json:"episodeIds"`
	Primary    Slot    `json:"primary"`
	Secondary  Slot    `json:"secondary"`
	AIFill     bool    `json:"aiFill"`
	SkipDone   bool    `json:"skipDone"`
	Format     string  `json:"format"`
	Beside     bool    `json:"beside"`
}

type PlanRow struct {
	EpisodeID int64     `json:"episodeId"`
	Code      string    `json:"code"`
	Action    string    `json:"action"`
	Note      string    `json:"note"`
	Primary   *SubBrief `json:"primary"`
	Secondary *SubBrief `json:"secondary"`
}

type MergePlan struct {
	Rows             []PlanRow      `json:"rows"`
	PrimaryOptions   []RuleOption   `json:"primaryOptions"`
	SecondaryOptions []RuleOption   `json:"secondaryOptions"`
	Counts           map[string]int `json:"counts"`
}

func (l *Library) loadScope(ids []int64) ([]Episode, map[int64][]Sub, Work, error) {
	eps, err := l.episodesByIDs(ids)
	if err != nil {
		return nil, nil, Work{}, err
	}
	subs := map[int64][]Sub{}
	for _, e := range eps {
		subs[e.ID], _ = l.subsOf(e.ID)
	}
	w, err := l.getWork(eps[0].WorkID)
	return eps, subs, w, err
}

func (l *Library) MergePlan(req MergeRequest) (MergePlan, error) {
	if _, err := biLang(req.Primary.Lang, req.Secondary.Lang); err != nil {
		return MergePlan{}, err
	}
	eps, subs, w, err := l.loadScope(req.EpisodeIDs)
	if err != nil {
		return MergePlan{}, err
	}
	plan := MergePlan{PrimaryOptions: ruleOptions(subs, req.Primary.Lang), SecondaryOptions: ruleOptions(subs, req.Secondary.Lang), Counts: map[string]int{}}
	for _, e := range eps {
		row := l.mergeRow(w, e, subs[e.ID], req)
		plan.Counts[row.Action]++
		plan.Rows = append(plan.Rows, row)
	}
	return plan, nil
}

func (l *Library) mergeRow(w Work, e Episode, subs []Sub, req MergeRequest) PlanRow {
	p, q := pickSub(subs, req.Primary), pickSub(subs, req.Secondary)
	row := PlanRow{EpisodeID: e.ID, Code: epCode(w, e), Primary: brief(p), Secondary: brief(q)}
	needVideo := (p != nil && p.Kind == "embedded") || (q != nil && q.Kind == "embedded")
	switch {
	case req.SkipDone && e.Status == "done":
		row.Action, row.Note = "skip", "已有双语，跳过"
	case needVideo && e.Missing:
		row.Action, row.Note = "missing", "视频缺失，无法读取内封字幕"
	case p != nil && q != nil:
		row.Action, row.Note = "merge", "合并"
	case (p != nil || q != nil) && req.AIFill:
		row.Action, row.Note = "fill", "缺一边，用 AI 翻译补齐"
	default:
		row.Action = "missing"
		switch {
		case p == nil && q == nil:
			row.Note = "两边都缺"
		case p == nil:
			row.Note = "缺主字幕"
		default:
			row.Note = "缺副字幕"
		}
	}
	return row
}

func (l *Library) styleFor(format string) subtitle.Style {
	st := l.Settings().Style
	if format == "ass" || format == "srt" {
		st.Format = format
	}
	return st.Normalize()
}

func (l *Library) StartMerge(req MergeRequest) (job.Snapshot, error) {
	plan, err := l.MergePlan(req)
	if err != nil {
		return job.Snapshot{}, err
	}
	var eps []Episode
	for _, r := range plan.Rows {
		if r.Action == "merge" || r.Action == "fill" {
			e, _ := l.getEpisode(r.EpisodeID)
			eps = append(eps, e)
		}
	}
	if len(eps) == 0 {
		return job.Snapshot{}, fmt.Errorf("没有可以合并的剧集")
	}
	items, title := l.taskItems(eps)
	return l.jobs.StartTask("合并双语 · "+title, "merge", items, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		return l.mergeEpisode(ctx, eps[i], req, report)
	}, nil)
}

func (l *Library) mergeEpisode(ctx context.Context, e Episode, req MergeRequest, report job.Report) (job.TaskResult, error) {
	w, err := l.getWork(e.WorkID)
	if err != nil {
		return job.TaskResult{}, err
	}
	subs, _ := l.subsOf(e.ID)
	p, q := pickSub(subs, req.Primary), pickSub(subs, req.Secondary)
	if p == nil && q == nil {
		return job.TaskResult{}, fmt.Errorf("找不到可用字幕")
	}
	if (p == nil || q == nil) && !req.AIFill {
		return job.TaskResult{}, fmt.Errorf("缺少一边字幕")
	}
	var load []Sub
	for _, s := range []*Sub{p, q} {
		if s != nil {
			load = append(load, *s)
		}
	}
	report(0.02, "读取字幕")
	cues, err := l.loadCues(ctx, e, load, func(f float64) { report(0.02+f*0.3, "提取内封字幕") })
	if err != nil {
		return job.TaskResult{}, err
	}
	report(0.32, "字幕已就绪")
	var pc, qc []subtitle.Cue
	if p != nil {
		pc = cues[p.ID]
	}
	if q != nil {
		qc = cues[q.ID]
	}
	note := ""
	if pc == nil || qc == nil {
		srcCues, to := pc, req.Secondary.Lang
		if pc == nil {
			srcCues, to = qc, req.Primary.Lang
		}
		tr, err := l.translateCues(ctx, w, srcCues, to, func(done, total int) {
			report(0.35+0.6*float64(done)/float64(total), fmt.Sprintf("AI 补齐 %d/%d", done, total))
		})
		if err != nil {
			return job.TaskResult{}, err
		}
		if pc == nil {
			pc = tr
		} else {
			qc = tr
		}
		note = "（AI 补齐）"
	}
	lang, err := biLang(req.Primary.Lang, req.Secondary.Lang)
	if err != nil {
		return job.TaskResult{}, err
	}
	style := l.styleFor(req.Format)
	text, ext := cuesText(subtitle.MergeStyled(pc, qc, style), style)
	s, err := l.storeText(w, e, text, ext, lang, "merge", req.Beside)
	if err != nil && s.ID == 0 {
		return job.TaskResult{}, err
	}
	msg := "已合并" + note
	if err != nil {
		msg += "；" + err.Error()
	}
	return job.TaskResult{Output: s.LibPath, Message: msg}, nil
}

// ---- AI translate ----

type TranslateRequest struct {
	EpisodeIDs []int64 `json:"episodeIds"`
	From       string  `json:"from"`
	Rule       string  `json:"rule"`
	Mode       string  `json:"mode"`
	SkipDone   bool    `json:"skipDone"`
	Format     string  `json:"format"`
	Beside     bool    `json:"beside"`
}

type TranslatePlan struct {
	Rows    []PlanRow      `json:"rows"`
	Options []RuleOption   `json:"options"`
	Counts  map[string]int `json:"counts"`
	Cues    int            `json:"cues"`
	Tokens  int            `json:"tokens"`
	To      string         `json:"to"`
	ToLabel string         `json:"toLabel"`
	Ready   string         `json:"ready,omitempty"`
}

func (l *Library) targetFor(from string) string {
	if langFamily(from) == "zh" {
		return "en"
	}
	st := l.Settings()
	for _, c := range []string{st.PrimaryLang, st.SecondaryLang} {
		if c == "chs" || c == "cht" {
			return codeLang(c)
		}
	}
	return "zh"
}

func (l *Library) TranslatePlan(req TranslateRequest) (TranslatePlan, error) {
	if req.From == "" {
		req.From = "en"
	}
	eps, subs, w, err := l.loadScope(req.EpisodeIDs)
	if err != nil {
		return TranslatePlan{}, err
	}
	to := l.targetFor(req.From)
	plan := TranslatePlan{Options: ruleOptions(subs, req.From), Counts: map[string]int{}, To: to, ToLabel: LangLabel(to)}
	if err := l.Settings().AI.ready(); err != nil {
		plan.Ready = err.Error()
	}
	for _, e := range eps {
		src := pickSub(subs[e.ID], Slot{Lang: req.From, Rule: req.Rule})
		row := PlanRow{EpisodeID: e.ID, Code: epCode(w, e), Primary: brief(src)}
		switch {
		case req.SkipDone && e.Status == "done":
			row.Action, row.Note = "skip", "已有双语，跳过"
		case src == nil:
			row.Action, row.Note = "missing", "没有"+LangLabel(req.From)+"字幕"
		case src.Kind == "embedded" && e.Missing:
			row.Action, row.Note = "missing", "视频缺失，无法读取内封字幕"
		default:
			row.Action, row.Note = "translate", "翻译为"+LangLabel(to)
			n := src.Cues
			if n == 0 {
				n = 700
			}
			plan.Cues += n
		}
		plan.Counts[row.Action]++
		plan.Rows = append(plan.Rows, row)
	}
	plan.Tokens = plan.Cues * 60
	return plan, nil
}

func (l *Library) StartTranslate(req TranslateRequest) (job.Snapshot, error) {
	plan, err := l.TranslatePlan(req)
	if err != nil {
		return job.Snapshot{}, err
	}
	if plan.Ready != "" {
		return job.Snapshot{}, fmt.Errorf("%s", plan.Ready)
	}
	if req.From == "" {
		req.From = "en"
	}
	var eps []Episode
	for _, r := range plan.Rows {
		if r.Action == "translate" {
			e, _ := l.getEpisode(r.EpisodeID)
			eps = append(eps, e)
		}
	}
	if len(eps) == 0 {
		return job.Snapshot{}, fmt.Errorf("没有可以翻译的剧集")
	}
	items, title := l.taskItems(eps)
	return l.jobs.StartTask("AI 翻译 · "+title, "translate", items, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		return l.translateEpisode(ctx, eps[i], req.From, req.Rule, req.Mode, req.Format, req.Beside, report)
	}, nil)
}

func (l *Library) translateEpisode(ctx context.Context, e Episode, from, rule, mode, format string, beside bool, report job.Report) (job.TaskResult, error) {
	subs, _ := l.subsOf(e.ID)
	src := pickSub(subs, Slot{Lang: from, Rule: rule})
	if src == nil {
		return job.TaskResult{}, fmt.Errorf("没有可翻译的%s字幕", LangLabel(from))
	}
	return l.translateTo(ctx, e, *src, l.targetFor(src.Lang), mode, format, beside, report)
}

// translateTo translates src into the language to; mode "only" stores just the translation, otherwise a bilingual file.
func (l *Library) translateTo(ctx context.Context, e Episode, src Sub, to, mode, format string, beside bool, report job.Report) (job.TaskResult, error) {
	w, err := l.getWork(e.WorkID)
	if err != nil {
		return job.TaskResult{}, err
	}
	report(0.01, "读取字幕")
	job.Logf(ctx, job.LogInfo, "翻译来源：%s", brief(&src).Label)
	cues, err := l.loadCues(ctx, e, []Sub{src}, func(f float64) { report(f*0.2, "提取内封字幕") })
	if err != nil {
		return job.TaskResult{}, err
	}
	orig := cues[src.ID]
	report(0.2, fmt.Sprintf("字幕已就绪，%d 条", len(orig)))
	tr, err := l.translateCues(ctx, w, orig, to, func(done, total int) {
		report(0.2+0.78*float64(done)/float64(total), fmt.Sprintf("AI 翻译 %d/%d", done, total))
	})
	if err != nil {
		return job.TaskResult{}, err
	}
	style := l.styleFor(format)
	var text, ext, lang string
	if mode == "only" {
		text, ext = cuesText(subtitle.StyleSingle(tr), style)
		lang = to
	} else {
		lang, err = biLang(src.Lang, to)
		if err != nil {
			return job.TaskResult{}, err
		}
		primary, secondary := orig, tr
		if langFamily(codeLang(l.Settings().PrimaryLang)) == langFamily(to) {
			primary, secondary = tr, orig
		}
		text, ext = cuesText(subtitle.MergeStyled(primary, secondary, style), style)
	}
	report(0.98, "正在写入字幕")
	job.Logf(ctx, job.LogInfo, "翻译完成，正在写入字幕")
	s, err := l.storeText(w, e, text, ext, lang, "ai", beside)
	if err != nil && s.ID == 0 {
		return job.TaskResult{}, err
	}
	msg := "翻译完成"
	if err != nil {
		msg += "；" + err.Error()
	}
	return job.TaskResult{Output: s.LibPath, Message: msg}, nil
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// translateCues translates cue texts keeping their timings.
func (l *Library) translateCues(ctx context.Context, w Work, cues []subtitle.Cue, to string, progress func(done, total int)) ([]subtitle.Cue, error) {
	cfg := l.Settings().AI
	if err := cfg.ready(); err != nil {
		return nil, err
	}
	lines := make([]string, len(cues))
	for i, c := range cues {
		lines[i] = strings.Join(strings.Fields(strings.ReplaceAll(c.Text, "\n", " ")), " ")
	}
	gloss := l.glossaryPairs(w.ID)
	if len(gloss) == 0 && cfg.AutoGlossary {
		job.Logf(ctx, job.LogInfo, "开始生成术语表，共 %d 条字幕", len(lines))
		if progress != nil {
			progress(0, len(lines))
		}
		items, err := autoGlossary(ctx, cfg, lines, to)
		if err != nil {
			job.Logf(ctx, job.LogWarn, "术语表生成失败，继续翻译：%v", err)
		} else if len(items) > 0 {
			var save []GlossaryItem
			for _, g := range items {
				save = append(save, GlossaryItem{Src: g[0], Dst: g[1]})
			}
			_ = l.SaveGlossary(w.ID, save)
			gloss = items
			job.Logf(ctx, job.LogInfo, "术语表已生成，%d 条", len(items))
		} else {
			job.Logf(ctx, job.LogInfo, "术语表为空，继续翻译")
		}
	} else if len(gloss) > 0 {
		job.Logf(ctx, job.LogInfo, "使用已有术语表，%d 条", len(gloss))
	}
	job.Logf(ctx, job.LogInfo, "开始翻译 %d 条，目标 %s，每批 %d 条，并发 %d，超时 %d 秒", len(lines), LangLabel(to), cfg.BatchSize, cfg.Concurrency, int(cfg.RequestTimeout().Seconds()))
	if to == "en" {
		for i, g := range gloss {
			if !hasHan(g[0]) && hasHan(g[1]) {
				gloss[i] = [2]string{g[1], g[0]}
			}
		}
	}
	t := &translator{lib: l, cfg: cfg, to: to, glossary: gloss}
	res, err := t.translate(ctx, lines, progress)
	if err != nil {
		return nil, err
	}
	out := make([]subtitle.Cue, len(cues))
	for i, c := range cues {
		text := res[i]
		if text == "" {
			text = lines[i]
		}
		out[i] = subtitle.Cue{StartMs: c.StartMs, EndMs: c.EndMs, Text: text}
	}
	return out, nil
}
