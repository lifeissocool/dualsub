package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dualsub/internal/library"
)

func (s *Server) libraryRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/library/status", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.lib.Status()) })
	m.HandleFunc("POST /api/library/scan", s.libScan)
	m.HandleFunc("GET /api/library/works", s.libWorks)
	m.HandleFunc("GET /api/library/works/{id}", s.libWork)
	m.HandleFunc("GET /api/library/works/{id}/episodes", s.libEpisodes)
	m.HandleFunc("GET /api/library/works/{id}/folders", s.libWorkFolders)
	m.HandleFunc("POST /api/library/folder-rules/preview", s.libFolderPreview)
	m.HandleFunc("PUT /api/library/folder-rules", s.libFolderSave)
	m.HandleFunc("POST /api/library/folder-rules/delete", s.libFolderDelete)
	m.HandleFunc("GET /api/library/works/{id}/glossary", s.libGlossaryGet)
	m.HandleFunc("PUT /api/library/works/{id}/glossary", s.libGlossaryPut)
	m.HandleFunc("GET /api/library/episodes/{id}", s.libEpisode)
	m.HandleFunc("POST /api/library/episodes/delete-subs", s.libDeleteEpisodeSubs)
	m.HandleFunc("GET /api/library/export", s.libExport)
	m.HandleFunc("GET /api/library/missing", s.libMissing)
	m.HandleFunc("GET /api/library/manage", s.libManage)
	m.HandleFunc("POST /api/library/manage/orphans/delete", s.libDeleteOrphans)
	m.HandleFunc("POST /api/library/manage/packs/delete", s.libDeletePacks)
	m.HandleFunc("POST /api/library/manage/packs/open", s.libOpenPack)
	m.HandleFunc("POST /api/library/works/{id}/delete-subs", s.libDeleteWorkSubs)
	m.HandleFunc("POST /api/library/subs/{id}/beside", s.libBeside)
	m.HandleFunc("DELETE /api/library/subs/{id}/beside", s.libUnbeside)
	m.HandleFunc("DELETE /api/library/subs/{id}", s.libDeleteSub)
	m.HandleFunc("GET /api/library/subs/{id}/text", s.libSubText)
	m.HandleFunc("GET /api/library/subs/{id}/render", s.libSubRender)
	m.HandleFunc("GET /api/library/subs/{id}/render/frame", s.libSubRenderFrame)
	m.HandleFunc("GET /api/library/subs/{id}/render/anim", s.libSubRenderAnim)
	m.HandleFunc("GET /api/library/render", s.libRenderOutput)
	m.HandleFunc("GET /api/library/render/frame", s.libRenderFrame)
	m.HandleFunc("GET /api/library/render/anim", s.libRenderAnim)
	m.HandleFunc("POST /api/library/extract", s.libExtract)
	m.HandleFunc("POST /api/library/online/search", s.libOnlineSearch)
	m.HandleFunc("POST /api/library/pack/online", s.libPackOnline)
	m.HandleFunc("POST /api/library/pack/local", s.libPackLocal)
	m.HandleFunc("POST /api/library/pack/remap", s.libPackRemap)
	m.HandleFunc("POST /api/library/pack/apply", s.libPackApply)
	m.HandleFunc("POST /api/library/merge/plan", s.libMergePlan)
	m.HandleFunc("POST /api/library/merge/run", s.libMergeRun)
	m.HandleFunc("POST /api/library/translate/plan", s.libTranslatePlan)
	m.HandleFunc("POST /api/library/translate/run", s.libTranslateRun)
	m.HandleFunc("POST /api/library/oneclick/plan", s.libOneClickPlan)
	m.HandleFunc("POST /api/library/oneclick/run", s.libOneClickRun)
	m.HandleFunc("GET /api/library/fx/presets", s.libFxPresets)
	m.HandleFunc("POST /api/library/fx/presets", s.libFxPresetSave)
	m.HandleFunc("POST /api/library/fx/presets/import", s.libFxPresetImport)
	m.HandleFunc("GET /api/library/fx/presets/export", s.libFxPresetExport)
	m.HandleFunc("DELETE /api/library/fx/presets/{id}", s.libFxPresetDelete)
	m.HandleFunc("POST /api/library/fx/plan", s.libFxPlan)
	m.HandleFunc("POST /api/library/fx/preview", s.libFxPreview)
	m.HandleFunc("POST /api/library/fx/run", s.libFxRun)
	m.HandleFunc("GET /api/library/settings", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.lib.PublicSettings()) })
	m.HandleFunc("PUT /api/library/settings", s.libSaveSettings)
	m.HandleFunc("GET /api/library/prompts", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.lib.Prompts()) })
	m.HandleFunc("PUT /api/library/prompts", s.libSavePrompts)
	m.HandleFunc("POST /api/library/ai/test", s.libAITest)
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("无效的 id")
	}
	return id, nil
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, 400, fmt.Errorf("请求格式错误: %w", err))
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) libScan(w http.ResponseWriter, r *http.Request) {
	snap, err := s.lib.StartScan()
	reply(w, snap, err)
}

