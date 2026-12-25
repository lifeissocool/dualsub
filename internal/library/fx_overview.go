package library

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"dualsub/internal/job"
)

const (
	fxOverviewMaxLine  = 36    // runes kept per cue in the overview input
	fxOverviewMaxInput = 20000 // runes of transcript sent for the overview
	fxOverviewMaxScene = 16
)

const fxOverviewFixed = `只输出一个 JSON 对象：
{"genre":"科幻惊悚","tone":"整体基调一句话","scenes":[{"from":"00:00","to":"03:50","mood":"suspense","summary":"这一段发生了什么、情绪如何"}],"direction":"给特效导演的整体建议"}

- mood 只能取 calm / suspense / comedy / action / romance / sad / variety。
- scenes 按时间顺序覆盖整集，时间写 mm:ss（超过一小时写 h:mm:ss）。
- 只输出 JSON 对象本身，不要任何解释或代码块标记。`

// fxNeedsOverview: a single batch already sees the whole episode, so the extra call only pays off with several.
func fxNeedsOverview(ranges [][2]int) bool { return len(ranges) > 1 }

func fxOverviewInput(lines []fxAILine) string {
	stride := 1
	total := 0
	for _, l := range lines {
		total += min(utf8.RuneCountInString(l.Pri), fxOverviewMaxLine) + 8
	}
	if total > fxOverviewMaxInput {
		stride = (total + fxOverviewMaxInput - 1) / fxOverviewMaxInput
	}
	var b strings.Builder
	for i := 0; i < len(lines); i += stride {
		text := lines[i].Pri
		if r := []rune(text); len(r) > fxOverviewMaxLine {
			text = string(r[:fxOverviewMaxLine]) + "…"
		}
		if text == "" {
			continue
		}
		fmt.Fprintf(&b, "[%s] %s\n", fxClock(lines[i].StartMs), text)
	}
	return b.String()
}

func fxOverviewKey(model, input string) string {
	h := sha1.Sum([]byte("fxov2\n" + model + "\n" + input))
	return "fxov:" + hex.EncodeToString(h[:])
}

type fxOverview struct {
	Genre  string `json:"genre"`
	Tone   string `json:"tone"`
	Scenes []struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Mood    string `json:"mood"`
		Summary string `json:"summary"`
	} `json:"scenes"`
	Direction string `json:"direction"`
}

// render turns the overview into the prompt block shared by every batch of the episode.
func (o fxOverview) render() string {
	var b strings.Builder
	b.WriteString("剧集概览：\n")
	if o.Genre != "" || o.Tone != "" {
		fmt.Fprintf(&b, "类型：%s；基调：%s\n", singleLine(o.Genre), singleLine(o.Tone))
	}
	if len(o.Scenes) > 0 {
		b.WriteString("分场景：\n")
		for i, sc := range o.Scenes {
			if i >= fxOverviewMaxScene {
				break
			}
			mood := strings.ToLower(strings.TrimSpace(sc.Mood))
			if !fxMoods[mood] {
				mood = "?"
			}
			fmt.Fprintf(&b, "- %s–%s %s：%s\n", singleLine(sc.From), singleLine(sc.To), mood, singleLine(sc.Summary))
		}
	}
	if o.Direction != "" {
		fmt.Fprintf(&b, "特效方向：%s\n", singleLine(o.Direction))
	}
	b.WriteString("\n")
	return b.String()
}

func parseFxOverview(reply string) (fxOverview, error) {
	trim := strings.TrimSpace(reply)
	start, end := strings.Index(trim, "{"), strings.LastIndex(trim, "}")
	if start < 0 || end <= start {
		return fxOverview{}, fmt.Errorf("AI 未返回 JSON")
	}
	var o fxOverview
	if err := json.Unmarshal([]byte(trim[start:end+1]), &o); err != nil {
		return fxOverview{}, err
	}
	if len(o.Scenes) == 0 && o.Genre == "" {
		return fxOverview{}, fmt.Errorf("概览为空")
	}
	return o, nil
}

// cachedFxOverview returns the cached overview block for these lines ("" and false when there is none).
func (l *Library) cachedFxOverview(ai AIConfig, lines []fxAILine) (string, bool) {
	var v string
	if err := l.db.QueryRow("SELECT value FROM ai_cache WHERE key=?", fxOverviewKey(ai.fxOverviewCacheModel(), fxOverviewInput(lines))).Scan(&v); err != nil {
		return "", false
	}
	return v, true
}

// fxEpisodeOverview asks the model once per episode for a scene-by-scene outline; every batch prompt then
// carries it so the director sees where the batch sits in the story. Failure only costs the extra context.
func (l *Library) fxEpisodeOverview(ctx context.Context, aiCfg AIConfig, workTitle string, lines []fxAILine) string {
	if v, ok := l.cachedFxOverview(aiCfg, lines); ok {
		job.Logf(ctx, job.LogDebug, "剧集概览命中缓存")
		return v
	}
	input := fxOverviewInput(lines)
	var user strings.Builder
	if workTitle != "" {
		fmt.Fprintf(&user, "作品：%s\n\n", workTitle)
	}
	user.WriteString("台词：\n")
	user.WriteString(input)
	for attempt := 0; attempt < 2; attempt++ {
		reply, err := chatWith(ctx, aiCfg, aiCfg.systemPrompt(PromptFxOverview, ""), user.String(), chatOpts{JSON: true, MaxTokens: 2000})
		if err != nil {
			job.Logf(ctx, job.LogWarn, "剧集概览请求失败，本集不带概览：%v", err)
			return ""
		}
		o, err := parseFxOverview(reply)
		if err != nil {
			job.Logf(ctx, job.LogWarn, "剧集概览第 %d 次解析失败：%v。回复开头：%s", attempt+1, err, logSnippet(reply))
			continue
		}
		text := o.render()
		_, _ = l.db.Exec("INSERT OR REPLACE INTO ai_cache(key, value, created_at) VALUES(?,?,?)", fxOverviewKey(aiCfg.fxOverviewCacheModel(), input), text, now())
		job.Logf(ctx, job.LogInfo, "剧集概览：%s，%d 个场景", firstNonEmptyStr(singleLine(o.Genre), "类型未知"), len(o.Scenes))
		return text
	}
	return ""
}
