package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AccuratePreview describes whether the player-style libass preview can run.
type AccuratePreview struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Warning   string `json:"warning,omitempty"`
}

const (
	clipMinHeight = 720
	clipMaxWidth  = 1920
	clipCacheVer  = "frame-v1"
	animCacheVer  = "anim-v1"
	clipCacheTTL  = 48 * time.Hour
	animMaxFPS    = 12
	animMinFPS    = 4
	animMaxSpanMs = 8000
	animMaxFrames = 36
)

var (
	accurateOnce sync.Once
	accurateOK   bool
	accurateWhy  string
	accurateWarn string
	renderSlot   = make(chan struct{}, 1)
	cacheSweep   sync.Mutex
	lastSweep    time.Time
)

func accuratePreview() AccuratePreview {
	ok, reason, warn := libassReady()
	return AccuratePreview{Available: ok, Reason: reason, Warning: warn}
}

func libassReady() (bool, string, string) {
	accurateOnce.Do(func() {
		ffmpeg, err := exec.LookPath("ffmpeg")
		if err != nil {
			accurateWhy = "没有找到 ffmpeg，播放器效果预览需要它"
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-filters").CombinedOutput()
		if err != nil {
			accurateWhy = "无法检查 ffmpeg 是否支持字幕渲染"
			return
		}
		text := string(out)
		if !strings.Contains(text, " ass ") || !strings.Contains(text, " subtitles ") {
			accurateWhy = "当前 ffmpeg 没有 libass，无法按播放器效果渲染"
			return
		}
		accurateOK = true
		if !cjkFontReady() {
			accurateWarn = "系统里没有中文字体，播放器效果里的中文可能显示为方框"
		}
	})
	return accurateOK, accurateWhy, accurateWarn
}

func cjkFontReady() bool {
	fc, err := exec.LookPath("fc-list")
	if err != nil {
		return true // 没有 fontconfig 时不额外判断，交给 libass
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, fc, ":lang=zh").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}

// RenderAnim burns a short libass animation and returns a cached APNG path.
// It is used for time-based effects such as typewriter and fades. The episode is not decoded.
func (l *Library) RenderAnim(ctx context.Context, id int64, path string, fromMs, toMs int64, fps int) (string, error) {
	ok, reason, _ := libassReady()
	if !ok {
		return "", fmt.Errorf("%s", reason)
	}
	t, err := l.resolveRender(id, path)
	if err != nil {
		return "", err
	}
	if subtitleExt(t.path) == "" {
		return "", fmt.Errorf("不是字幕文件：%s", filepath.Base(t.path))
	}
	fromMs, toMs, fps = clampAnimRange(fromMs, toMs, fps)
	cache := filepath.Join(l.configDir, "preview")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", fmt.Errorf("无法写入预览缓存")
	}
	l.sweepPreviewCache(cache)
	dst := filepath.Join(cache, animKey(t, fromMs, toMs, fps)+".apng")
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, nil
	}

	select {
	case renderSlot <- struct{}{}:
		defer func() { <-renderSlot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, nil
	}

	tmp, err := os.CreateTemp(cache, "anim-*.apng")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	if err := burnAnim(ctx, t, fromMs, toMs, fps, tmpName); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func clampAnimRange(fromMs, toMs int64, fps int) (int64, int64, int) {
	if fromMs < 0 {
		fromMs = 0
	}
	if fps < animMinFPS {
		fps = animMinFPS
	}
	if fps > animMaxFPS {
		fps = animMaxFPS
	}
	if toMs < fromMs+80 {
		toMs = fromMs + 80
	}
	if toMs-fromMs > animMaxSpanMs {
		toMs = fromMs + animMaxSpanMs
	}
	span := toMs - fromMs
	if span > 0 && int(span)*fps/1000 > animMaxFrames {
		fps = animMaxFrames * 1000 / int(span)
		if fps < animMinFPS {
			fps = animMinFPS
		}
	}
	return fromMs, toMs, fps
}

func animKey(t renderTarget, fromMs, toMs int64, fps int) string {
	w, h := previewCanvas(t.path)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%s\n%d\n%d\n%d\n%d\n%dx%d", animCacheVer, t.path, fileStamp(t.path), fromMs, toMs, fps, w, h)))
	return hex.EncodeToString(sum[:16])
}

// RenderFrame burns one subtitle moment with libass and returns a cached PNG path.
func (l *Library) RenderFrame(ctx context.Context, id int64, path string, atMs int64) (string, error) {
	ok, reason, _ := libassReady()
	if !ok {
		return "", fmt.Errorf("%s", reason)
	}
	t, err := l.resolveRender(id, path)
	if err != nil {
		return "", err
	}
	if subtitleExt(t.path) == "" {
		return "", fmt.Errorf("不是字幕文件：%s", filepath.Base(t.path))
	}
	if atMs < 0 {
		atMs = 0
	}
	cache := filepath.Join(l.configDir, "preview")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", fmt.Errorf("无法写入预览缓存")
	}
	l.sweepPreviewCache(cache)
	dst := filepath.Join(cache, frameKey(t, atMs)+".png")
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, nil
	}

	select {
	case renderSlot <- struct{}{}:
		defer func() { <-renderSlot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, nil
	}

	tmp, err := os.CreateTemp(cache, "frame-*.png")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	if err := burnFrame(ctx, t, atMs, tmpName); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func frameKey(t renderTarget, atMs int64) string {
	w, h := previewCanvas(t.path)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%s\n%d\n%d\n%dx%d", clipCacheVer, t.path, fileStamp(t.path), atMs, w, h)))
	return hex.EncodeToString(sum[:16])
}

func (l *Library) sweepPreviewCache(dir string) {
	cacheSweep.Lock()
	defer cacheSweep.Unlock()
	if time.Since(lastSweep) < time.Hour {
		return
	}
	lastSweep = time.Now()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cut := time.Now().Add(-clipCacheTTL)
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".png") && !strings.HasSuffix(e.Name(), ".apng") && !strings.HasSuffix(e.Name(), ".mp4") && !strings.HasSuffix(e.Name(), ".jpg")) {
			continue
		}
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cut) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func burnFrame(ctx context.Context, t renderTarget, atMs int64, dst string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("没有找到 ffmpeg")
	}
	at := float64(atMs) / 1000
	filter := subtitleFilter(t.path)
	cw, ch := previewCanvas(t.path)
	// One still frame is enough to inspect the cue. The episode video is not decoded,
	// and no preview video is encoded.
	args := []string{
		"-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi",
		"-i", fmt.Sprintf("color=c=0x10141a:s=%dx%d:d=0.04", cw, ch),
		"-vf", fmt.Sprintf("setpts=PTS+%.3f/TB,%s", at, filter),
		"-frames:v", "1",
		dst,
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 240 {
			msg = msg[len(msg)-240:]
		}
		return fmt.Errorf("渲染预览失败：%s", msg)
	}
	st, err := os.Stat(dst)
	if err != nil || st.Size() == 0 {
		return fmt.Errorf("渲染预览没有生成画面")
	}
	return nil
}

