package online

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type subdlResp struct {
	Status    bool   `json:"status"`
	Error     string `json:"error"`
	Subtitles []struct {
		Name        string    `json:"name"`
		ReleaseName string    `json:"release_name"`
		Lang        string    `json:"lang"`
		Language    string    `json:"language"`
		URL         string    `json:"url"`
		HI          bool      `json:"hi"`
		FPS         flexFloat `json:"fps"`
		Season      flexInt   `json:"season"`
		Episode     flexInt   `json:"episode"`
		NID         string    `json:"n_id"`
	} `json:"subtitles"`
}

func searchSubdl(ctx context.Context, cfg Config, parsed ParsedName, languages string) ([]Candidate, error) {
	if cfg.SubdlKey == "" {
		return nil, fmt.Errorf("未配置 SubDL API Key")
	}
	q := subdlSearchQuery(cfg.SubdlKey, parsed, languages)
	req, _ := http.NewRequest(http.MethodGet, "https://api.subdl.com/api/v1/subtitles?"+q.Encode(), nil)
	var resp subdlResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return nil, err
	}
	if !resp.Status {
		return nil, fmt.Errorf("SubDL 搜索失败: %s", firstNonEmpty(resp.Error, "unknown"))
	}
	out := make([]Candidate, 0, len(resp.Subtitles))
	for i, s := range resp.Subtitles {
		id := s.NID
		if id == "" {
			id = s.URL
		}
		if id == "" {
			id = strconv.Itoa(i)
		}
		lang := firstNonEmpty(s.Language, s.Lang)
		out = append(out, Candidate{
			Provider:    "subdl",
			ID:          id,
			Title:       firstNonEmpty(s.Name, parsed.Query),
			Release:     s.ReleaseName,
			Language:    lang,
			Format:      "zip",
			FPS:         float64(s.FPS),
			Season:      int(s.Season),
			Episode:     int(s.Episode),
			DownloadURL: subdlDownloadURL(s.URL),
			Note:        hiNote(s.HI),
		})
	}
	return out, nil
}

func subdlSearchQuery(apiKey string, parsed ParsedName, languages string) url.Values {
	q := url.Values{}
	q.Set("api_key", apiKey)
	if parsed.Query != "" {
		q.Set("film_name", parsed.Query)
	}
	if parsed.FileName != "" {
		q.Set("file_name", parsed.FileName)
	}
	if parsed.TV {
		q.Set("type", "tv")
		if parsed.Season > 0 {
			q.Set("season_number", strconv.Itoa(parsed.Season))
		}
		if parsed.Episode > 0 {
			q.Set("episode_number", strconv.Itoa(parsed.Episode))
		}
	} else {
		q.Set("type", "movie")
	}
	if parsed.Year > 0 {
		q.Set("year", strconv.Itoa(parsed.Year))
	}
	if langs := subdlSearchLanguages(languages); langs != "" {
		q.Set("languages", langs)
	}
	q.Set("subs_per_page", "30")
	return q
}

func downloadSubdl(ctx context.Context, cfg Config, cand Candidate) ([]byte, string, error) {
	u := cand.DownloadURL
	if u == "" {
		u = subdlDownloadURL(cand.ID)
	}
	if cfg.SubdlKey != "" && !strings.Contains(u, "api_key=") {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "api_key=" + url.QueryEscape(cfg.SubdlKey)
	}
	return downloadBytes(ctx, u, map[string]string{"x-api-key": cfg.SubdlKey})
}

func subdlDownloadURL(path string) string {
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "http") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "https://dl.subdl.com" + path
}

func hiNote(hi bool) string {
	if hi {
		return "听障字幕"
	}
	return ""
}
