package library

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"dualsub/internal/job"
	"dualsub/internal/media"
	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

// ---- single subtitle operations ----

func (l *Library) PutBeside(id int64) (Sub, error) {
	s, err := l.getSub(id)
	if err != nil {
		return s, err
	}
	if s.Kind != "file" || s.LibPath == "" {
		return s, fmt.Errorf("只有字幕库里的文件字幕可以放到视频旁")
	}
	ep, err := l.getEpisode(s.EpisodeID)
	if err != nil {
		return s, err
	}
	if ep.Missing || ep.VideoPath == "" {
		return s, fmt.Errorf("视频缺失，无法放到视频旁")
	}
	ext := strings.ToLower(filepath.Ext(s.LibPath))
	target := l.besidePathFor(ep, s.Lang, ext)
	if s.Origin == "fx" {
		slug, _ := parseFxPath(s.LibPath)
		target = l.besideFxPathFor(ep, s.Lang, slug, ext)
	}
	if s.BesidePath == target && fileExists(target) {
		// Already ours: refresh the content in case the library file was regenerated.
		if err := copyDecoded(s.LibPath, target); err != nil {
			return s, err
		}
		return s, nil
	}
	if s.Origin == "fx" && l.Settings().FxConflict != "overwrite" {
		// Effect subtitles never replace an older effect file: this one gets the next free number.
		if s.BesidePath != "" && fileExists(s.BesidePath) {
			if err := copyDecoded(s.LibPath, s.BesidePath); err != nil {
				return s, err
			}
			return s, nil
		}
		target = l.freeBesidePath(target, s.ID)
		if err := copyDecoded(s.LibPath, target); err != nil {
			return s, err
		}
		s.BesidePath = target
		if err := l.setBeside(s.ID, target); err != nil {
			return s, err
		}
		return s, nil
	}
	occupants, _ := l.subsWhere("beside_path=? AND id<>?", target, s.ID)
	// A record without a library copy owns the only copy of that file; treat it like a foreign file.
	onlyCopy := false
	for _, o := range occupants {
		if o.LibPath == "" {
			onlyCopy = true
		}
	}
	if len(occupants) > 0 && !onlyCopy {
		for _, o := range occupants {
			_ = l.setBeside(o.ID, "")
		}
	} else if onlyCopy || fileExists(target) {
		switch l.Settings().Conflict {
		case "skip":
			return s, fmt.Errorf("视频旁已有同名文件 %s，按设置跳过", filepath.Base(target))
		case "rename":
			target = l.freeBesidePath(target, s.ID)
		default:
			for _, o := range occupants {
				if o.LibPath == "" {
					_, _ = l.db.Exec("DELETE FROM subtitles WHERE id=?", o.ID)
				} else {
					_ = l.setBeside(o.ID, "")
				}
			}
		}
	}
	if err := copyDecoded(s.LibPath, target); err != nil {
		return s, err
	}
	if s.BesidePath != "" && s.BesidePath != target {
		_ = os.Remove(s.BesidePath)
	}
	s.BesidePath = target
	if err := l.setBeside(s.ID, target); err != nil {
		return s, err
	}
	return s, nil
}

// freeBesidePath returns p, or p with the next free number when a file or another subtitle record already uses it.
func (l *Library) freeBesidePath(p string, selfID int64) string {
	taken := func(c string) bool {
		if fileExists(c) {
			return true
		}
		others, _ := l.subsWhere("beside_path=? AND id<>?", c, selfID)
		return len(others) > 0
	}
	if !taken(p) {
		return p
	}
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		if c := fmt.Sprintf("%s.%d%s", stem, i, ext); !taken(c) {
			return c
		}
	}
}

// freeLibPath returns p, or p with the next free number when a file or subtitle record already uses it.
func (l *Library) freeLibPath(p string) string {
	taken := func(c string) bool {
		if fileExists(c) {
			return true
		}
		rows, _ := l.subsWhere("lib_path=? LIMIT 1", c)
		return len(rows) > 0
	}
	if !taken(p) {
		return p
	}
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		if c := fmt.Sprintf("%s.%d%s", stem, i, ext); !taken(c) {
			return c
		}
	}
}

