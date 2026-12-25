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
	neturl "net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"dualsub/internal/job"
)

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

var aiHTTP = &http.Client{Timeout: 180 * time.Second}

func (c AIConfig) ready() error {
	if c.BaseURL == "" || c.Model == "" {
		return fmt.Errorf("请先在「设置 → AI 配置」里填写接口地址和模型")
	}
	if c.APIKey == "" && !strings.Contains(c.BaseURL, "localhost") && !strings.Contains(c.BaseURL, "127.0.0.1") {
		return fmt.Errorf("请先在「设置 → AI 配置」里填写 API Key")
	}
	return nil
}

// forFx is the config used for AI subtitle effects: same endpoint, optionally a different model and concurrency.
func (c AIConfig) forFx() AIConfig {
	if c.FxModel != "" {
		c.Model = c.FxModel
	}
	if c.FxConcurrency > 0 {
		c.Concurrency = c.FxConcurrency
	}
	return c
}

// chatOpts are optional speed / robustness hints; endpoints that reject them are retried without them.
type chatOpts struct {
	JSON      bool // response_format json_object
	MaxTokens int
}

// plainEndpoints remembers base URL + model pairs that rejected the optional request fields.
var plainEndpoints sync.Map

// thinkingOffFields is the vendor-specific switch that turns off reasoning for hybrid thinking models.
func thinkingOffFields(baseURL string) map[string]any {
	u := strings.ToLower(baseURL)
	switch {
	case strings.Contains(u, "deepseek.com"), strings.Contains(u, "bigmodel.cn"), strings.Contains(u, "z.ai"):
		return map[string]any{"thinking": map[string]string{"type": "disabled"}}
	case strings.Contains(u, "api.openai.com"), strings.Contains(u, ":11434"), strings.Contains(u, "ollama"):
		return map[string]any{"reasoning_effort": "none"}
	default:
		return map[string]any{"enable_thinking": false}
	}
}

func chat(ctx context.Context, cfg AIConfig, system, user string) (string, error) {
	return chatWith(ctx, cfg, system, user, chatOpts{})
}

func chatWith(ctx context.Context, cfg AIConfig, system, user string, opts chatOpts) (string, error) {
	if err := cfg.ready(); err != nil {
		return "", err
	}
	payload := map[string]any{
		"model":       cfg.Model,
		"temperature": cfg.Temperature,
		"messages":    []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}},
	}
	if opts.MaxTokens > 0 {
		payload["max_tokens"] = opts.MaxTokens
	}
	promptChars := utf8.RuneCountInString(system) + utf8.RuneCountInString(user)
	endpointKey := cfg.BaseURL + "\n" + cfg.Model
	_, plain := plainEndpoints.Load(endpointKey)
	extras := !plain && (!cfg.Thinking || opts.JSON)
	if extras {
		withExtras := make(map[string]any, len(payload)+3)
		for k, v := range payload {
			withExtras[k] = v
		}
		if !cfg.Thinking {
			for k, v := range thinkingOffFields(cfg.BaseURL) {
				withExtras[k] = v
			}
		}
		if opts.JSON {
			withExtras["response_format"] = map[string]string{"type": "json_object"}
		}
		res, err := postChatLogged(ctx, cfg, withExtras, promptChars)
		if err == nil || (res.status != http.StatusBadRequest && res.status != http.StatusUnprocessableEntity) {
			return res.reply, err
		}
		job.Logf(ctx, job.LogWarn, "接口不接受可选参数（关闭思考 / JSON 输出），去掉后重试")
		res, err = postChatLogged(ctx, cfg, payload, promptChars)
		if err == nil {
			plainEndpoints.Store(endpointKey, true)
			job.Logf(ctx, job.LogWarn, "已记住：%s 之后不再发送可选参数", cfg.Model)
		}
		return res.reply, err
	}
	res, err := postChatLogged(ctx, cfg, payload, promptChars)
	return res.reply, err
}

type chatResult struct {
	reply           string
	status          int
	promptTokens    int
	outputTokens    int
	reasoningTokens int
	cachedTokens    int
	reasoningChars  int
}

