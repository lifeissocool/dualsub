package online

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var assrtHosts = []string{"https://api.assrt.net", "https://api.makedie.me"}

// api.makedie.me is Assrt's official backup host, but it currently presents the
// *.assrt.net certificate. Keep the backup hostname (SNI api.makedie.me) so
// networks that block api.assrt.net can still connect, and accept that
// certificate only when it verifies for api.assrt.net.
var assrtMirrorClient = &http.Client{
	Timeout: 45 * time.Second,
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			VerifyConnection:   verifyAssrtMirrorCert,
		},
	},
}

func verifyAssrtMirrorCert(cs tls.ConnectionState) error {
	if len(cs.PeerCertificates) == 0 {
		return fmt.Errorf("Assrt 备用域名没有返回证书")
	}
	intermediates := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		intermediates.AddCert(c)
	}
	leaf := cs.PeerCertificates[0]
	var last error
	for _, name := range []string{"api.makedie.me", "api.assrt.net", "assrt.net"} {
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: name, Intermediates: intermediates}); err == nil {
			return nil
		} else {
			last = err
		}
	}
	if last == nil {
		return fmt.Errorf("Assrt 备用域名证书无效")
	}
	return last
}

func assrtCertMismatch(err error) bool {
	var host x509.HostnameError
	return errors.As(err, &host)
}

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

type flexInt int

