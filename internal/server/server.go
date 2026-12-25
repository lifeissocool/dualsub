package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dualsub/internal/job"
	"dualsub/internal/library"
	"dualsub/internal/media"
	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

//go:embed web/*
var webFS embed.FS

type Server struct {
	roots  []string
	jobs   *job.Manager
	mux    *http.ServeMux
	online *online.Store
	cands  *candidateStore
	lib    *library.Library
}

func New(roots []string) (*Server, error) {
	cleaned := make([]string, 0, len(roots))
	for _, r := range roots {
		abs, err := filepath.Abs(r)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("无法访问目录 %s: %w", abs, err)
		}
		if !st.IsDir() {
			return nil, fmt.Errorf("%s 不是目录", abs)
		}
		cleaned = append(cleaned, abs)
	}
	if len(cleaned) == 0 {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		cleaned = []string{wd}
	}
	dataDir := os.Getenv("DUALSUB_DATA")
	if dataDir == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			cfgDir = "."
		}
		dataDir = filepath.Join(cfgDir, "dualsub")
	}
	store, err := online.OpenStore(filepath.Join(dataDir, "online.json"))
	if err != nil {
		return nil, err
	}
	jobs := job.NewManager()
	s := &Server{
		roots:  cleaned,
		jobs:   jobs,
		mux:    http.NewServeMux(),
		online: store,
		cands:  newCandidateStore(),
	}
	jobs.SetOnline(store.Get, s.cands.lookup)
	lib, err := library.Open(dataDir, cleaned, jobs, store.Get)
	if err != nil {
		return nil, err
	}
	s.lib = lib
	jobs.OnLegacyDone(func(snap job.Snapshot) {
		paths := make([]string, 0, len(snap.Files))
		for _, f := range snap.Files {
			paths = append(paths, f.Path)
		}
		lib.RefreshVideos(paths)
	})
	s.routes()
	s.libraryRoutes()
	go func() {
		if _, err := lib.StartScan(); err != nil {
			fmt.Fprintln(os.Stderr, "初始扫描失败:", err)
		}
	}()
	return s, nil
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	static, _ := fs.Sub(webFS, "web")
	s.mux.Handle("/", http.FileServer(http.FS(static)))
	s.mux.HandleFunc("/api/roots", s.handleRoots)
	s.mux.HandleFunc("/api/browse", s.handleBrowse)
	s.mux.HandleFunc("/api/scan", s.handleScan)
	s.mux.HandleFunc("/api/jobs", s.handleJobs)
	s.mux.HandleFunc("/api/jobs/", s.handleJobItem)
	s.mux.HandleFunc("/api/online/config", s.handleOnlineConfig)
	s.mux.HandleFunc("/api/online/search", s.handleOnlineSearch)
	s.mux.HandleFunc("/api/online/preview", s.handleOnlinePreview)
	s.mux.HandleFunc("/api/online/save", s.handleOnlineSave)
}

func (s *Server) handleRoots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"roots": s.roots})
}

func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	path, err := s.resolve(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if !st.IsDir() {
		path = filepath.Dir(path)
	}
	entries, err := listDir(path)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	parent := filepath.Dir(path)
	if _, err := s.resolve(parent); err != nil || parent == path {
		parent = ""
	}
	writeJSON(w, map[string]any{
		"path":    path,
		"parent":  parent,
		"entries": entries,
	})
}

type scanReq struct {
	Paths         []string `json:"paths"`
	Recursive     bool     `json:"recursive"`
	PrimaryLang   string   `json:"primaryLang"`
	SecondaryLang string   `json:"secondaryLang"`
	Format        string   `json:"format"`
}