func uniquePath(p string) string {
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s.%d%s", stem, i, ext)
		if !fileExists(c) {
			return c
		}
	}
}

func (l *Library) RemoveBeside(id int64) error {
	s, err := l.getSub(id)
	if err != nil {
		return err
	}
	if s.BesidePath == "" {
		return nil
	}
	if s.LibPath == "" {
		return fmt.Errorf("这份字幕只存在于视频旁，移除后会丢失")
	}
	if err := os.Remove(s.BesidePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return l.setBeside(s.ID, "")
}

// DeleteSub removes a file subtitle. scope is "all" (library and beside, default), "lib" (keep the file beside the
// video) or "beside" (keep the library file). A scope that would leave nothing behind deletes the whole record.
func (l *Library) DeleteSub(id int64, scope string) error {
	s, err := l.getSub(id)
	if err != nil {
		return err
	}
	if s.Kind != "file" {
		return fmt.Errorf("内封字幕无法删除")
	}
	switch scope {
	case "beside":
		if s.BesidePath == "" {
			return fmt.Errorf("这份字幕没有放到视频旁")
		}
		if s.LibPath != "" {
			return l.RemoveBeside(id)
		}
	case "lib":
		if s.LibPath == "" {
			return fmt.Errorf("这份字幕不在字幕库里")
		}
		if s.BesidePath != "" {
			_ = os.Remove(s.LibPath)
			removeEmptyDirs(filepath.Dir(s.LibPath), l.libRootOf(s.LibPath))
			if _, err := l.db.Exec("UPDATE subtitles SET lib_path='' WHERE id=?", id); err != nil {
				return err
			}
			l.refreshStatus(s.EpisodeID)
			return nil
		}
	case "", "all":
	default:
		return fmt.Errorf("未知的删除范围：%s", scope)
	}
	if err := l.deleteSubRecord(s); err != nil {
		return err
	}
	l.cleanupOrphans()
	return nil
}

func (l *Library) deleteSubRecord(s Sub) error {
	l.removeSubFiles(s)
	if _, err := l.db.Exec("DELETE FROM subtitles WHERE id=?", s.ID); err != nil {
		return err
	}
	l.refreshStatus(s.EpisodeID)
	return nil
}

// deleteSubScoped applies one delete scope without the orphan cleanup, for bulk deletes.
// It reports false when the subtitle has nothing in that scope.
func (l *Library) deleteSubScoped(s Sub, scope string) (bool, error) {
	switch scope {
	case "beside":
		if s.BesidePath == "" {
			return false, nil
		}
		if s.LibPath != "" {
			return true, l.RemoveBeside(s.ID)
		}
	case "lib":
		if s.LibPath == "" {
			return false, nil
		}
		if s.BesidePath != "" {
			_ = os.Remove(s.LibPath)
			removeEmptyDirs(filepath.Dir(s.LibPath), l.libRootOf(s.LibPath))
			if _, err := l.db.Exec("UPDATE subtitles SET lib_path='' WHERE id=?", s.ID); err != nil {
				return true, err
			}
			l.refreshStatus(s.EpisodeID)
			return true, nil
		}
	case "", "all":
	default:
		return false, fmt.Errorf("未知的删除范围：%s", scope)
	}
	return true, l.deleteSubRecord(s)
}

func (l *Library) removeSubFiles(s Sub) {
	if s.LibPath != "" {
		_ = os.Remove(s.LibPath)
		removeEmptyDirs(filepath.Dir(s.LibPath), l.libRootOf(s.LibPath))
	}
	if s.BesidePath != "" {
		_ = os.Remove(s.BesidePath)
	}
}

func removeEmptyDirs(dir, stop string) {
	for dir != stop && strings.HasPrefix(dir, stop) {
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// DeleteEpisodeSubs removes file subtitles of the episodes. scope: "all" (default), "lib" or "beside".
func (l *Library) DeleteEpisodeSubs(ids []int64, scope string) (int, error) {
	eps, err := l.episodesByIDs(ids)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range eps {
		subs, _ := l.subsWhere("episode_id=? AND kind='file'", e.ID)
		for _, s := range subs {
			done, err := l.deleteSubScoped(s, scope)
			if err != nil {
				return n, err
			}
			if done {
				n++
			}
		}
		l.refreshStatus(e.ID)
	}
	l.cleanupOrphans()
	return n, nil
}

func (l *Library) SubText(id int64) (string, string, error) {
	s, err := l.getSub(id)
	if err != nil {
		return "", "", err
	}
	p := s.LibPath
	if p == "" {
		p = s.BesidePath
	}
	if p == "" {
		return "", "", fmt.Errorf("内封字幕需要先提取到字幕库")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", "", err
	}
	return filepath.Base(p), string(raw), nil
}

type SubRender struct {
	Name     string             `json:"name"`
	Doc      subtitle.RenderDoc `json:"doc"`
	Stamp    int64              `json:"stamp"`
	Accurate AccuratePreview    `json:"accurate"`
}

type renderTarget struct {
	path  string
	video string
	stamp int64
}

func subFilePath(s Sub) (string, error) {
	if s.Bitmap {
		return "", fmt.Errorf("图形字幕无法预览渲染效果")
	}
	p := s.LibPath
	if p == "" {
		p = s.BesidePath
	}
	if p == "" {
		return "", fmt.Errorf("内封字幕需要先提取到字幕库")
	}
	return p, nil
}

func fileStamp(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.ModTime().UnixMilli()
}

func (l *Library) videoForEpisode(epID int64) string {
	ep, err := l.getEpisode(epID)
	if err != nil || ep.Missing || ep.VideoPath == "" {
		return ""
	}
	st, err := os.Stat(ep.VideoPath)
	if err != nil || st.IsDir() {
		return ""
	}
	return ep.VideoPath
}

func (l *Library) targetFromSub(s Sub) (renderTarget, error) {
	p, err := subFilePath(s)
	if err != nil {
		return renderTarget{}, err
	}
	video := l.videoForEpisode(s.EpisodeID)
	stamp := fileStamp(p)
	if video != "" {
		if vs := fileStamp(video); vs > stamp {
			stamp = vs
		}
	}
	return renderTarget{path: p, video: video, stamp: stamp}, nil
}

func (l *Library) subByFile(path string) (Sub, bool) {
	rows, _ := l.subsWhere("lib_path=? OR beside_path=? ORDER BY id DESC LIMIT 1", path, path)
	if len(rows) == 0 {
		return Sub{}, false
	}
	return rows[0], true
}

// resolveRender finds a previewable subtitle from a library id or a task output path.
func (l *Library) resolveRender(id int64, path string) (renderTarget, error) {
	if id > 0 {
		s, err := l.getSub(id)
		if err != nil {
			return renderTarget{}, err
		}
		return l.targetFromSub(s)
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return renderTarget{}, fmt.Errorf("没有可预览的字幕文件")
	}
	if !strings.ContainsRune(path, os.PathSeparator) {
		rows, _ := l.subsWhere("(lib_path LIKE ? ESCAPE '\\' OR beside_path LIKE ? ESCAPE '\\') ORDER BY id DESC LIMIT 8", "%/"+likeEscape(path), "%/"+likeEscape(path))
		for _, row := range rows {
			if filepath.Base(row.LibPath) == path || filepath.Base(row.BesidePath) == path {
				return l.targetFromSub(row)
			}
		}
		return renderTarget{}, fmt.Errorf("找不到字幕文件 %s", path)
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) || (!l.inLibRoot(path) && !l.underMediaRoot(path)) {
		return renderTarget{}, fmt.Errorf("只能预览媒体库或字幕库里的字幕")
	}
	if s, ok := l.subByFile(path); ok {
		return l.targetFromSub(s)
	}
	return renderTarget{path: path, stamp: fileStamp(path)}, nil
}

// SubRender parses a file subtitle for the on-screen preview.
func (l *Library) SubRender(id int64) (SubRender, error) {
	t, err := l.resolveRender(id, "")
	if err != nil {
		return SubRender{}, err
	}
	return l.renderFile(t)
}

// RenderOutput parses a subtitle file produced by a task (a library path, or a bare file name from older tasks).
func (l *Library) RenderOutput(path string) (SubRender, error) {
	t, err := l.resolveRender(0, path)
	if err != nil {
		return SubRender{}, err
	}
	return l.renderFile(t)
}

func (l *Library) underMediaRoot(p string) bool {
	p = filepath.Clean(p)
	for _, root := range l.MediaRoots() {
		root = filepath.Clean(root)
		if p == root || strings.HasPrefix(p, root+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func (l *Library) renderFile(t renderTarget) (SubRender, error) {
	p := t.path
	if subtitleExt(p) == "" {
		return SubRender{}, fmt.Errorf("不是字幕文件：%s", filepath.Base(p))
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return SubRender{}, fmt.Errorf("读取字幕失败：%s", filepath.Base(p))
	}
	doc := subtitle.BuildRenderDoc(filepath.Base(p), online.DecodeText(raw), l.Settings().Style)
	if len(doc.Cues) == 0 {
		return SubRender{}, fmt.Errorf("字幕为空或格式无法解析")
	}
	return SubRender{
		Name:     filepath.Base(p),
		Doc:      doc,
		Stamp:    t.stamp,
		Accurate: accuratePreview(),
	}, nil
}

// WriteExport streams a zip of the episodes' library files.
func (l *Library) WriteExport(w io.Writer, ids []int64) error {
	eps, err := l.episodesByIDs(ids)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	root := l.Settings().LibRoot
	for _, e := range eps {
		subs, _ := l.subsWhere("episode_id=? AND kind='file'", e.ID)
		for _, s := range subs {
			p := s.LibPath
			if p == "" {
				p = s.BesidePath
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			name := filepath.Base(p)
			if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
				name = filepath.ToSlash(rel)
			}
			hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
			if st, err := os.Stat(p); err == nil {
				hdr.Modified = st.ModTime()
			}
			f, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			if _, err := f.Write(raw); err != nil {
				return err
			}
		}
	}
	return zw.Close()
}

// storeText writes subtitle text into the library for an episode, replacing a record with the same path.
func (l *Library) storeText(w Work, ep Episode, text, ext, lang, tag string, beside bool) (Sub, error) {
	if ext == "" {
		ext = ".srt"
	}
	return l.storeTextAt(w, ep, text, l.libPathFor(w, ep, lang, tag, ext), lang, tag, beside)
}

// storeTextAt is storeText with an explicit library file path.
func (l *Library) storeTextAt(w Work, ep Episode, text, lib, lang, tag string, beside bool) (Sub, error) {
	origin := originOfTag(tag)
	if err := os.MkdirAll(filepath.Dir(lib), 0755); err != nil {
		return Sub{}, err
	}
	if err := os.WriteFile(lib, []byte(text), 0644); err != nil {
		return Sub{}, err
	}
	st, _ := os.Stat(lib)
	var s Sub
	if existing, _ := l.subsWhere("lib_path=? LIMIT 1", lib); len(existing) > 0 {
		s = existing[0]
	} else {
		s = Sub{EpisodeID: ep.ID, Kind: "file", TrackNo: -1}
	}
	s.EpisodeID, s.Origin, s.LibPath, s.Label = ep.ID, origin, lib, ""
	if st != nil {
		s.Mtime = st.ModTime().Unix()
	}
	l.describeInto(&s, lib)
	if lang != "" {
		s.Lang = lang
	}
	if s.ID == 0 {
		id, err := l.insertSub(s)
		if err != nil {
			return s, err
		}
		s.ID = id
	} else if err := l.updateSubMeta(s); err != nil {
		return s, err
	}
	if beside && !ep.Missing && ep.VideoPath != "" {
		if put, err := l.PutBeside(s.ID); err == nil {
			s = put
		} else {
			l.refreshStatus(ep.ID)
			l.touchWork(w.ID)
			return s, fmt.Errorf("已入库，但放到视频旁失败：%v", err)
		}
	}
	l.refreshStatus(ep.ID)
	l.touchWork(w.ID)
	return s, nil
}

var tagRe = regexp.MustCompile(`^([a-z]+)\d*$`)

func originOfTag(tag string) string {
	if m := tagRe.FindStringSubmatch(tag); m != nil {
		return m[1]
	}
	return tag
}

func cuesText(cues []subtitle.Cue, style subtitle.Style) (string, string) {
	style = style.Normalize()
	if style.Format == "ass" {
		return subtitle.FormatASS(cues, style), ".ass"
	}
	return subtitle.FormatSRT(subtitle.ApplySRTStyle(cues, style)), ".srt"
}

// ---- embedded extraction ----

type ExtractRequest struct {
	EpisodeIDs []int64  `json:"episodeIds"`
	Langs      []string `json:"langs"`
	// SubIDs, when set, extracts only those embedded tracks. The single-track button uses this
	// so a video with two tracks of the same language does not extract both.
	SubIDs []int64 `json:"subIds,omitempty"`
	Beside bool    `json:"beside"`
}

func (l *Library) StartExtract(req ExtractRequest) (job.Snapshot, error) {
	eps, err := l.episodesByIDs(req.EpisodeIDs)
	if err != nil {
		return job.Snapshot{}, err
	}
	want := map[string]bool{}
	for _, x := range req.Langs {
		want[x] = true
	}
	items, title := l.taskItems(eps)
	return l.jobs.StartTask("提取内封字幕 · "+title, "extract", items, func(ctx context.Context, i int, report job.Report) (job.TaskResult, error) {
		ep, _ := l.getEpisode(eps[i].ID)
		if ep.Missing {
			return job.TaskResult{Skipped: true, Message: "视频缺失，跳过"}, nil
		}
		subs, _ := l.subsWhere("episode_id=? AND kind='embedded' AND bitmap=0", ep.ID)
		picked := pickExtractSubs(subs, want, req.SubIDs)
		if len(picked) == 0 {
			return job.TaskResult{Skipped: true, Message: "没有匹配的内封文本字幕"}, nil
		}
		nums := make([]int, len(picked))
		for j, s := range picked {
			nums[j] = s.TrackNo
		}
		report(0, "正在提取")
		job.Logf(ctx, job.LogInfo, "开始提取内封字幕，轨道 %v", nums)
		cues, err := media.ExtractTracks(ctx, ep.VideoPath, nums, func(p float64) { report(p*0.95, "正在提取") })
		if err != nil {
			return job.TaskResult{}, err
		}
		job.Logf(ctx, job.LogInfo, "内封字幕提取完成，%d 条轨道", len(nums))
		w, _ := l.getWork(ep.WorkID)
		langSeen := map[string]int{}
		var outs []string
		for _, s := range picked {
			c := cues[s.TrackNo]
			if len(c) == 0 {
				continue
			}
			tag := "mkv"
			langSeen[s.Lang]++
			if langSeen[s.Lang] > 1 {
				tag = fmt.Sprintf("mkv%d", s.TrackNo)
			}
			text := subtitle.FormatSRT(c)
			if isBilingual(s.Lang) {
				text = subtitle.FormatSRT(subtitle.StyleSingle(c))
			}
			saved, err := l.storeText(w, ep, text, ".srt", s.Lang, tag, req.Beside && langSeen[s.Lang] == 1)
			if err != nil && saved.ID == 0 {
				return job.TaskResult{}, err
			}
			outs = append(outs, filepath.Base(saved.LibPath))
		}
		return job.TaskResult{Output: strings.Join(outs, "、"), Message: fmt.Sprintf("提取 %d 条轨道", len(outs))}, nil
	}, nil)
}

func (l *Library) taskItems(eps []Episode) ([]job.TaskItem, string) {
	items := make([]job.TaskItem, len(eps))
	title := ""
	works := map[int64]Work{}
	for i, e := range eps {
		w, ok := works[e.WorkID]
		if !ok {
			w, _ = l.getWork(e.WorkID)
			works[e.WorkID] = w
		}
		items[i] = job.TaskItem{Key: fmt.Sprintf("ep:%d", e.ID), Label: w.Title + " " + epCode(w, e)}
		if title == "" {
			title = w.Title
		}
	}
	if len(eps) > 1 {
		title += fmt.Sprintf("（%d 集）", len(eps))
	} else if len(eps) == 1 {
		title = items[0].Label
	}
	return items, title
}

// ---- helpers shared by merge/translate ----

// loadCues returns cues for the given subtitles, extracting embedded tracks in a single pass.
func (l *Library) loadCues(ctx context.Context, ep Episode, subs []Sub, report func(float64)) (map[int64][]subtitle.Cue, error) {
	out := map[int64][]subtitle.Cue{}
	var embedded []Sub
	for _, s := range subs {
		if s.ID == 0 {
			continue
		}
		if s.Kind == "embedded" {
			embedded = append(embedded, s)
			continue
		}
		p := s.LibPath
		if p == "" {
			p = s.BesidePath
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("读取字幕失败: %w", err)
		}
		cues := subtitle.ParseSubtitle(filepath.Base(p), string(raw))
		if len(cues) == 0 {
			return nil, fmt.Errorf("字幕为空或格式无法解析: %s", filepath.Base(p))
		}
		out[s.ID] = cues
		job.Logf(ctx, job.LogInfo, "已读取字幕 %s，%d 条", filepath.Base(p), len(cues))
	}
	if len(embedded) > 0 {
		if ep.Missing || ep.VideoPath == "" {
			return nil, fmt.Errorf("视频缺失，无法读取内封字幕")
		}
		nums := []int{}
		seen := map[int]bool{}
		for _, s := range embedded {
			if !seen[s.TrackNo] {
				nums = append(nums, s.TrackNo)
				seen[s.TrackNo] = true
			}
		}
		job.Logf(ctx, job.LogInfo, "开始提取内封字幕，轨道 %v", nums)
		cues, err := media.ExtractTracks(ctx, ep.VideoPath, nums, report)
		if err != nil {
			return nil, err
		}
		for _, s := range embedded {
			out[s.ID] = cues[s.TrackNo]
			job.Logf(ctx, job.LogInfo, "内封字幕提取完成：轨道 %d，%d 条", s.TrackNo, len(cues[s.TrackNo]))
		}
	}
	return out, nil
}

// pickExtractSubs selects embedded text tracks. Explicit subtitle ids win over the language filter.
func pickExtractSubs(subs []Sub, wantLang map[string]bool, subIDs []int64) []Sub {
	if len(subIDs) > 0 {
		wantID := map[int64]bool{}
		for _, id := range subIDs {
			wantID[id] = true
		}
		var picked []Sub
		for _, s := range subs {
			if wantID[s.ID] && s.Kind == "embedded" && !s.Bitmap {
				picked = append(picked, s)
			}
		}
		return picked
	}
	var picked []Sub
	for _, s := range subs {
		if s.Kind != "embedded" || s.Bitmap {
			continue
		}
		fam := langFamily(s.Lang)
		if len(wantLang) == 0 || wantLang[fam] || wantLang[s.Lang] || (wantLang["other"] && fam != "bi" && fam != "zh" && fam != "en") {
			picked = append(picked, s)
		}
	}
	return picked
}

func sortSubsForAuto(subs []Sub) {
	// File subtitles beat embedded tracks: an extracted or imported file is already usable,
	// and re-reading the video is unnecessary. Merge and FX are excluded before this sort.
	rank := map[string]int{"beside": 0, "local": 1, "mkv": 2, "assrt": 3, "opensubtitles": 4, "subdl": 5, "shooter": 6, "ai": 7, "embedded": 8, "merge": 9, "fx": 10}
	sort.SliceStable(subs, func(i, j int) bool {
		ri, ok := rank[subs[i].Origin]
		if !ok {
			ri = 5
		}
		rj, ok := rank[subs[j].Origin]
		if !ok {
			rj = 5
		}
		return ri < rj
	})
}
