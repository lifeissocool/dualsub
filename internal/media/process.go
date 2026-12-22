package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dualsub/internal/mkv"
	"dualsub/internal/subtitle"
)

type Options struct {
	PrimaryLang    string
	SecondaryLang  string
	PrimaryTrack   int
	SecondaryTrack int
	SkipExisting   bool
	ForceTracks    bool
}

type FileProgress struct {
	Phase   string
	Read    int64
	Total   int64
	Message string
}

type Result struct {
	Input   string `json:"input"`
	Output  string `json:"output"`
	Skipped bool   `json:"skipped"`
	Message string `json:"message"`
}

func ProcessFile(ctx context.Context, path string, opt Options, onProgress func(FileProgress)) (Result, error) {
	if opt.PrimaryLang == "" {
		opt.PrimaryLang = "chs"
	}
	if opt.SecondaryLang == "" {
		opt.SecondaryLang = "eng"
	}
	probe, err := Probe(path)
	if err != nil {
		return Result{}, err
	}

	primary, secondary, alreadyDual, err := resolveTracks(probe, opt)
	if err != nil {
		return Result{}, err
	}

	out := outputPath(path, opt, primary, secondary, alreadyDual)
	if opt.SkipExisting {
		if _, err := os.Stat(out); err == nil {
			return Result{Input: path, Output: out, Skipped: true, Message: "已存在，跳过"}, nil
		}
	}

	if onProgress != nil {
		onProgress(FileProgress{Phase: "extract", Total: probe.Size, Message: "正在提取字幕"})
	}

	var primaryCues, secondaryCues []subtitle.Cue
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".mkv" || ext == ".webm" {
		nums := []int{primary.Number}
		if !alreadyDual && secondary != nil {
			nums = append(nums, secondary.Number)
		}
		cues, _, err := mkv.Extract(path, nums, func(read, total int64) {
			if onProgress != nil {
				onProgress(FileProgress{Phase: "extract", Read: read, Total: total, Message: "正在提取字幕"})
			}
			select {
			case <-ctx.Done():
			default:
			}
		})
		if err != nil {
			return Result{}, err
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		primaryCues = subtitle.CuesFromTrack(primary.Codec, cues[primary.Number])
		if !alreadyDual && secondary != nil {
			secondaryCues = subtitle.CuesFromTrack(secondary.Codec, cues[secondary.Number])
		}
	} else {
		primaryCues, err = extractWithFFmpeg(ctx, path, primary.Number)
		if err != nil {
			return Result{}, err
		}
		if !alreadyDual && secondary != nil {
			secondaryCues, err = extractWithFFmpeg(ctx, path, secondary.Number)
			if err != nil {
				return Result{}, err
			}
		}
	}

	if onProgress != nil {
		onProgress(FileProgress{Phase: "merge", Read: probe.Size, Total: probe.Size, Message: "正在生成字幕"})
	}

	final := primaryCues
	if !alreadyDual {
		if len(primaryCues) == 0 || len(secondaryCues) == 0 {
			return Result{}, fmt.Errorf("提取到的字幕为空")
		}
		final = subtitle.Merge(primaryCues, secondaryCues)
	} else if len(primaryCues) == 0 {
		return Result{}, fmt.Errorf("提取到的字幕为空")
	}

	if err := subtitle.WriteSRT(out, final); err != nil {
		return Result{}, err
	}
	return Result{Input: path, Output: out, Message: "完成"}, nil
}

func resolveTracks(probe subtitle.ProbeResult, opt Options) (*subtitle.Track, *subtitle.Track, bool, error) {
	if opt.ForceTracks {
		p := findTrack(probe.Tracks, opt.PrimaryTrack)
		if p == nil {
			return nil, nil, false, fmt.Errorf("找不到主字幕轨 %d", opt.PrimaryTrack)
		}
		if !p.Text {
			return nil, nil, false, fmt.Errorf("主字幕轨不是文本字幕")
		}
		if opt.SecondaryTrack == 0 || opt.SecondaryTrack == opt.PrimaryTrack {
			return p, nil, true, nil
		}
		s := findTrack(probe.Tracks, opt.SecondaryTrack)
		if s == nil {
			return nil, nil, false, fmt.Errorf("找不到副字幕轨 %d", opt.SecondaryTrack)
		}
		if !s.Text {
			return nil, nil, false, fmt.Errorf("副字幕轨不是文本字幕")
		}
		return p, s, false, nil
	}

	sug := subtitle.Suggest(probe.Tracks, opt.PrimaryLang, opt.SecondaryLang)
	if sug.Primary == nil {
		return nil, nil, false, fmt.Errorf("%s", sug.Reason)
	}
	if sug.AlreadyDual {
		return sug.Primary, nil, true, nil
	}
	if sug.Secondary == nil {
		return nil, nil, false, fmt.Errorf("%s", sug.Reason)
	}
	return sug.Primary, sug.Secondary, false, nil
}

func findTrack(tracks []subtitle.Track, number int) *subtitle.Track {
	for i := range tracks {
		if tracks[i].Number == number {
			return &tracks[i]
		}
	}
	return nil
}

func outputPath(path string, opt Options, primary, secondary *subtitle.Track, alreadyDual bool) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	c1 := subtitle.OutputCode(opt.PrimaryLang)
	c2 := subtitle.OutputCode(opt.SecondaryLang)
	if alreadyDual {
		return base + "." + c1 + "-" + c2 + ".srt"
	}
	if opt.ForceTracks {
		c1 = subtitle.SanitizeFileToken(primary.Language)
		if c1 == "chi" {
			c1 = "chs"
		}
		c2 = subtitle.SanitizeFileToken(secondary.Language)
	}
	return base + "." + c1 + "-" + c2 + ".srt"
}

func extractWithFFmpeg(ctx context.Context, path string, streamIndex int) ([]subtitle.Cue, error) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("处理该格式需要系统已安装 ffmpeg")
	}
	tmp, err := os.CreateTemp("", "dualsub-*.srt")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-i", path, "-map", fmt.Sprintf("0:%d", streamIndex), "-c:s", "srt", "-y", tmpName)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg 提取失败: %s", strings.TrimSpace(string(out)))
	}
	return subtitle.LoadSRT(tmpName)
}

func CollectVideos(paths []string, recursive bool) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !IsVideo(p) || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			add(p)
			continue
		}
		if recursive {
			err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() {
					add(path)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			continue
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			add(filepath.Join(p, e.Name()))
		}
	}
	return out, nil
}
