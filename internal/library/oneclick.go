package library

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dualsub/internal/job"
	"dualsub/internal/online"
)

// ---- one click ----
//
// 一键双语按设置里的主字幕 + 副字幕语言工作：已有该组合的双语就跳过；两边单语都在就合并；
// 否则在线找字幕包（先按剧名搜整季，再按视频文件逐集搜），包里没有现成双语时用两份单语合并，
// 只有一边时可以用 AI 翻译补齐。

type OneClickRequest struct {
	EpisodeIDs []int64 `json:"episodeIds"`
	Merge      bool    `json:"merge"`
	Online     bool    `json:"online"`
	AI         bool    `json:"ai"`
	Format     string  `json:"format"`
	Beside     bool    `json:"beside"`
}

type OnlinePick struct {
	Provider string `json:"provider"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Season   int    `json:"season"`
	Lang     string `json:"lang"`
	More     int    `json:"more"`
}

type OneClickPlan struct {
	Rows     []PlanRow      `json:"rows"`
	Counts   map[string]int `json:"counts"`
	Online   []OnlinePick   `json:"online"`
	Pair     string         `json:"pair"`
	Warnings []string       `json:"warnings,omitempty"`
	AIReady  string         `json:"aiReady,omitempty"`
}

// maxPackCands is how many search results per season (or episode) one click is willing to download.
const maxPackCands = 3

func (l *Library) defaultSlots() (Slot, Slot) {
	st := l.Settings()
	return Slot{Lang: codeLang(st.PrimaryLang), Rule: "auto"}, Slot{Lang: codeLang(st.SecondaryLang), Rule: "auto"}
}

// pairSource picks the single-language subtitle to translate from and the language to translate into.
// English is preferred as the source since it is usually the original.
func pairSource(subs []Sub, ps, ss Slot) (*Sub, string) {
	first, second := ps, ss
	if langFamily(ss.Lang) == "en" {
		first, second = ss, ps
	}
	if s := pickSub(subs, first); s != nil {
		return s, second.Lang
	}
	if s := pickSub(subs, second); s != nil {
		return s, first.Lang
	}
	return nil, ""
}

func hasPairBi(subs []Sub, ps, ss Slot) bool {
	for _, s := range subs {
		if !s.Bitmap && sameBiPair(s.Lang, ps.Lang, ss.Lang) {
			return true
		}
	}
	return false
}

// candMentions reports whether a search result says it contains the library language lang.
func candMentions(c online.Candidate, lang string) bool {
	field := strings.ToLower(strings.TrimSpace(c.Language))
	text := strings.ToLower(c.Language + " " + c.Title + " " + c.Release)
	switch langFamily(lang) {
	case "zh":
		return containsAny(text, "中", "简", "繁", "chs", "cht", "chinese", "zh", "chi")
	case "en":
		return field == "en" || containsAny(text, "英", "eng", "english")
	}
	info, ok := commonLang(langFamily(lang))
	if !ok {
		return false
	}
	return field == info.Lib || info.NameMentions(text)
}

// candPairScore ranks a search result for the pair (a, b): 3 = bilingual pair, 2 = bilingual of unknown pair,
// 1 = has one side (or language unknown), 0 = other languages only.
func candPairScore(c online.Candidate, a, b string) int {
	text := strings.ToLower(c.Language + " " + c.Title + " " + c.Release)
	ma, mb := candMentions(c, a), candMentions(c, b)
	bi := c.Bilingual || containsAny(text, "双语", "雙語", "bilingual")
	fa, fb := langFamily(a), langFamily(b)
	zhEn := (fa == "zh" && fb == "en") || (fa == "en" && fb == "zh")
	switch {
	case ma && mb:
		return 3
	case bi && zhEn:
		return 3
	case bi:
		return 2
	case ma || mb:
		return 1
	case strings.TrimSpace(c.Language) == "":
		return 1
	}
	return 0
}

func candLangNote(c online.Candidate, a, b string) string {
	if candPairScore(c, a, b) == 3 {
		return "双语"
	}
	return strings.TrimSpace(c.Language)
}

// titleVariants returns the title plus its Chinese and non-Chinese halves for names like "怪奇物语 Stranger Things".
func titleVariants(title string) []string {
	title = strings.TrimSpace(title)
	out := []string{title}
	var han, other []string
	for _, tok := range strings.Fields(title) {
		if hasHan(tok) {
			han = append(han, tok)
		} else {
			other = append(other, tok)
		}
	}
	if len(han) > 0 && len(other) > 0 {
		if h := strings.Join(han, " "); len([]rune(h)) >= 2 {
			out = append(out, h)
		}
		if o := strings.Join(other, " "); len(strings.TrimSpace(normWords(o))) >= 3 {
			out = append(out, o)
		}
	}
	return out
}

// titleMatches reports whether text mentions the title (or one of its halves) as whole words;
// Chinese titles match as a substring since they are not separated by spaces.
func titleMatches(text, title string) bool {
	nt := normWords(text)
	compact := strings.ReplaceAll(nt, " ", "")
	for _, v := range titleVariants(title) {
		t := strings.TrimSpace(normWords(v))
		if t == "" {
			continue
		}
		if hasHan(t) {
			if strings.Contains(compact, strings.ReplaceAll(t, " ", "")) {
				return true
			}
			continue
		}
		if strings.Contains(nt, " "+t+" ") {
			return true
		}
	}
	return false
}

// searchVideo searches online subtitles for one video file, like the single-video search on the classic page:
// file hash (OpenSubtitles), Shooter and a file-name query.
func (l *Library) searchVideo(ctx context.Context, path string) (online.SearchResult, error) {
	langs := l.searchLanguages()
	key := langs + "|video|" + path
	l.searchMu.Lock()
	if c, ok := l.searchCache[key]; ok && time.Since(c.at) < 15*time.Minute {
		l.searchMu.Unlock()
		return c.res, nil
	}
	l.searchMu.Unlock()
	res, err := online.Search(ctx, l.onlineCfg(), online.Query{VideoPath: path, FileName: filepath.Base(path), Languages: langs})
	if err == nil && len(res.Items) > 0 {
		l.searchMu.Lock()
		if l.searchCache == nil {
			l.searchCache = map[string]cachedSearch{}
		}
		l.searchCache[key] = cachedSearch{res: res, at: time.Now()}
		l.searchMu.Unlock()
	}
	return res, err
}

// rankCands keeps results that may contain the pair, best first, at most maxPackCands.
func rankCands(pool []online.Candidate, a, b string) []online.Candidate {
	var keep []online.Candidate
	for _, c := range pool {
		if c.HashMatch || candPairScore(c, a, b) > 0 {
			keep = append(keep, c)
		}
	}
	sort.SliceStable(keep, func(i, j int) bool {
		si, sj := candPairScore(keep[i], a, b), candPairScore(keep[j], a, b)
		if si != sj {
			return si > sj
		}
		if keep[i].HashMatch != keep[j].HashMatch {
			return keep[i].HashMatch
		}
		return keep[i].Score > keep[j].Score
	})
	if len(keep) > maxPackCands {
		keep = keep[:maxPackCands]
	}
	return keep
}

// findPackCands searches the season by title (full title, then its Chinese / other halves) and, if that finds no
// bilingual pack, by the sample episode's video file. byVideo reports whether the file search found anything.
func (l *Library) findPackCands(ctx context.Context, w Work, season int, sample Episode, a, b string) (list []online.Candidate, byVideo bool, warns []string) {
	tv := w.Type == "tv"
	seen := map[string]bool{}
	var pool []online.Candidate
	add := func(items []online.Candidate, fromVideo bool) {
		for _, c := range items {
			k := c.Provider + "\x00" + c.ID
			if seen[k] {
				continue
			}
			text := c.Title + " " + c.Release
			if !c.HashMatch && !fromVideo && !titleMatches(text, w.Title) {
				continue
			}
			if tv && !seasonMatches(text, season) {
				continue
			}
			seen[k] = true
			pool = append(pool, c)
			if fromVideo {
				byVideo = true
			}
		}
	}
	good := func() bool {
		for _, c := range pool {
			if candPairScore(c, a, b) == 3 {
				return true
			}
		}
		return false
	}
	for _, t := range titleVariants(w.Title) {
		q := t
		if tv {
			q = fmt.Sprintf("%s S%02d", t, season)
		} else if w.Year > 0 {
			q = fmt.Sprintf("%s %d", t, w.Year)
		}
		res, err := l.SearchOnline(ctx, q)
		if err != nil {
			warns = append(warns, "在线搜索「"+q+"」失败："+err.Error())
			continue
		}
		add(res.Items, false)
		if good() {
			break
		}
	}
	if !good() && sample.VideoPath != "" && !sample.Missing {
		res, err := l.searchVideo(ctx, sample.VideoPath)
		if err != nil {
			warns = append(warns, "按视频文件搜索失败："+err.Error())
		} else {
			add(res.Items, true)
		}
	}
	return rankCands(pool, a, b), byVideo, warns
}

func (l *Library) OneClickPlan(ctx context.Context, req OneClickRequest) (OneClickPlan, map[int][]online.Candidate, error) {
	eps, subs, w, err := l.loadScope(req.EpisodeIDs)
	if err != nil {
		return OneClickPlan{}, nil, err
	}
	ps, ss := l.defaultSlots()
	pairLang, err := biLang(ps.Lang, ss.Lang)
	if err != nil {
		return OneClickPlan{}, nil, fmt.Errorf("设置里的主字幕 / 副字幕语言有误：%v", err)
	}
	plan := OneClickPlan{Counts: map[string]int{}, Pair: LangLabel(pairLang)}
	if err := l.Settings().AI.ready(); err != nil && req.AI {
		plan.AIReady = err.Error()
	}
	cands := map[int][]online.Candidate{}
	samples := map[int]Episode{}
	var seasons []int
	rows := make([]PlanRow, len(eps))
	for i, e := range eps {
		row := PlanRow{EpisodeID: e.ID, Code: epCode(w, e)}
		p, q := pickSub(subs[e.ID], ps), pickSub(subs[e.ID], ss)
		embeddedNeeded := (p != nil && p.Kind == "embedded") || (q != nil && q.Kind == "embedded")
		switch {
		case hasPairBi(subs[e.ID], ps, ss):
			row.Action, row.Note = "skip", "已有"+plan.Pair
		case req.Merge && p != nil && q != nil && !(embeddedNeeded && e.Missing):
			row.Action, row.Note = "merge", "合并 "+brief(p).Label+" + "+brief(q).Label
			row.Primary, row.Secondary = brief(p), brief(q)
		case req.Online && !e.Missing:
			row.Action = "online"
			if _, ok := samples[e.Season]; !ok {
				samples[e.Season] = e
				seasons = append(seasons, e.Season)
			}
		default:
			l.aiRow(&row, e, subs[e.ID], req, plan.AIReady)
		}
		rows[i] = row
	}
	sort.Ints(seasons)
	perEp := map[int]bool{}
	for _, season := range seasons {
		list, byVideo, warns := l.findPackCands(ctx, w, season, samples[season], ps.Lang, ss.Lang)
		plan.Warnings = append(plan.Warnings, warns...)
		perEp[season] = byVideo
		if len(list) == 0 {
			if !byVideo {
				label := w.Title
				if w.Type == "tv" {
					label = fmt.Sprintf("%s 第 %d 季", w.Title, season)
				}
				plan.Warnings = append(plan.Warnings, "「"+label+"」在线没有搜到"+plan.Pair+"相关的字幕")
			}
			continue
		}
		cands[season] = list
		c := list[0]
		plan.Online = append(plan.Online, OnlinePick{Provider: c.Provider, ID: c.ID, Title: candName(c), Season: season, Lang: candLangNote(c, ps.Lang, ss.Lang), More: len(list) - 1})
	}
	for i := range rows {
		if rows[i].Action != "online" {
			continue
		}
		e := eps[i]
		switch {
		case len(cands[e.Season]) > 0:
			rows[i].Note = "下载字幕包：" + candName(cands[e.Season][0])
		case perEp[e.Season] && e.VideoPath != "":
			rows[i].Note = "按视频文件搜索在线字幕"
		default:
			l.aiRow(&rows[i], e, subs[e.ID], req, plan.AIReady)
			continue
		}
		if req.AI && plan.AIReady == "" {
			rows[i].Note += "（缺一边时 AI 翻译补齐）"
		}
	}
	for _, r := range rows {
		plan.Counts[r.Action]++
	}
	plan.Rows = rows
	return plan, cands, nil
}

func (l *Library) aiRow(row *PlanRow, e Episode, subs []Sub, req OneClickRequest, aiReady string) {
	ps, ss := l.defaultSlots()
	src, to := pairSource(subs, ps, ss)
	switch {
	case !req.AI:
		row.Action, row.Note = "none", "没有可用来源"
	case src == nil:
		row.Action, row.Note = "none", "没有"+LangLabel(ps.Lang)+"或"+LangLabel(ss.Lang)+"字幕可翻译"
	case src.Kind == "embedded" && e.Missing:
		row.Action, row.Note = "none", "视频缺失"
	case aiReady != "":
		row.Action, row.Note = "none", "AI 未配置"
	default:
		row.Action, row.Note = "ai", "AI 翻译 "+brief(src).Label+" → "+LangLabel(to)
		row.Primary = brief(src)
	}
}

func (l *Library) StartOneClick(ctx context.Context, req OneClickRequest) (job.Snapshot, error) {
	plan, cands, err := l.OneClickPlan(ctx, req)
	if err != nil {
		return job.Snapshot{}, err
	}
	var eps []Episode
	var actions []string
	var onlineIDs []int64
	for _, r := range plan.Rows {
		if r.Action == "merge" || r.Action == "online" || r.Action == "ai" {
			e, _ := l.getEpisode(r.EpisodeID)
			eps = append(eps, e)
			actions = append(actions, r.Action)
			if r.Action == "online" {
				onlineIDs = append(onlineIDs, e.ID)
			}
		}
	}
	if len(eps) == 0 {
		return job.Snapshot{}, fmt.Errorf("没有需要处理的剧集")
	}
	ps, ss := l.defaultSlots()
	packs := map[string]*Pack{}
	packErr := map[string]error{}
	getPack := func(ctx context.Context, c online.Candidate) (*Pack, error) {
		k := packCacheKey(c.Provider, c.ID)
		if p, ok := packs[k]; ok || packErr[k] != nil {
			return p, packErr[k]
		}
		p, err := l.fetchOrLoadPack(ctx, c)
		if err == nil {
			l.putPack(p)
		}
		packs[k], packErr[k] = p, err
		return p, err
	}
	items, title := l.taskItems(eps)
	return l.jobs.StartTask("一键双语 · "+title, "oneclick", items, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		e, _ := l.getEpisode(eps[i].ID)
		switch actions[i] {
		case "merge":
			return l.mergeEpisode(ctx, e, MergeRequest{Primary: ps, Secondary: ss, Format: req.Format, Beside: req.Beside}, report)
		case "online":
			res, done, err := l.oneClickOnline(ctx, e, cands[e.Season], onlineIDs, ps, ss, req, getPack, report)
			if done || err != nil {
				return res, err
			}
			if req.AI {
				subs, _ := l.subsOf(e.ID)
				if src, to := pairSource(subs, ps, ss); src != nil {
					return l.translateTo(ctx, e, *src, to, "bi", req.Format, req.Beside, report)
				}
			}
			if res.Message != "" {
				return job.TaskResult{}, fmt.Errorf("%s，未能凑齐%s", res.Message, plan.Pair)
			}
			return job.TaskResult{}, fmt.Errorf("在线没有找到这一集的%s字幕", plan.Pair)
		case "ai":
			subs, _ := l.subsOf(e.ID)
			src, to := pairSource(subs, ps, ss)
			if src == nil {
				return job.TaskResult{}, fmt.Errorf("没有可翻译的字幕")
			}
			return l.translateTo(ctx, e, *src, to, "bi", req.Format, req.Beside, report)
		}
		return job.TaskResult{Skipped: true}, nil
	}, nil)
}

// oneClickOnline tries the season packs, then a search by this episode's video file. done is false when no
// bilingual subtitle could be made; res.Message then says which single language (if any) was stored.
func (l *Library) oneClickOnline(ctx context.Context, e Episode, season []online.Candidate, scope []int64, ps, ss Slot, req OneClickRequest,
	getPack func(context.Context, online.Candidate) (*Pack, error), report job.Report) (job.TaskResult, bool, error) {
	var partial job.TaskResult
	try := func(list []online.Candidate, scope []int64) (job.TaskResult, bool, error) {
		for _, c := range list {
			if ctx.Err() != nil {
				return job.TaskResult{}, false, ctx.Err()
			}
			report(0.05, "获取字幕包："+candName(c))
			p, err := getPack(ctx, c)
			if err != nil {
				continue
			}
			res, done, err := l.applyPackPair(ctx, p, e, scope, ps, ss, req, report)
			if done || err != nil {
				return res, done, err
			}
			if res.Message != "" {
				partial = res
			}
		}
		return job.TaskResult{}, false, nil
	}
	if res, done, err := try(season, scope); done || err != nil {
		return res, done, err
	}
	if e.VideoPath != "" && !e.Missing {
		report(0.1, "按视频文件搜索")
		if sr, err := l.searchVideo(ctx, e.VideoPath); err == nil {
			var pool []online.Candidate
			for _, c := range sr.Items {
				if e.Season > 0 && !c.HashMatch && !seasonMatches(c.Title+" "+c.Release, e.Season) {
					continue
				}
				pool = append(pool, c)
			}
			if res, done, err := try(rankCands(pool, ps.Lang, ss.Lang), []int64{e.ID}); done || err != nil {
				return res, done, err
			}
		}
	}
	return partial, false, nil
}

// applyPackPair stores the pack's bilingual file for the pair; failing that it stores the missing single languages
// and merges them once both sides exist.
func (l *Library) applyPackPair(ctx context.Context, p *Pack, e Episode, scope []int64, ps, ss Slot, req OneClickRequest, report job.Report) (job.TaskResult, bool, error) {
	view, err := l.packView(p, scope)
	if err != nil {
		return job.TaskResult{}, false, err
	}
	fileFor := func(v PackVersion) (online.FileChoice, bool) {
		for _, m := range v.Mapping {
			if m.EpisodeID != e.ID || m.File == "" {
				continue
			}
			for _, f := range p.Files {
				if f.Name == m.File {
					return f, true
				}
			}
		}
		return online.FileChoice{}, false
	}
	type side struct {
		file online.FileChoice
		lang string
	}
	var pSide, sSide *side
	for _, v := range view.Versions {
		f, ok := fileFor(v)
		if !ok {
			continue
		}
		if sameBiPair(v.Lang, ps.Lang, ss.Lang) {
			res, err := l.storePackFile(e, f, v.Lang, p.Origin, req.Beside)
			return res, err == nil, err
		}
		if pSide == nil && langScore(v.Lang, ps.Lang) >= 0 {
			pSide = &side{f, v.Lang}
		}
		if sSide == nil && langScore(v.Lang, ss.Lang) >= 0 {
			sSide = &side{f, v.Lang}
		}
	}
	subs, _ := l.subsOf(e.ID)
	havePS, haveSS := pickSub(subs, ps) != nil, pickSub(subs, ss) != nil
	var stored []string
	for _, x := range []struct {
		s    *side
		have *bool
	}{{pSide, &havePS}, {sSide, &haveSS}} {
		if x.s == nil || *x.have {
			continue
		}
		if _, err := l.storePackFile(e, x.s.file, x.s.lang, p.Origin, false); err != nil {
			return job.TaskResult{}, false, err
		}
		*x.have = true
		stored = append(stored, LangLabel(x.s.lang))
	}
	if len(stored) == 0 {
		return job.TaskResult{}, false, nil
	}
	if havePS && haveSS {
		res, err := l.mergeEpisode(ctx, e, MergeRequest{Primary: ps, Secondary: ss, Format: req.Format, Beside: req.Beside}, report)
		if err == nil {
			res.Message = "下载" + strings.Join(stored, "、") + "并" + res.Message
		}
		return res, err == nil, err
	}
	return job.TaskResult{Message: "只找到" + strings.Join(stored, "、") + "字幕，已入库"}, false, nil
}

// seasonMatches reports whether text is about the season (text without any season marker matches every season).
func seasonMatches(text string, season int) bool {
	if season <= 0 {
		return true
	}
	found := false
	for _, m := range seasonTokenRe.FindAllStringSubmatch(text, -1) {
		found = true
		lo, hi := atoiSafe(m[1]), atoiSafe(m[2])
		if m[3] != "" {
			lo = seasonNum(m[3])
		}
		if hi < lo {
			hi = lo
		}
		if season >= lo && season <= hi {
			return true
		}
	}
	return !found
}
