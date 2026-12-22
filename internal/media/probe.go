package media

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dualsub/internal/mkv"
	"dualsub/internal/subtitle"
)

var videoExt = map[string]bool{
	".mkv": true, ".webm": true, ".mp4": true, ".m4v": true, ".mov": true,
}

func IsVideo(path string) bool {
	return videoExt[strings.ToLower(filepath.Ext(path))]
}

func Probe(path string) (subtitle.ProbeResult, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mkv", ".webm":
		return mkv.Probe(path)
	default:
		return probeWithFFprobe(path)
	}
}

func probeWithFFprobe(path string) (subtitle.ProbeResult, error) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		return subtitle.ProbeResult{}, fmt.Errorf("处理 %s 需要系统已安装 ffprobe", filepath.Ext(path))
	}
	st, err := os.Stat(path)
	if err != nil {
		return subtitle.ProbeResult{}, err
	}
	cmd := exec.Command(ffprobe, "-v", "error", "-print_format", "json", "-show_streams", "-show_format", path)
	out, err := cmd.Output()
	if err != nil {
		return subtitle.ProbeResult{}, fmt.Errorf("ffprobe 失败: %w", err)
	}
	return parseFFprobeJSON(path, st.Size(), out)
}
