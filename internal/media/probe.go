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

func lookFFprobe() (string, error) {
	return exec.LookPath("ffprobe")
}

func lookFFmpeg() (string, error) {
	return exec.LookPath("ffmpeg")
}

const probeTimeout = 45 * time.Second

// videoExt is the set of containers the library scan, folder browser and batch
// processor treat as videos. MKV and WebM use the native subtitle extractor;
// the others are probed and extracted with ffprobe/ffmpeg.
var videoExt = map[string]bool{
	".mkv": true, ".webm": true, ".mp4": true, ".m4v": true, ".mov": true,
	".avi": true, ".ts": true, ".m2ts": true, ".mts": true,
	".wmv": true, ".asf": true, ".flv": true, ".f4v": true,
	".rm": true, ".rmvb": true,
	".mpg": true, ".mpeg": true, ".vob": true, ".3gp": true, ".ogv": true,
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
	st, err := os.Stat(path)
	if err != nil {
		return subtitle.ProbeResult{}, err
	}
	if ffprobe, err := lookFFprobe(); err == nil {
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
		return parseFFprobeJSON(path, st.Size(), out)
	}
	ffmpeg, err := lookFFmpeg()
	if err != nil {
		return subtitle.ProbeResult{}, fmt.Errorf("扫描字幕轨需要系统已安装 ffprobe 或 ffmpeg")
	}
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", path)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return subtitle.ProbeResult{}, fmt.Errorf("扫描超时或已取消")
	}
	// ffmpeg -i exits non-zero because no output file is specified; stream info is still on stderr/stdout.
	_ = err
	return parseFFmpegInfo(path, st.Size(), string(out)), nil
}

func stderrOf(err error) []byte {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.Stderr
	}
	return nil
}
