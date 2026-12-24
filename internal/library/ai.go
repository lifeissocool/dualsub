package library

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

var aiHTTP = &http.Client{Timeout: 180 * time.Second}

func (c AIConfig) ready() error {
	if c.BaseURL == "" || c.Model == "" {
		return fmt.Errorf("请先在「设置 → AI 翻译」里填写接口地址和模型")
	}
	if c.APIKey == "" && !strings.Contains(c.BaseURL, "localhost") && !strings.Contains(c.BaseURL, "127.0.0.1") {
		return fmt.Errorf("请先在「设置 → AI 翻译」里填写 API Key")
	}
	return nil
}

func chat(ctx context.Context, cfg AIConfig, system, user string) (string, error) {
	if err := cfg.ready(); err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]any{
		"model":       cfg.Model,
		"temperature": cfg.Temperature,
		"messages":    []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}},
	})
	url := cfg.BaseURL
	if !strings.HasSuffix(url, "/chat/completions") {
		url += "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := aiHTTP.Do(req)
	if err != nil {
		return "", redactKey(fmt.Errorf("请求 AI 接口失败: %w", err), cfg.APIKey)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out struct {
		Choices []struct {
			Message chatMsg `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return "", redactKey(fmt.Errorf("AI 接口返回 %d: %s", resp.StatusCode, msg), cfg.APIKey)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("AI 接口没有返回内容")
	}
	return out.Choices[0].Message.Content, nil
}

func redactKey(err error, key string) error {
	if err == nil || key == "" {
		return err
	}
	return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), key, "****"))
}

func TestAI(ctx context.Context, cfg AIConfig) (string, error) {
	reply, err := chat(ctx, cfg, "You are a helpful assistant.", "Reply with the single word OK.")
	if err != nil {
		return "", err
	}
	reply = strings.TrimSpace(reply)
	if r := []rune(reply); len(r) > 60 {
		reply = string(r[:60])
	}
	return reply, nil
}

func targetName(lang string) string {
	switch lang {
	case "zh":
		return "简体中文"
	case "zh-tw":
		return "繁體中文（台灣用語）"
	}
	if info, ok := commonLang(lang); ok {
		return info.Label + "（" + info.English + "）"
	}
	return "English"
}

const translateSystem = `你是资深影视字幕译者。把用户提供的编号字幕逐条翻译成%s。
要求：
1. 口语化、简洁，符合字幕阅读习惯，不要添加解释；
2. 人名、地名、组织名等必须遵循术语表；
3. 编号一一对应，不得合并、拆分或遗漏，原文为空就输出空字符串；
4. 只输出一个 JSON 对象，键为编号字符串、值为译文，例如 {"1":"……","2":"……"}，不要输出任何其他内容。`

var jsonObjRe = regexp.MustCompile(`(?s)\{.*\}`)
var jsonArrRe = regexp.MustCompile(`(?s)\[.*\]`)

type translator struct {
	lib      *Library
	cfg      AIConfig
	to       string
	glossary [][2]string
}

func (t *translator) glossaryText() string {
	if len(t.glossary) == 0 {
		return ""
	}
	var b strings.Builder
	for _, g := range t.glossary {
		b.WriteString(g[0] + " => " + g[1] + "\n")
	}
	return b.String()
}

// translate returns one translation per input line; progress gets (done, total) lines.
func (t *translator) translate(ctx context.Context, lines []string, progress func(done, total int)) ([]string, error) {
	out := make([]string, len(lines))
	size := t.cfg.BatchSize
	type batch struct{ start, end int }
	var batches []batch
	for i := 0; i < len(lines); i += size {
		end := i + size
		if end > len(lines) {
			end = len(lines)
		}
		batches = append(batches, batch{i, end})
	}
	gloss := t.glossaryText()
	var mu sync.Mutex
	done := 0
	var firstErr error
	sem := make(chan struct{}, t.cfg.Concurrency)
	var wg sync.WaitGroup
	for _, b := range batches {
		b := b
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			mu.Lock()
			failed := firstErr != nil
			mu.Unlock()
			if failed || ctx.Err() != nil {
				return
			}
			ctxStart := b.start - 4
			if ctxStart < 0 {
				ctxStart = 0
			}
			res, err := t.batch(ctx, lines[ctxStart:b.start], lines[b.start:b.end], gloss)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			copy(out[b.start:b.end], res)
			done += b.end - b.start
			if progress != nil {
				progress(done, len(lines))
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

func (t *translator) batch(ctx context.Context, before, lines []string, gloss string) ([]string, error) {
	h := sha1.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s", t.cfg.Model, t.to, gloss, strings.Join(before, "\n"), strings.Join(lines, "\n"))
	key := hex.EncodeToString(h.Sum(nil))
	var cached string
	if err := t.lib.db.QueryRow("SELECT value FROM ai_cache WHERE key=?", key).Scan(&cached); err == nil {
		var res []string
		if json.Unmarshal([]byte(cached), &res) == nil && len(res) == len(lines) {
			return res, nil
		}
	}
	var user strings.Builder
	if gloss != "" {
		user.WriteString("术语表：\n" + gloss + "\n")
	}
	if len(before) > 0 {
		user.WriteString("上文（仅供理解语境，不要翻译）：\n")
		for _, s := range before {
			user.WriteString("- " + s + "\n")
		}
		user.WriteString("\n")
	}
	user.WriteString("需要翻译的字幕：\n")
	for i, s := range lines {
		user.WriteString(strconv.Itoa(i+1) + ". " + s + "\n")
	}
	system := fmt.Sprintf(translateSystem, targetName(t.to))
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		reply, err := chat(ctx, t.cfg, system, user.String())
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		m := jsonObjRe.FindString(reply)
		var obj map[string]any
		if m == "" || json.Unmarshal([]byte(m), &obj) != nil {
			lastErr = fmt.Errorf("AI 返回的不是 JSON")
			continue
		}
		res := make([]string, len(lines))
		missing := 0
		for i := range lines {
			v, ok := obj[strconv.Itoa(i+1)]
			s, _ := v.(string)
			if !ok || (strings.TrimSpace(s) == "" && strings.TrimSpace(lines[i]) != "") {
				missing++
			}
			res[i] = strings.TrimSpace(s)
		}
		if missing > len(lines)/10 && attempt < 2 {
			lastErr = fmt.Errorf("AI 漏译了 %d 条", missing)
			continue
		}
		raw, _ := json.Marshal(res)
		_, _ = t.lib.db.Exec("INSERT OR REPLACE INTO ai_cache(key, value, created_at) VALUES(?,?,?)", key, string(raw), now())
		return res, nil
	}
	return nil, lastErr
}

const glossarySystem = `你是影视字幕术语整理助手。从给出的字幕中找出需要统一译法的专有名词（人名、地名、组织、特殊名词），最多 40 个。
只输出 JSON 数组，例如 [{"src":"Hopper","dst":"霍珀"}]。src 为原文写法，dst 为%s译名。不要输出其他内容。`

func autoGlossary(ctx context.Context, cfg AIConfig, lines []string, to string) ([][2]string, error) {
	var b strings.Builder
	for _, s := range lines {
		if b.Len() > 8000 {
			break
		}
		b.WriteString(s + "\n")
	}
	reply, err := chat(ctx, cfg, fmt.Sprintf(glossarySystem, targetName(to)), b.String())
	if err != nil {
		return nil, err
	}
	m := jsonArrRe.FindString(reply)
	var items []struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	}
	if m == "" || json.Unmarshal([]byte(m), &items) != nil {
		return nil, fmt.Errorf("术语提取结果无法解析")
	}
	var out [][2]string
	for _, it := range items {
		if strings.TrimSpace(it.Src) != "" && strings.TrimSpace(it.Dst) != "" {
			out = append(out, [2]string{strings.TrimSpace(it.Src), strings.TrimSpace(it.Dst)})
		}
	}
	return out, nil
}

// ---- glossary storage ----

type GlossaryItem struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
}

func (l *Library) Glossary(workID int64) ([]GlossaryItem, error) {
	rows, err := l.db.Query("SELECT src, dst FROM glossaries WHERE work_id=? ORDER BY id", workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GlossaryItem{}
	for rows.Next() {
		var g GlossaryItem
		if err := rows.Scan(&g.Src, &g.Dst); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (l *Library) SaveGlossary(workID int64, items []GlossaryItem) error {
	if _, err := l.getWork(workID); err != nil {
		return err
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM glossaries WHERE work_id=?", workID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, it := range items {
		src, dst := strings.TrimSpace(it.Src), strings.TrimSpace(it.Dst)
		if src == "" || dst == "" || seen[strings.ToLower(src)] {
			continue
		}
		seen[strings.ToLower(src)] = true
		if _, err := tx.Exec("INSERT INTO glossaries(work_id, src, dst) VALUES(?,?,?)", workID, src, dst); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (l *Library) glossaryPairs(workID int64) [][2]string {
	items, _ := l.Glossary(workID)
	out := make([][2]string, 0, len(items))
	for _, it := range items {
		out = append(out, [2]string{it.Src, it.Dst})
	}
	return out
}
