package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"dualsub/internal/online"
)

type candidateStore struct {
	mu    sync.Mutex
	items map[string]online.Candidate
}

func newCandidateStore() *candidateStore {
	return &candidateStore{items: map[string]online.Candidate{}}
}

func candKey(provider, id string) string {
	return provider + "\x00" + id
}

func (c *candidateStore) remember(items []online.Candidate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, item := range items {
		c.items[candKey(item.Provider, item.ID)] = item
		if item.FileID != "" {
			c.items[candKey(item.Provider, item.FileID)] = item
		}
	}
}

func (c *candidateStore) lookup(provider, id string) (online.Candidate, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[candKey(provider, id)]
	return item, ok
}

func (s *Server) handleOnlineConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, s.online.Public())
	case http.MethodPut, http.MethodPost:
		var cfg online.Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeErr(w, 400, err)
			return
		}
		if err := s.online.Save(cfg); err != nil {
			writeErr(w, 500, err)
			return
		}
		writeJSON(w, s.online.Public())
	default:
		writeErr(w, 405, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleOnlineSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var q online.Query
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeErr(w, 400, err)
		return
	}
	if q.VideoPath != "" {
		abs, err := s.resolve(q.VideoPath)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		q.VideoPath = abs
		if q.FileName == "" {
			q.FileName = filepath.Base(abs)
		}
	}
	result, err := online.Search(r.Context(), s.online.Get(), q)
	if err != nil && len(result.Items) == 0 {
		if len(result.Warnings) > 0 {
			writeJSON(w, result)
			return
		}
		writeErr(w, 400, err)
		return
	}
	s.cands.remember(result.Items)
	writeJSON(w, result)
}

func (s *Server) handleOnlinePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var req struct {
		Provider  string `json:"provider"`
		ID        string `json:"id"`
		VideoPath string `json:"videoPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	fetched, err := s.fetchCandidate(r, req.Provider, req.ID)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	video := online.ParsedName{}
	if req.VideoPath != "" {
		video = online.ParseName(filepath.Base(req.VideoPath))
	}
	writeJSON(w, map[string]any{"files": online.DescribeFiles(fetched.Files, video)})
}

func (s *Server) handleOnlineSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var req struct {
		Provider  string `json:"provider"`
		ID        string `json:"id"`
		File      string `json:"file"`
		VideoPath string `json:"videoPath"`
		Suffix    string `json:"suffix"`
		Overwrite bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	video, err := s.resolve(req.VideoPath)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	fetched, err := s.fetchCandidate(r, req.Provider, req.ID)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	choice, err := online.ChooseFile(fetched.Files, req.File, online.ParseName(filepath.Base(video)))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	target := online.SavePath(video, req.Suffix, choice.Name)
	if _, err := os.Stat(target); err == nil && !req.Overwrite {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":  "同名字幕已存在",
			"exists": true,
			"name":   filepath.Base(target),
		})
		return
	}
	if err := online.SaveFile(choice, target); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, map[string]any{"path": target, "name": filepath.Base(target)})
}

func (s *Server) fetchCandidate(r *http.Request, provider, id string) (online.Fetched, error) {
	cand, ok := s.cands.lookup(provider, id)
	if !ok {
		cand = online.Candidate{Provider: provider, ID: id}
	}
	return online.Fetch(r.Context(), s.online.Get(), cand)
}
