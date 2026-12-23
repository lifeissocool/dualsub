package online

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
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
	Token   string `json:"token"`
	BaseURL string `json:"base_url"`
}

type osDownloadResp struct {
	Link      string `json:"link"`
	FileName  string `json:"file_name"`
	Remaining int    `json:"remaining"`
	Message   string `json:"message"`
}

type osSession struct {
	ident       string
	token       string
	host        string
	exp         time.Time
	loginFailed bool
}

var (
	osSessMu sync.Mutex
	osSess   osSession
	osHashRe = regexp.MustCompile(`^[a-f0-9]{16}$`)
)

const osDefaultHost = "api.opensubtitles.com"

func searchOpenSubtitles(ctx context.Context, cfg Config, parsed ParsedName, movieHash, languages string) ([]Candidate, error) {
	if cfg.OpensubtitlesKey == "" {
		return nil, fmt.Errorf("未配置 OpenSubtitles API Key")
	}
	q := osSearchQuery(parsed, movieHash, languages)
	var resp osSearchResp
	if err := osJSON(ctx, cfg, http.MethodGet, "/subtitles?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(resp.Data))
	for _, item := range resp.Data {
		a := item.Attributes
		if len(a.Files) == 0 {
			continue
		}
		ids := make([]string, 0, len(a.Files))
		for _, f := range a.Files {
			if f.FileID > 0 {
				ids = append(ids, strconv.Itoa(f.FileID))
			}
		}
		if len(ids) == 0 {
			continue
		}
		out = append(out, Candidate{
			Provider:  "opensubtitles",
			ID:        ids[0],
			FileID:    strings.Join(ids, ","),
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

func osSearchQuery(parsed ParsedName, movieHash, languages string) url.Values {
	q := url.Values{}
	query := strings.ToLower(strings.TrimSpace(parsed.Query))
	if movieHash != "" && strings.TrimSpace(parsed.FileName) != "" {
		query = strings.ToLower(strings.TrimSpace(parsed.FileName))
	}
	if query != "" {
		q.Set("query", query)
	}
	if langs := osSearchLanguages(languages); langs != "" {
		q.Set("languages", langs)
	}
	if parsed.TV {
		q.Set("type", "episode")
	} else {
		q.Set("type", "movie")
	}
	if parsed.Season > 0 {
		q.Set("season_number", strconv.Itoa(parsed.Season))
	}
	if parsed.Episode > 0 {
		q.Set("episode_number", strconv.Itoa(parsed.Episode))
	}
	if parsed.Year > 0 {
		q.Set("year", strconv.Itoa(parsed.Year))
	}
	if osHashRe.MatchString(movieHash) {
		q.Set("moviehash", movieHash)
	}
	return q
}

func downloadOpenSubtitles(ctx context.Context, cfg Config, fileID string) ([]byte, string, error) {
	if cfg.OpensubtitlesKey == "" {
		return nil, "", fmt.Errorf("未配置 OpenSubtitles API Key")
	}
	ids := strings.Split(fileID, ",")
	var chunks [][]byte
	var name string
	for _, raw := range ids {
		id, _ := strconv.Atoi(strings.TrimSpace(raw))
		if id <= 0 {
			continue
		}
		data, fileName, err := downloadOpenSubtitlesFile(ctx, cfg, id)
		if err != nil {
			return nil, "", err
		}
		if name == "" {
			name = fileName
		}
		chunks = append(chunks, data)
	}
	if len(chunks) == 0 {
		return nil, "", fmt.Errorf("OpenSubtitles 缺少可下载文件")
	}
	if len(chunks) == 1 {
		return chunks[0], name, nil
	}
	return bytes.Join(chunks, []byte("\n\n")), name, nil
}

func downloadOpenSubtitlesFile(ctx context.Context, cfg Config, id int) ([]byte, string, error) {
	payload, _ := json.Marshal(map[string]any{"file_id": id, "sub_format": "srt"})
	var resp osDownloadResp
	if err := osJSON(ctx, cfg, http.MethodPost, "/download", payload, &resp); err != nil {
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

func osJSON(ctx context.Context, cfg Config, method, path string, payload []byte, dest any) error {
	try := func(forceLogin bool) error {
		tok, host, loginErr := openSubtitlesAuth(ctx, cfg, forceLogin)
		if loginErr != nil && cfg.OpensubtitlesUser != "" && cfg.OpensubtitlesPassword != "" && forceLogin {
			return loginErr
		}
		var bodyReader *bytes.Reader
		if payload != nil {
			bodyReader = bytes.NewReader(payload)
		}
		var req *http.Request
		var err error
		if bodyReader != nil {
			req, err = http.NewRequest(method, "https://"+host+"/api/v1"+path, bodyReader)
		} else {
			req, err = http.NewRequest(method, "https://"+host+"/api/v1"+path, nil)
		}
		if err != nil {
			return err
		}
		req.Header.Set("Api-Key", cfg.OpensubtitlesKey)
		req.Header.Set("Accept", "*/*")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		body, status, err := doBytesStatus(ctx, req)
		if err != nil {
			if osTokenInvalid(status, body) {
				return errOSTokenInvalid
			}
			return err
		}
		if dest == nil {
			return nil
		}
		if err := jsonUnmarshal(body, dest); err != nil {
			return fmt.Errorf("解析响应失败: %w", err)
		}
		return nil
	}
	err := try(false)
	if err == errOSTokenInvalid && cfg.OpensubtitlesUser != "" && cfg.OpensubtitlesPassword != "" {
		resetOpenSubtitlesSession()
		return try(true)
	}
	return err
}

var errOSTokenInvalid = fmt.Errorf("OpenSubtitles token 无效")

func osTokenInvalid(status int, body []byte) bool {
	if status == http.StatusUnauthorized {
		return true
	}
	if status == http.StatusInternalServerError && strings.Contains(strings.ToLower(string(body)), "invalid") {
		return true
	}
	return false
}

func openSubtitlesAuth(ctx context.Context, cfg Config, force bool) (string, string, error) {
	host := osDefaultHost
	if cfg.OpensubtitlesUser == "" || cfg.OpensubtitlesPassword == "" {
		return "", host, nil
	}
	ident := cfg.OpensubtitlesKey + "|" + cfg.OpensubtitlesUser + "|" + cfg.OpensubtitlesPassword
	osSessMu.Lock()
	if osSess.ident != ident {
		osSess = osSession{ident: ident, host: host}
	}
	if !force && osSess.token != "" && time.Now().Before(osSess.exp.Add(-2*time.Minute)) {
		tok, h := osSess.token, firstNonEmpty(osSess.host, host)
		osSessMu.Unlock()
		return tok, h, nil
	}
	if !force && osSess.loginFailed {
		osSessMu.Unlock()
		return "", host, fmt.Errorf("OpenSubtitles 登录失败")
	}
	osSessMu.Unlock()

	payload, _ := json.Marshal(map[string]string{
		"username": cfg.OpensubtitlesUser,
		"password": cfg.OpensubtitlesPassword,
	})
	req, _ := http.NewRequest(http.MethodPost, "https://"+osDefaultHost+"/api/v1/login", bytes.NewReader(payload))
	req.Header.Set("Api-Key", cfg.OpensubtitlesKey)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Content-Type", "application/json")
	body, status, err := doBytesStatus(ctx, req)
	if err != nil {
		if status == http.StatusUnauthorized {
			osSessMu.Lock()
			osSess = osSession{ident: ident, host: host, loginFailed: true}
			osSessMu.Unlock()
		}
		return "", host, fmt.Errorf("OpenSubtitles 登录失败: %w", err)
	}
	var resp osLoginResp
	if err := jsonUnmarshal(body, &resp); err != nil {
		return "", host, fmt.Errorf("OpenSubtitles 登录失败: %w", err)
	}
	if resp.Token == "" {
		return "", host, fmt.Errorf("OpenSubtitles 登录失败: 未返回 token")
	}
	exp := jwtExpiry(resp.Token)
	if exp.IsZero() {
		exp = time.Now().Add(24 * time.Hour)
	}
	osSessMu.Lock()
	osSess = osSession{
		ident: ident,
		token: resp.Token,
		host:  osAPIHost(resp.BaseURL),
		exp:   exp,
	}
	tok, h := osSess.token, osSess.host
	osSessMu.Unlock()
	return tok, h, nil
}

func resetOpenSubtitlesSession() {
	osSessMu.Lock()
	ident := osSess.ident
	osSess = osSession{ident: ident, host: osDefaultHost}
	osSessMu.Unlock()
}

func osAPIHost(base string) string {
	base = strings.TrimSpace(strings.ToLower(base))
	base = strings.TrimPrefix(base, "https://")
	base = strings.TrimPrefix(base, "http://")
	base = strings.TrimSuffix(base, "/")
	if i := strings.Index(base, "/"); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "vip-api.opensubtitles.com":
		return base
	default:
		return osDefaultHost
	}
}

func jwtExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return time.Time{}
		}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0)
}