func (s *Server) libWorks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	off, _ := strconv.Atoi(q.Get("offset"))
	lim, _ := strconv.Atoi(q.Get("limit"))
	list, err := s.lib.ListWorks(library.ListQuery{Q: q.Get("q"), Status: q.Get("status"), Type: q.Get("type"), Sort: q.Get("sort"), Offset: off, Limit: lim})
	reply(w, list, err)
}

func (s *Server) libWork(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	d, err := s.lib.WorkDetail(id)
	reply(w, d, err)
}

func (s *Server) libEpisodes(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	season := -1
	if v := r.URL.Query().Get("season"); v != "" {
		season, _ = strconv.Atoi(v)
	}
	eps, err := s.lib.Episodes(id, season)
	reply(w, map[string]any{"episodes": eps}, err)
}

func (s *Server) libWorkFolders(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	out, err := s.lib.WorkFolders(id)
	reply(w, out, err)
}

func (s *Server) libFolderPreview(w http.ResponseWriter, r *http.Request) {
	var req library.FolderRule
	if !decode(w, r, &req) {
		return
	}
	out, err := s.lib.PreviewFolderRule(req)
	reply(w, out, err)
}

func (s *Server) libFolderSave(w http.ResponseWriter, r *http.Request) {
	var req library.FolderRule
	if !decode(w, r, &req) {
		return
	}
	workID, n, err := s.lib.SaveFolderRule(req)
	reply(w, map[string]any{"workId": workID, "moved": n}, err)
}

func (s *Server) libFolderDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	if !decode(w, r, &req) {
		return
	}
	workID, n, err := s.lib.DeleteFolderRule(req.Dir)
	reply(w, map[string]any{"workId": workID, "moved": n}, err)
}

func (s *Server) libEpisode(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	ep, err := s.lib.EpisodeView(id)
	reply(w, ep, err)
}

func (s *Server) libGlossaryGet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	items, err := s.lib.Glossary(id)
	reply(w, map[string]any{"items": items}, err)
}

func (s *Server) libGlossaryPut(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	var req struct {
		Items []library.GlossaryItem `json:"items"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.lib.SaveGlossary(id, req.Items); err != nil {
		writeErr(w, 400, err)
		return
	}
	items, err := s.lib.Glossary(id)
	reply(w, map[string]any{"items": items}, err)
}

type idsReq struct {
	EpisodeIDs []int64 `json:"episodeIds"`
	Scope      string  `json:"scope"`
}

func (s *Server) libDeleteEpisodeSubs(w http.ResponseWriter, r *http.Request) {
	var req idsReq
	if !decode(w, r, &req) {
		return
	}
	n, err := s.lib.DeleteEpisodeSubs(req.EpisodeIDs, req.Scope)
	reply(w, map[string]any{"deleted": n}, err)
}

func (s *Server) libMissing(w http.ResponseWriter, r *http.Request) {
	items, err := s.lib.MissingEpisodes()
	reply(w, map[string]any{"items": items}, err)
}

func (s *Server) libManage(w http.ResponseWriter, r *http.Request) {
	rep, err := s.lib.Manage()
	reply(w, rep, err)
}

func (s *Server) libDeleteOrphans(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		All   bool     `json:"all"`
	}
	if !decode(w, r, &req) {
		return
	}
	n, err := s.lib.DeleteOrphans(req.Paths, req.All)
	reply(w, map[string]any{"deleted": n}, err)
}

func (s *Server) libDeletePacks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keys []string `json:"keys"`
		All  bool     `json:"all"`
	}
	if !decode(w, r, &req) {
		return
	}
	n, err := s.lib.DeleteCachedPacks(req.Keys, req.All)
	reply(w, map[string]any{"deleted": n}, err)
}

func (s *Server) libOpenPack(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &req) {
		return
	}
	out, err := s.lib.OpenCachedPack(req.Key)
	reply(w, out, err)
}

func (s *Server) libDeleteWorkSubs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	var req struct {
		Scope string `json:"scope"`
	}
	if r.ContentLength != 0 && !decode(w, r, &req) {
		return
	}
	n, err := s.lib.DeleteWorkSubsScoped(id, req.Scope)
	reply(w, map[string]any{"deleted": n}, err)
}

func (s *Server) libExport(w http.ResponseWriter, r *http.Request) {
	var ids []int64
	for _, part := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		writeErr(w, 400, fmt.Errorf("请先选择剧集"))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="dualsub-subtitles-%s.zip"`, time.Now().Format("20060102-150405")))
	_ = s.lib.WriteExport(w, ids)
}