type scanItem struct {
	Path      string              `json:"path"`
	Name      string              `json:"name"`
	Size      int64               `json:"size"`
	Duration  float64             `json:"duration"`
	Tracks    []subtitle.Track    `json:"tracks"`
	Suggest   subtitle.Suggestion `json:"suggest"`
	Error     string              `json:"error,omitempty"`
	Output    string              `json:"output"`
	HasOutput bool                `json:"hasOutput"`
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var req scanReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	resolved := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		abs, err := s.resolve(p)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		resolved = append(resolved, abs)
	}
	files, err := media.CollectVideosContext(r.Context(), resolved, req.Recursive)
	if err != nil {
		writeErr(w, 400, err)
		return
	}

	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	writeScanEvent(w, flusher, map[string]any{"type": "start", "total": len(files)})

	for i, f := range files {
		if r.Context().Err() != nil {
			return
		}
		item := scanItem{Path: f, Name: filepath.Base(f), Tracks: []subtitle.Track{}}
		probeCtx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		probe, err := media.ProbeContext(probeCtx, f)
		cancel()
		if err != nil {
			item.Error = err.Error()
		} else {
			item.Size = probe.Size
			item.Duration = probe.Duration
			item.Tracks = probe.Tracks
			item.Suggest = subtitle.Suggest(probe.Tracks, req.PrimaryLang, req.SecondaryLang)
			item.Output = guessOutput(f, req.PrimaryLang, req.SecondaryLang, req.Format)
			if _, err := os.Stat(item.Output); err == nil {
				item.HasOutput = true
			}
		}
		writeScanEvent(w, flusher, map[string]any{
			"type":  "file",
			"index": i + 1,
			"total": len(files),
			"file":  item,
		})
	}
	writeScanEvent(w, flusher, map[string]any{"type": "done", "total": len(files)})
}

func writeScanEvent(w http.ResponseWriter, flusher http.Flusher, payload map[string]any) {
	fmt.Fprintf(w, "%s\n", mustJSON(payload))
	if flusher != nil {
		flusher.Flush()
	}
}

func guessOutput(path, primary, secondary, format string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	ext := subtitle.Style{Format: format}.Normalize().Extension()
	return base + "." + subtitle.OutputCode(primary) + "-" + subtitle.OutputCode(secondary) + ext
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"jobs": s.jobs.List()})
	case http.MethodPost:
		var req job.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, err)
			return
		}
		resolved := make([]string, 0, len(req.Files))
		for _, p := range req.Files {
			abs, err := s.resolve(p)
			if err != nil {
				writeErr(w, 400, err)
				return
			}
			resolved = append(resolved, abs)
		}
		req.Files = resolved
		if req.Overrides != nil {
			mapped := map[string]job.TrackOverride{}
			for k, v := range req.Overrides {
				abs, err := s.resolve(k)
				if err != nil {
					writeErr(w, 400, err)
					return
				}
				mapped[abs] = v
			}
			req.Overrides = mapped
		}
		if req.Online != nil {
			if len(req.Files) != 1 {
				writeErr(w, 400, fmt.Errorf("在线合并每次只处理一个视频"))
				return
			}
			if req.Online.Primary.Kind == "" {
				writeErr(w, 400, fmt.Errorf("请选择主字幕"))
				return
			}
		}
		snap, err := s.jobs.Start(req)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, snap)
	default:
		writeErr(w, 405, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleJobItem(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
	if path == "events" {
		s.handleEvents(w, r)
		return
	}
	parts := strings.Split(path, "/")
	id := parts[0]
	if id == "" {
		writeErr(w, 404, fmt.Errorf("not found"))
		return
	}
	if len(parts) == 2 && parts[1] == "log" {
		entries, dropped, ok := s.jobs.Logs(id)
		if !ok {
			writeErr(w, 404, fmt.Errorf("任务不存在"))
			return
		}
		if entries == nil {
			entries = []job.LogEntry{}
		}
		writeJSON(w, map[string]any{"entries": entries, "dropped": dropped})
		return
	}
	if len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost {
		if err := s.jobs.Cancel(id); err != nil {
			writeErr(w, 404, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	snap, ok := s.jobs.Get(id)
	if !ok {
		writeErr(w, 404, fmt.Errorf("任务不存在"))
		return
	}
	writeJSON(w, snap)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, cancel := s.jobs.Subscribe()
	defer cancel()
	for _, snap := range s.jobs.List() {
		fmt.Fprintf(w, "data: %s\n\n", mustJSON(snap))
	}
	flusher.Flush()
	notify := r.Context().Done()
	for {
		select {
		case <-notify:
			return
		case snap, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", mustJSON(snap))
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