func burnAnim(ctx context.Context, t renderTarget, fromMs, toMs int64, fps int, dst string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("没有找到 ffmpeg")
	}
	from := float64(fromMs) / 1000
	// Include one extra frame so the last tween state is visible, then the image holds.
	dur := float64(toMs-fromMs)/1000 + 1/float64(fps)
	filter := subtitleFilter(t.path)
	cw, ch := previewCanvas(t.path)
	args := []string{
		"-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi",
		"-i", fmt.Sprintf("color=c=0x10141a:s=%dx%d:d=%.3f:r=%d", cw, ch, dur, fps),
		"-vf", fmt.Sprintf("setpts=PTS+%.3f/TB,%s", from, filter),
		"-plays", "1",
		"-f", "apng",
		dst,
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 240 {
			msg = msg[len(msg)-240:]
		}
		return fmt.Errorf("渲染预览失败：%s", msg)
	}
	st, err := os.Stat(dst)
	if err != nil || st.Size() == 0 {
		return fmt.Errorf("渲染预览没有生成画面")
	}
	return nil
}

func previewCanvas(subPath string) (int, int) {
	w, h := subtitlePlayRes(subPath)
	if w < 16 || h < 16 {
		w, h = 1280, 720
	}
	if h < clipMinHeight {
		w = w * clipMinHeight / h
		h = clipMinHeight
	}
	if w > clipMaxWidth {
		h = h * clipMaxWidth / w
		w = clipMaxWidth
	}
	w -= w % 2
	h -= h % 2
	if w < 16 {
		w = 16
	}
	if h < 16 {
		h = 16
	}
	return w, h
}

func subtitlePlayRes(path string) (int, int) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".ass" && ext != ".ssa" {
		return 0, 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	text := string(raw)
	if len(text) > 8192 {
		text = text[:8192]
	}
	var w, h int
	for _, line := range strings.Split(text, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "playresx":
			w, _ = strconv.Atoi(strings.TrimSpace(val))
		case "playresy":
			h, _ = strconv.Atoi(strings.TrimSpace(val))
		}
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return w, h
}

func subtitleFilter(path string) string {
	esc := escapeFilterPath(path)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ass", ".ssa":
		return "ass=" + esc
	default:
		return "subtitles=" + esc
	}
}

// escapeFilterPath escapes a path for an ffmpeg filter argument.
func escapeFilterPath(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch r {
		case '\\', ':', '\'', '[', ']', ',', '=':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
