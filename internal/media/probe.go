package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dualsub/internal/subtitle"
)

const probeTimeout = 45 * time.Second

var videoExt = map[string]bool{
	".mkv": true, ".webm": true, ".mp4": true, ".m4v": true, ".mov": true,
}

func IsVideo(path string) bool {
	return videoExt[strings.ToLower(filepath.Ext(path))]
}

func Probe(path string) (subtitle.ProbeResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return ProbeContext(ctx, path)
}

func ProbeContext(ctx context.Context, path string) (subtitle.ProbeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, probeTimeout)
		defer cancel()
	}
	return probeWithFFprobe(ctx, path)
}

func probeWithFFprobe(ctx context.Context, path string) (subtitle.ProbeResult, error) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		return subtitle.ProbeResult{}, fmt.Errorf("扫描字幕轨需要系统已安装 ffprobe")
	}
	st, err := os.Stat(path)
	if err != nil {
		return subtitle.ProbeResult{}, err
	}
	cmd := exec.CommandContext(ctx, ffprobe,
		"-v", "error",
		"-print_format", "json",
		"-show_streams",
		"-show_format",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return subtitle.ProbeResult{}, fmt.Errorf("扫描超时或已取消")
		}
		msg := strings.TrimSpace(string(stderrOf(err)))
		if msg == "" {
			msg = err.Error()
		}
		return subtitle.ProbeResult{}, fmt.Errorf("ffprobe 失败: %s", msg)
	}
	res, err := parseFFprobeJSON(path, st.Size(), out)
	if err != nil {
		return subtitle.ProbeResult{}, err
	}
	if len(res.Tracks) == 0 {
		return subtitle.ProbeResult{}, fmt.Errorf("未找到字幕轨")
	}
	return res, nil
}

func stderrOf(err error) []byte {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.Stderr
	}
	return nil
}