func (v *flexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" || string(b) == `""` {
		*v = 0
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*v = 0
			return nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		*v = flexInt(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*v = flexInt(n)
	return nil
}

type assrtSub struct {
	ID          flexInt `json:"id"`
	FileID      string  `json:"fileid"`
	NativeName  string  `json:"native_name"`
	VideoName   string  `json:"videoname"`
	Title       string  `json:"m_title"`
	Subtype     string  `json:"subtype"`
	MSubtype    string  `json:"m_subtype"`
	ReleaseSite string  `json:"release_site"`
	MRelease    string  `json:"m_rl_name"`
	DownCount   flexInt `json:"down_count"`
	VoteScore   flexInt `json:"vote_score"`
	URL         string  `json:"url"`
	FileName    string  `json:"filename"`
	MLang       string  `json:"m_lang"`
	Lang        struct {
		Desc     string          `json:"desc"`
		LangList map[string]bool `json:"langlist"`
	} `json:"lang"`
	FileList []struct {
		URL  string `json:"url"`
		Name string `json:"f"`
	} `json:"filelist"`
}

func (s assrtSub) id() string {
	if s.ID > 0 {
		return strconv.Itoa(int(s.ID))
	}
	return strings.TrimSpace(s.FileID)
}

func (s assrtSub) title() string {
	return firstNonEmpty(s.NativeName, s.Title, s.VideoName)
}

func (s assrtSub) format() string {
	if s.MSubtype != "" {
		return s.MSubtype
	}
	return s.Subtype
}

func (s assrtSub) language() string {
	if s.Lang.Desc != "" {
		return s.Lang.Desc
	}
	return strings.ReplaceAll(s.MLang, "&nbsp;", " ")
}

func (s assrtSub) bilingual() bool {
	lang := s.language()
	return strings.Contains(lang, "双语") || s.Lang.LangList["langdou"] || strings.Contains(s.MLang, "双语")
}

func searchAssrt(ctx context.Context, cfg Config, parsed ParsedName) ([]Candidate, error) {
	if cfg.AssrtToken == "" {
		return nil, fmt.Errorf("未配置 Assrt Token")
	}
	q := parsed.Query
	if len([]rune(q)) < 3 {
		q = firstNonEmpty(parsed.FileName, parsed.Raw)
	}
	path := "/v1/sub/search?q=" + url.QueryEscape(q) + "&cnt=15&no_muxer=1"
	var resp assrtSearchResp
	if err := assrtJSON(ctx, cfg.AssrtToken, path, &resp); err != nil {
		return nil, err
	}
	if resp.Status != 0 {
		return nil, fmt.Errorf("Assrt 搜索失败: %s", firstNonEmpty(resp.Errmsg, strconv.Itoa(resp.Status)))
	}
	out := make([]Candidate, 0, len(resp.Sub.Subs))
	for _, s := range resp.Sub.Subs {
		id := s.id()
		if id == "" || isBitmapSubtype(s.format()) || isBitmapSubtype(s.Subtype) {
			continue
		}
		out = append(out, Candidate{
			Provider:  "assrt",
			ID:        id,
			Title:     s.title(),
			Release:   firstNonEmpty(s.VideoName, s.ReleaseSite, s.MRelease),
			Language:  s.language(),
			Format:    s.format(),
			Downloads: int(s.DownCount),
			Bilingual: s.bilingual(),
		})
	}
	return out, nil
}

const assrtMaxFiles = 80

func fetchAssrt(ctx context.Context, cfg Config, id, dir string) ([]FileChoice, error) {
	path := "/v1/sub/detail?id=" + url.QueryEscape(id)
	var resp assrtDetailResp
	if err := assrtJSON(ctx, cfg.AssrtToken, path, &resp); err != nil {
		return nil, err
	}
	if resp.Status != 0 || len(resp.Sub.Subs) == 0 {
		return nil, fmt.Errorf("Assrt 未返回字幕详情")
	}
	sub := resp.Sub.Subs[0]
	var archiveErr error
	if sub.URL != "" {
		raw, _, err := downloadBytes(ctx, sub.URL, nil)
		if err == nil {
			files, err := ExtractSubtitles(raw, sub.FileName, dir)
			if err == nil {
				return files, nil
			}
			archiveErr = err
		} else {
			archiveErr = err
		}
	}
	var out []FileChoice
	for _, f := range sub.FileList {
		if len(out) >= assrtMaxFiles {
			break
		}
		if f.URL == "" || !IsSubtitleName(f.Name) {
			continue
		}
		data, _, err := downloadBytes(ctx, f.URL, nil)
		if err != nil {
			continue
		}
		if err := addFile(dir, f.Name, data, &out); err != nil {
			return nil, err
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	if archiveErr != nil {
		return nil, archiveErr
	}
	return nil, fmt.Errorf("Assrt 没有可用下载地址")
}

func assrtJSON(ctx context.Context, token, path string, dest any) error {
	var last error
	for _, host := range assrtHosts {
		err := assrtJSONHost(ctx, httpClient, token, host, path, dest)
		if err == nil {
			return nil
		}
		last = err
		if host == "https://api.makedie.me" && assrtCertMismatch(err) {
			if err = assrtJSONHost(ctx, assrtMirrorClient, token, host, path, dest); err == nil {
				return nil
			}
			last = err
		}
	}
	if last == nil {
		return fmt.Errorf("Assrt 请求失败")
	}
	return last
}

func assrtJSONHost(ctx context.Context, client *http.Client, token, host, path string, dest any) error {
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequest(http.MethodGet, host+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		body, _, err := doBytesStatusWith(ctx, client, req)
		if err == nil {
			if dest == nil {
				return nil
			}
			if err := jsonUnmarshal(body, dest); err != nil {
				return fmt.Errorf("解析响应失败: %w", err)
			}
			return nil
		}
		last = redactSecret(err, token)
		if !transientNetErr(err) {
			break
		}
	}
	return last
}

func transientNetErr(err error) bool {
	if err == nil {
		return false
	}
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return true
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "eof") || strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe") || strings.Contains(msg, "timeout") {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func redactSecret(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), secret, "****")
	if msg == err.Error() {
		return err
	}
	return fmt.Errorf("%s", msg)
}

func isBitmapSubtype(s string) bool {
	n := strings.ToLower(s)
	return strings.Contains(n, "vobsub") || strings.Contains(n, "pgs") || strings.Contains(n, "sup")
}