// requestExtras describes the optional request fields for the developer log.
func requestExtras(payload map[string]any) string {
	var parts []string
	for _, k := range []string{"thinking", "enable_thinking", "reasoning_effort"} {
		if v, ok := payload[k]; ok {
			b, _ := json.Marshal(v)
			parts = append(parts, k+"="+string(b))
		}
	}
	if _, ok := payload["response_format"]; ok {
		parts = append(parts, "JSON 输出")
	}
	if v, ok := payload["max_tokens"]; ok {
		parts = append(parts, fmt.Sprintf("max_tokens=%v", v))
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, "，")
}

func postChatLogged(ctx context.Context, cfg AIConfig, payload map[string]any, promptChars int) (chatResult, error) {
	host := cfg.BaseURL
	if u, err := neturl.Parse(cfg.BaseURL); err == nil && u.Host != "" {
		host = u.Host
	}
	job.Logf(ctx, job.LogDebug, "AI 请求 → %s @ %s，提示 %d 字，参数：%s", cfg.Model, host, promptChars, requestExtras(payload))
	start := time.Now()
	res, err := postChat(ctx, cfg, payload)
	took := time.Since(start).Round(100 * time.Millisecond)
	if err != nil {
		level := job.LogError
		if ctx.Err() != nil {
			level = job.LogWarn
		}
		job.Logf(ctx, level, "AI 失败 ← %s，耗时 %s：%v", cfg.Model, took, err)
		return res, err
	}
	usage := "接口未返回用量"
	if res.promptTokens+res.outputTokens > 0 {
		usage = fmt.Sprintf("输入 %d tokens（缓存命中 %d），输出 %d tokens", res.promptTokens, res.cachedTokens, res.outputTokens)
		if res.reasoningTokens > 0 {
			usage += fmt.Sprintf("，其中思考 %d tokens", res.reasoningTokens)
		}
	}
	if res.reasoningChars > 0 {
		usage += fmt.Sprintf("，思考内容 %d 字", res.reasoningChars)
	}
	level := job.LogInfo
	if res.reasoningTokens > 0 || res.reasoningChars > 0 {
		level = job.LogWarn
	}
	job.Logf(ctx, level, "AI 响应 ← %s，耗时 %s，回复 %d 字，%s", cfg.Model, took, utf8.RuneCountInString(res.reply), usage)
	return res, nil
}

func postChat(ctx context.Context, cfg AIConfig, payload map[string]any) (chatResult, error) {
	body, _ := json.Marshal(payload)
	url := cfg.BaseURL
	if !strings.HasSuffix(url, "/chat/completions") {
		url += "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	resp, err := aiHTTP.Do(req)
	if err != nil {
		return chatResult{}, redactKey(fmt.Errorf("请求 AI 接口失败: %w", err), cfg.APIKey)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens        int `json:"prompt_tokens"`
			CompletionTokens    int `json:"completion_tokens"`
			PromptCacheHit      int `json:"prompt_cache_hit_tokens"`
			PromptTokensDetails struct {
				CachedTokens int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CompletionTokensDetails struct {
				ReasoningTokens int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	res := chatResult{status: resp.StatusCode}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return res, redactKey(fmt.Errorf("AI 接口返回 %d: %s", resp.StatusCode, msg), cfg.APIKey)
	}
	if len(out.Choices) == 0 {
		return res, fmt.Errorf("AI 接口没有返回内容")
	}
	res.reply = out.Choices[0].Message.Content
	res.reasoningChars = utf8.RuneCountInString(out.Choices[0].Message.ReasoningContent)
	res.promptTokens = out.Usage.PromptTokens
	res.outputTokens = out.Usage.CompletionTokens
	res.reasoningTokens = out.Usage.CompletionTokensDetails.ReasoningTokens
	res.cachedTokens = max(out.Usage.PromptCacheHit, out.Usage.PromptTokensDetails.CachedTokens)
	return res, nil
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
			job.Logf(ctx, job.LogDebug, "翻译批次（%d 条）命中缓存", len(lines))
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
			job.Logf(ctx, job.LogWarn, "第 %d 次尝试：回复不是 JSON，重试。回复开头：%s", attempt+1, logSnippet(reply))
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
			job.Logf(ctx, job.LogWarn, "第 %d 次尝试：漏译 %d/%d 条，重试", attempt+1, missing, len(lines))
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

// logSnippet shortens a model reply for the developer log.
func logSnippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return s
}