func (s *Server) libBeside(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	sub, err := s.lib.PutBeside(id)
	reply(w, sub, err)
}

func (s *Server) libUnbeside(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	reply(w, map[string]any{"ok": true}, s.lib.RemoveBeside(id))
}

func (s *Server) libDeleteSub(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	reply(w, map[string]any{"ok": true}, s.lib.DeleteSub(id, r.URL.Query().Get("scope")))
}

func (s *Server) libSubText(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	name, text, err := s.lib.SubText(id)
	if err == nil && len(text) > 400000 {
		text = text[:400000]
	}
	reply(w, map[string]any{"name": name, "text": text}, err)
}

func (s *Server) libSubRender(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	out, err := s.lib.SubRender(id)
	reply(w, out, err)
}

func (s *Server) libRenderOutput(w http.ResponseWriter, r *http.Request) {
	out, err := s.lib.RenderOutput(r.URL.Query().Get("path"))
	reply(w, out, err)
}

func (s *Server) libSubRenderFrame(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeRenderFrame(w, r, id, "")
}

func (s *Server) libRenderFrame(w http.ResponseWriter, r *http.Request) {
	s.writeRenderFrame(w, r, 0, r.URL.Query().Get("path"))
}

func (s *Server) libSubRenderAnim(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.writeRenderAnim(w, r, id, "")
}

func (s *Server) libRenderAnim(w http.ResponseWriter, r *http.Request) {
	s.writeRenderAnim(w, r, 0, r.URL.Query().Get("path"))
}

func (s *Server) writeRenderAnim(w http.ResponseWriter, r *http.Request, id int64, path string) {
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	to, _ := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	fps, _ := strconv.Atoi(r.URL.Query().Get("fps"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	file, err := s.lib.RenderAnim(ctx, id, path, from, to, fps)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "image/apng")
	w.Header().Set("Cache-Control", "private, max-age=120")
	http.ServeFile(w, r, file)
}

func (s *Server) writeRenderFrame(w http.ResponseWriter, r *http.Request, id int64, path string) {
	at, _ := strconv.ParseInt(r.URL.Query().Get("at"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	file, err := s.lib.RenderFrame(ctx, id, path, at)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=120")
	http.ServeFile(w, r, file)
}

func (s *Server) libExtract(w http.ResponseWriter, r *http.Request) {
	var req library.ExtractRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.lib.StartExtract(req)
	reply(w, snap, err)
}

func (s *Server) libOnlineSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query string `json:"query"`
	}
	if !decode(w, r, &req) {
		return
	}
	result, err := s.lib.SearchOnline(r.Context(), req.Query)
	if err != nil && len(result.Items) == 0 && len(result.Warnings) == 0 {
		writeErr(w, 400, err)
		return
	}
	s.cands.remember(result.Items)
	writeJSON(w, result)
}

func (s *Server) libPackOnline(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider   string  `json:"provider"`
		ID         string  `json:"id"`
		EpisodeIDs []int64 `json:"episodeIds"`
	}
	if !decode(w, r, &req) {
		return
	}
	cand, ok := s.cands.lookup(req.Provider, req.ID)
	if !ok {
		writeErr(w, 400, fmt.Errorf("搜索结果已过期，请重新搜索"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	view, err := s.lib.OnlinePack(ctx, cand, req.EpisodeIDs)
	reply(w, view, err)
}

func (s *Server) libPackLocal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path       string   `json:"path"`
		Paths      []string `json:"paths"`
		EpisodeIDs []int64  `json:"episodeIds"`
	}
	if !decode(w, r, &req) {
		return
	}
	rawPaths := req.Paths
	if len(rawPaths) == 0 && strings.TrimSpace(req.Path) != "" {
		rawPaths = []string{req.Path}
	}
	if len(rawPaths) == 0 {
		writeErr(w, 400, fmt.Errorf("请至少选择一个文件"))
		return
	}
	var absPaths []string
	for _, p := range rawPaths {
		abs, err := s.resolve(p)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		absPaths = append(absPaths, abs)
	}
	view, err := s.lib.LocalPack(absPaths, req.EpisodeIDs)
	reply(w, view, err)
}

func (s *Server) libPackRemap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PackID     string  `json:"packId"`
		EpisodeIDs []int64 `json:"episodeIds"`
	}
	if !decode(w, r, &req) {
		return
	}
	view, err := s.lib.RemapPack(req.PackID, req.EpisodeIDs)
	reply(w, view, err)
}

func (s *Server) libPackApply(w http.ResponseWriter, r *http.Request) {
	var req library.ApplyRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.lib.StartApplyPack(req)
	reply(w, snap, err)
}

