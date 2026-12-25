package online

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

const userAgent = "dualsub v0.2"

var httpClient = &http.Client{Timeout: 45 * time.Second}

func doJSON(ctx context.Context, req *http.Request, dest any) error {
	body, err := doBytes(ctx, req)
	if err != nil {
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

func doBytes(ctx context.Context, req *http.Request) ([]byte, error) {
	body, _, err := doBytesStatus(ctx, req)
	return body, err
}

func doBytesStatus(ctx context.Context, req *http.Request) ([]byte, int, error) {
	return doBytesStatusWith(ctx, httpClient, req)
}

func doBytesStatusWith(ctx context.Context, client *http.Client, req *http.Request) ([]byte, int, error) {
	req = req.WithContext(ctx)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", userAgent)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, res.StatusCode, err
	}
	if res.StatusCode == 509 {
		return body, res.StatusCode, fmt.Errorf("请求过于频繁，请稍后再试")
	}
	if res.StatusCode >= 400 {
		return body, res.StatusCode, fmt.Errorf("HTTP %d: %s", res.StatusCode, trimBody(body))
	}
	return body, res.StatusCode, nil
}

func downloadBytes(ctx context.Context, rawURL string, headers map[string]string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode >= 400 {
		return nil, "", fmt.Errorf("下载失败 HTTP %d: %s", res.StatusCode, trimBody(body))
	}
	name := filenameFromDisposition(res.Header.Get("Content-Disposition"))
	return body, name, nil
}

func trimBody(b []byte) string {
	s := string(b)
	if len(s) > 240 {
		return s[:240]
	}
	return s
}
