package online

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

type osSearchResp struct {
	Data []struct {
		Attributes struct {
			Language       string  `json:"language"`
			DownloadCount  int     `json:"download_count"`
			FPS            float64 `json:"fps"`
			Release        string  `json:"release"`
			MovieHashMatch bool    `json:"moviehash_match"`
			FeatureDetails struct {
				Title         string `json:"title"`
				MovieName     string `json:"movie_name"`
				SeasonNumber  int    `json:"season_number"`
				EpisodeNumber int    `json:"episode_number"`
			} `json:"feature_details"`
			Files []struct {
				FileID   int    `json:"file_id"`
				FileName string `json:"file_name"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

type osLoginResp struct {
	Token string `json:"token"`
}

type osDownloadResp struct {
	Link      string `json:"link"`
	FileName  string `json:"file_name"`
	Remaining int    `json:"remaining"`
	Message   string `json:"message"`
}

var (
	osTokenMu sync.Mutex
	osToken   string
)

func searchOpenSubtitles(ctx context.Context, cfg Config, parsed ParsedName, movieHash string) ([]Candidate, error) {
	if cfg.OpensubtitlesKey == "" {
		return nil, fmt.Errorf("未配置 OpenSubtitles API Key")
	}
	q := url.Values{}
	q.Set("query", strings.ToLower(parsed.Query))
	if parsed.Season > 0 {
		q.Set("season_number", strconv.Itoa(parsed.Season))
	}
	if parsed.Episode > 0 {
		q.Set("episode_number", strconv.Itoa(parsed.Episode))
	}
	if parsed.Year > 0 {
		q.Set("year", strconv.Itoa(parsed.Year))
	}
	if movieHash != "" {
		q.Set("moviehash", movieHash)
	}
	req, _ := http.NewRequest(http.MethodGet, "https://api.opensubtitles.com/api/v1/subtitles?"+q.Encode(), nil)
	req.Header.Set("Api-Key", cfg.OpensubtitlesKey)
	if tok := openSubtitlesToken(ctx, cfg); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	var resp osSearchResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(resp.Data))
	for _, item := range resp.Data {
		a := item.Attributes
		if len(a.Files) == 0 {
			continue
		}
		out = append(out, Candidate{
			Provider:  "opensubtitles",
			ID:        strconv.Itoa(a.Files[0].FileID),
			FileID:    strconv.Itoa(a.Files[0].FileID),
			Title:     firstNonEmpty(a.FeatureDetails.MovieName, a.FeatureDetails.Title, a.Release),
			Release:   firstNonEmpty(a.Release, a.Files[0].FileName),
			Language:  a.Language,
			Format:    "srt",
			Downloads: a.DownloadCount,
			HashMatch: a.MovieHashMatch,
			FPS:       a.FPS,
			Season:    a.FeatureDetails.SeasonNumber,
			Episode:   a.FeatureDetails.EpisodeNumber,
		})
	}
	return out, nil
}

func downloadOpenSubtitles(ctx context.Context, cfg Config, fileID string) ([]byte, string, error) {
	if cfg.OpensubtitlesKey == "" {
		return nil, "", fmt.Errorf("未配置 OpenSubtitles API Key")
	}
	id, _ := strconv.Atoi(fileID)
	payload, _ := json.Marshal(map[string]any{"file_id": id, "sub_format": "srt"})
	req, _ := http.NewRequest(http.MethodPost, "https://api.opensubtitles.com/api/v1/download", bytes.NewReader(payload))
	req.Header.Set("Api-Key", cfg.OpensubtitlesKey)
	req.Header.Set("Content-Type", "application/json")
	if tok := openSubtitlesToken(ctx, cfg); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	var resp osDownloadResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return nil, "", err
	}
	if resp.Link == "" {
		msg := resp.Message
		if msg == "" {
			msg = "下载配额不足或未登录"
		}
		return nil, "", fmt.Errorf("OpenSubtitles 下载失败: %s", msg)
	}
	data, name, err := downloadBytes(ctx, resp.Link, nil)
	if name == "" {
		name = resp.FileName
	}
	return data, name, err
}

func openSubtitlesToken(ctx context.Context, cfg Config) string {
	if cfg.OpensubtitlesUser == "" || cfg.OpensubtitlesPassword == "" {
		return ""
	}
	osTokenMu.Lock()
	defer osTokenMu.Unlock()
	if osToken != "" {
		return osToken
	}
	payload, _ := json.Marshal(map[string]string{
		"username": cfg.OpensubtitlesUser,
		"password": cfg.OpensubtitlesPassword,
	})
	req, _ := http.NewRequest(http.MethodPost, "https://api.opensubtitles.com/api/v1/login", bytes.NewReader(payload))
	req.Header.Set("Api-Key", cfg.OpensubtitlesKey)
	req.Header.Set("Content-Type", "application/json")
	var resp osLoginResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return ""
	}
	osToken = resp.Token
	return osToken
}
