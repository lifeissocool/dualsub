package online

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type assrtSearchResp struct {
	Status int `json:"status"`
	Sub    struct {
		Subs []assrtSub `json:"subs"`
	} `json:"sub"`
	Errmsg string `json:"errmsg"`
}

type assrtDetailResp struct {
	Status int `json:"status"`
	Sub    struct {
		Subs []assrtSub `json:"subs"`
	} `json:"sub"`
}

type assrtSub struct {
	ID          int    `json:"id"`
	NativeName  string `json:"native_name"`
	VideoName   string `json:"videoname"`
	Subtype     string `json:"subtype"`
	ReleaseSite string `json:"release_site"`
	DownCount   int    `json:"down_count"`
	VoteScore   int    `json:"vote_score"`
	URL         string `json:"url"`
	FileName    string `json:"filename"`
	Lang        struct {
		Desc     string          `json:"desc"`
		LangList map[string]bool `json:"langlist"`
	} `json:"lang"`
	FileList []struct {
		URL  string `json:"url"`
		Name string `json:"f"`
	} `json:"filelist"`
}

func searchAssrt(ctx context.Context, cfg Config, parsed ParsedName) ([]Candidate, error) {
	if cfg.AssrtToken == "" {
		return nil, fmt.Errorf("未配置 Assrt Token")
	}
	q := parsed.Query
	if len([]rune(q)) < 3 {
		q = parsed.Raw
	}
	u := "https://api.assrt.net/v1/sub/search?token=" + url.QueryEscape(cfg.AssrtToken) +
		"&q=" + url.QueryEscape(q) + "&cnt=15&no_muxer=1"
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	var resp assrtSearchResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return nil, err
	}
	if resp.Status != 0 {
		return nil, fmt.Errorf("Assrt 搜索失败: %s", firstNonEmpty(resp.Errmsg, strconv.Itoa(resp.Status)))
	}
	out := make([]Candidate, 0, len(resp.Sub.Subs))
	for _, s := range resp.Sub.Subs {
		if isBitmapSubtype(s.Subtype) {
			continue
		}
		lang := s.Lang.Desc
		out = append(out, Candidate{
			Provider:  "assrt",
			ID:        strconv.Itoa(s.ID),
			Title:     firstNonEmpty(s.NativeName, s.VideoName),
			Release:   firstNonEmpty(s.VideoName, s.ReleaseSite),
			Language:  lang,
			Format:    s.Subtype,
			Downloads: s.DownCount,
			Bilingual: strings.Contains(lang, "双语") || s.Lang.LangList["langdou"],
		})
	}
	return out, nil
}

func downloadAssrt(ctx context.Context, cfg Config, id string) ([]byte, string, error) {
	u := "https://api.assrt.net/v1/sub/detail?token=" + url.QueryEscape(cfg.AssrtToken) + "&id=" + url.QueryEscape(id)
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	var resp assrtDetailResp
	if err := doJSON(ctx, req, &resp); err != nil {
		return nil, "", err
	}
	if resp.Status != 0 || len(resp.Sub.Subs) == 0 {
		return nil, "", fmt.Errorf("Assrt 未返回字幕详情")
	}
	sub := resp.Sub.Subs[0]
	for _, f := range sub.FileList {
		if IsSubtitleName(f.Name) && f.URL != "" {
			data, name, err := downloadBytes(ctx, f.URL, nil)
			if err == nil {
				if name == "" {
					name = f.Name
				}
				return data, name, nil
			}
		}
	}
	if sub.URL == "" {
		return nil, "", fmt.Errorf("Assrt 没有可用下载地址")
	}
	return downloadBytes(ctx, sub.URL, nil)
}

func isBitmapSubtype(s string) bool {
	n := strings.ToLower(s)
	return strings.Contains(n, "vobsub") || strings.Contains(n, "pgs") || strings.Contains(n, "sup")
}
