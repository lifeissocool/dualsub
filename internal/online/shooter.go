package online

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type shooterItem struct {
	Desc  string `json:"Desc"`
	Delay int    `json:"Delay"`
	Files []struct {
		Ext  string `json:"Ext"`
		Link string `json:"Link"`
	} `json:"Files"`
}

func searchShooter(ctx context.Context, videoPath, lang string) ([]Candidate, error) {
	if videoPath == "" {
		return nil, nil
	}
	hash, err := ShooterHash(videoPath)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("filehash", hash)
	form.Set("pathinfo", videoPath)
	form.Set("format", "json")
	if lang == "en" {
		form.Set("lang", "Eng")
	} else {
		form.Set("lang", "Chn")
	}
	req, _ := http.NewRequest(http.MethodPost, "https://www.shooter.cn/api/subapi.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, err := doBytes(ctx, req)
	if err != nil {
		return nil, err
	}
	if isShooterMiss(body) {
		return nil, nil
	}
	var items []shooterItem
	if err := jsonUnmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("解析射手响应失败: %w", err)
	}
	out := []Candidate{}
	for i, item := range items {
		for j, f := range item.Files {
			if !IsSubtitleName("x." + f.Ext) {
				continue
			}
			out = append(out, Candidate{
				Provider:    "shooter",
				ID:          fmt.Sprintf("%d-%d", i, j),
				Title:       item.Desc,
				Release:     item.Desc,
				Language:    lang,
				Format:      f.Ext,
				HashMatch:   true,
				DownloadURL: f.Link,
				Note:        delayNote(item.Delay),
			})
		}
	}
	return out, nil
}

func downloadShooter(ctx context.Context, cand Candidate) ([]byte, string, error) {
	if cand.DownloadURL == "" {
		return nil, "", fmt.Errorf("射手没有下载地址")
	}
	return downloadBytes(ctx, cand.DownloadURL, nil)
}

func delayNote(delay int) string {
	if delay == 0 {
		return "哈希匹配"
	}
	return fmt.Sprintf("哈希匹配，建议偏移 %d ms", delay)
}

func isShooterMiss(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	return len(body) == 0 || (len(body) == 1 && body[0] == 0xff) || trimmed == "" || trimmed == "-1"
}
