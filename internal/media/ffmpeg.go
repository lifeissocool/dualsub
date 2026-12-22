package media

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"dualsub/internal/subtitle"
)

func extractWithFFmpeg(ctx context.Context, path string, streamIndexes []int, duration float64, onProgress func(FileProgress)) (map[int][]subtitle.Cue, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("提取字幕需要系统已安装 ffmpeg")
	}
	if len(streamIndexes) == 0 {
		return nil, fmt.Errorf("没有要提取的字幕轨")
	}

	tmpNames := make([]string, len(streamIndexes))
	defer func() {
		for _, name := range tmpNames {
			if name != "" {
				_ = os.Remove(name)
			}
		}
	}()

	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-i", path}
	for i, idx := range streamIndexes {
		tmp, err := os.CreateTemp("", "dualsub-*.srt")
		if err != nil {
			return nil, err
		}
		tmpNames[i] = tmp.Name()
		tmp.Close()
		args = append(args, "-map", fmt.Sprintf("0:%d", idx), "-c:s", "srt", "-y", tmpNames[i])
	}

	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	errCh := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(stderr)
		errCh <- b
	}()
	go watchFFmpegProgress(stdout, duration, onProgress)

	waitErr := cmd.Wait()
	errOut := strings.TrimSpace(string(<-errCh))
	if waitErr != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errOut == "" {
			errOut = waitErr.Error()
		}
		return nil, fmt.Errorf("ffmpeg 提取失败: %s", errOut)
	}

	out := make(map[int][]subtitle.Cue, len(streamIndexes))
	for i, idx := range streamIndexes {
		cues, err := subtitle.LoadSRT(tmpNames[i])
		if err != nil {
			return nil, err
		}
		out[idx] = normalizeExtracted(cues)
	}
	if onProgress != nil {
		onProgress(FileProgress{Phase: "extract", Read: 1, Total: 1, Message: "正在提取字幕"})
	}
	return out, nil
}

func watchFFmpegProgress(r io.Reader, duration float64, onProgress func(FileProgress)) {
	if onProgress == nil {
		_, _ = io.Copy(io.Discard, r)
		return
	}
	sc := bufio.NewScanner(r)
	var last float64
	for sc.Scan() {
		line := sc.Text()
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		var sec float64
		switch key {
		case "out_time_us":
			us, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				continue
			}
			sec = float64(us) / 1e6
		case "out_time_ms":
			// ffmpeg 把微秒放在 out_time_ms 里。
			us, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				continue
			}
			sec = float64(us) / 1e6
		default:
			continue
		}
		if duration > 0 {
			frac := sec / duration
			if frac < 0 {
				frac = 0
			}
			if frac > 0.99 {
				frac = 0.99
			}
			if frac-last < 0.005 && frac < 0.99 {
				continue
			}
			last = frac
			onProgress(FileProgress{Phase: "extract", Read: int64(frac * 1000), Total: 1000, Message: "正在提取字幕"})
		}
	}
}

func normalizeExtracted(cues []subtitle.Cue) []subtitle.Cue {
	out := make([]subtitle.Cue, 0, len(cues))
	for _, c := range cues {
		c.Text = subtitle.NormalizeText(c.Text)
		if c.Text == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}