func (s *Server) libMergePlan(w http.ResponseWriter, r *http.Request) {
	var req library.MergeRequest
	if !decode(w, r, &req) {
		return
	}
	plan, err := s.lib.MergePlan(req)
	reply(w, plan, err)
}

func (s *Server) libMergeRun(w http.ResponseWriter, r *http.Request) {
	var req library.MergeRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.lib.StartMerge(req)
	reply(w, snap, err)
}

func (s *Server) libTranslatePlan(w http.ResponseWriter, r *http.Request) {
	var req library.TranslateRequest
	if !decode(w, r, &req) {
		return
	}
	plan, err := s.lib.TranslatePlan(req)
	reply(w, plan, err)
}

func (s *Server) libTranslateRun(w http.ResponseWriter, r *http.Request) {
	var req library.TranslateRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.lib.StartTranslate(req)
	reply(w, snap, err)
}

func (s *Server) libOneClickPlan(w http.ResponseWriter, r *http.Request) {
	var req library.OneClickRequest
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	plan, _, err := s.lib.OneClickPlan(ctx, req)
	reply(w, plan, err)
}

func (s *Server) libOneClickRun(w http.ResponseWriter, r *http.Request) {
	var req library.OneClickRequest
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	snap, err := s.lib.StartOneClick(ctx, req)
	reply(w, snap, err)
}

func (s *Server) libSaveSettings(w http.ResponseWriter, r *http.Request) {
	var in library.Settings
	if !decode(w, r, &in) {
		return
	}
	out, err := s.lib.SaveSettings(in)
	reply(w, out, err)
}

func (s *Server) libAITest(w http.ResponseWriter, r *http.Request) {
	var in library.AIConfig
	if !decode(w, r, &in) {
		return
	}
	cur := s.lib.Settings().AI
	if in.APIKey == "" || strings.HasPrefix(in.APIKey, "****") {
		in.APIKey = cur.APIKey
	}
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if in.Temperature <= 0 {
		in.Temperature = 0.3
	}
	if in.TimeoutSec <= 0 {
		in.TimeoutSec = cur.TimeoutSec
	}
	ctx, cancel := context.WithTimeout(r.Context(), in.RequestTimeout())
	defer cancel()
	out, err := library.TestAI(ctx, in)
	reply(w, map[string]any{"reply": out}, err)
}

func (s *Server) libFxPresets(w http.ResponseWriter, r *http.Request) {
	view, err := s.lib.ListFxPresets()
	reply(w, view, err)
}

func (s *Server) libFxPresetSave(w http.ResponseWriter, r *http.Request) {
	var req library.FxPresetSaveRequest
	if !decode(w, r, &req) {
		return
	}
	preset, warns, err := s.lib.SaveFxPreset(req)
	reply(w, map[string]any{"preset": preset, "warnings": warns}, err)
}

func (s *Server) libFxPresetDelete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, 400, fmt.Errorf("无效的预设 id"))
		return
	}
	err := s.lib.DeleteFxPreset(id)
	reply(w, map[string]any{"ok": true}, err)
}

func (s *Server) libFxPresetImport(w http.ResponseWriter, r *http.Request) {
	var req library.FxImportRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.lib.ImportFxPresets(req)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, res)
}

func (s *Server) libFxPresetExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var ids []string
	if raw := strings.TrimSpace(q.Get("ids")); raw != "" {
		ids = strings.Split(raw, ",")
	}
	customOnly := q.Get("custom") == "1"
	data, err := s.lib.ExportFxPresets(ids, customOnly)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	name := fmt.Sprintf("dualsub-fx-presets-%s.json", time.Now().Format("20060102-150405"))
	if len(ids) == 1 && strings.TrimSpace(ids[0]) != "" {
		name = fmt.Sprintf("fx-preset-%s.json", strings.TrimSpace(ids[0]))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, name))
	_, _ = w.Write(data)
}

func (s *Server) libFxPlan(w http.ResponseWriter, r *http.Request) {
	var req library.FxRequest
	if !decode(w, r, &req) {
		return
	}
	plan, err := s.lib.FxPlan(req)
	reply(w, plan, err)
}

func (s *Server) libFxPreview(w http.ResponseWriter, r *http.Request) {
	var req library.FxRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.lib.FxPreview(req)
	reply(w, res, err)
}

func (s *Server) libFxRun(w http.ResponseWriter, r *http.Request) {
	var req library.FxRequest
	if !decode(w, r, &req) {
		return
	}
	snap, err := s.lib.StartFx(req)
	reply(w, snap, err)
}

func (s *Server) libSavePrompts(w http.ResponseWriter, r *http.Request) {
	var req map[string]string
	if !decode(w, r, &req) {
		return
	}
	list, err := s.lib.SavePrompts(req)
	reply(w, list, err)
}
