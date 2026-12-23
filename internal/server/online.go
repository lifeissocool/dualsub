package server

import (
	"encoding/json"
	"fmt"
	"net/http"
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
		Provider string `json:"provider"`
		ID       string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	cand, ok := s.cands.lookup(req.Provider, req.ID)
	if !ok {
		cand = online.Candidate{Provider: req.Provider, ID: req.ID}
	}
	fetched, err := online.Fetch(r.Context(), s.online.Get(), cand)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	names := make([]string, 0, len(fetched.Files))
	for _, f := range fetched.Files {
		names = append(names, f.Name)
	}
	writeJSON(w, map[string]any{"files": names})
}
