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
	OnVideo   bool   `json:"onVideo"`
}

const (
	maxClipMs    = 8000
	minClipMs    = 400
	clipWidth    = 1280
	clipCacheTTL = 48 * time.Hour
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

func accuratePreview(onVideo bool) AccuratePreview {
	ok, reason, warn := libassReady()
	return AccuratePreview{Available: ok, Reason: reason, Warning: warn, OnVideo: onVideo}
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
		enc, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").CombinedOutput()
		if err != nil || !strings.Contains(string(enc), "libx264") {
			accurateWhy = "当前 ffmpeg 不能输出预览视频"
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

// RenderClip burns one cue with libass and returns a cached mp4 path.
func (l *Library) RenderClip(ctx context.Context, id int64, path string, startMs, endMs int64) (string, error) {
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
	startMs, endMs = clipWindow(startMs, endMs)
	cache := filepath.Join(l.configDir, "preview")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", fmt.Errorf("无法写入预览缓存")
	}
	l.sweepPreviewCache(cache)
	key := clipKey(t, startMs, endMs)
	dst := filepath.Join(cache, key+".mp4")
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

	tmp, err := os.CreateTemp(cache, "clip-*.mp4")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	if err := burnClip(ctx, t, startMs, endMs, tmpName); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func clipWindow(startMs, endMs int64) (int64, int64) {
	if startMs < 0 {
		startMs = 0
	}
	if endMs < startMs+minClipMs {
		endMs = startMs + minClipMs
	}
	if endMs-startMs > maxClipMs {
		endMs = startMs + maxClipMs
	}
	return startMs, endMs
}

func clipKey(t renderTarget, startMs, endMs int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%d\n%s\n%d\n%d\n%d", t.path, fileStamp(t.path), t.video, fileStamp(t.video), startMs, endMs)))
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
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mp4") {
			continue
		}
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cut) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func burnClip(ctx context.Context, t renderTarget, startMs, endMs int64, dst string) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("没有找到 ffmpeg")
	}
	start := float64(startMs) / 1000
	dur := float64(endMs-startMs) / 1000
	filter := subtitleFilter(t.path)
	video := t.video
	if video != "" {
		if d := mediaDuration(ctx, video); d > 0 && start >= d-0.05 {
			video = ""
		}
	}

	var args []string
	if video != "" {
		args = []string{
			"-hide_banner", "-nostdin", "-loglevel", "error", "-y",
			"-ss", fmt.Sprintf("%.3f", start),
			"-i", video,
			"-t", fmt.Sprintf("%.3f", dur),
			"-vf", fmt.Sprintf("setpts=PTS+%.3f/TB,scale=min(%d\\,iw):-2,%s", start, clipWidth, filter),
			"-an", "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
			"-movflags", "+faststart", dst,
		}
	} else {
		args = []string{
			"-hide_banner", "-nostdin", "-loglevel", "error", "-y",
			"-f", "lavfi",
			"-i", fmt.Sprintf("color=c=0x10141a:s=%dx720:r=24:d=%.3f", clipWidth, dur),
			"-vf", fmt.Sprintf("setpts=PTS+%.3f/TB,%s", start, filter),
			"-an", "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
			"-movflags", "+faststart", dst,
		}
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

func mediaDuration(ctx context.Context, path string) float64 {
	bin, err := exec.LookPath("ffprobe")
	if err != nil {
		return 0
	}
	out, err := exec.CommandContext(ctx, bin, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0
	}
	d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return d
}
