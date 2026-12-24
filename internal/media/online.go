package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

type OnlineOptions struct {
	PrimaryLang   string
	SecondaryLang string
	SkipExisting  bool
	Style         subtitle.Style
	Primary       online.Pick
	Secondary     online.Pick
}

func ProcessOnline(ctx context.Context, path string, opt OnlineOptions, cfg online.Config, lookup func(provider, id string) (online.Candidate, bool), onProgress func(FileProgress)) (Result, error) {
	if opt.PrimaryLang == "" {
		opt.PrimaryLang = "chs"
	}
	if opt.SecondaryLang == "" {
		opt.SecondaryLang = "eng"
	}
	opt.Style = opt.Style.Normalize()
	out := outputPath(path, Options{PrimaryLang: opt.PrimaryLang, SecondaryLang: opt.SecondaryLang, Style: opt.Style}, nil, nil, true)
	if opt.SkipExisting {
		if _, err := os.Stat(out); err == nil {
			return Result{Input: path, Output: out, Skipped: true, Message: "已存在，跳过"}, nil
		}
	}

	if onProgress != nil {
		onProgress(FileProgress{Phase: "download", Total: 1000, Message: "正在准备字幕"})
	}

	primaryCues, primaryCleanup, err := loadPick(ctx, path, opt.Primary, cfg, lookup, onProgress)
	if primaryCleanup != nil {
		defer primaryCleanup()
	}
	if err != nil {
		return Result{}, err
	}
	if len(primaryCues) == 0 {
		return Result{}, fmt.Errorf("主字幕为空")
	}

	final := subtitle.StyleSingle(primaryCues)
	if opt.Secondary.Kind != "" && opt.Secondary.Kind != "none" {
		secondaryCues, secondaryCleanup, err := loadPick(ctx, path, opt.Secondary, cfg, lookup, onProgress)
		if secondaryCleanup != nil {
			defer secondaryCleanup()
		}
		if err != nil {
			return Result{}, err
		}
		if len(secondaryCues) == 0 {
			return Result{}, fmt.Errorf("副字幕为空")
		}
		final = subtitle.MergeStyled(primaryCues, secondaryCues, opt.Style)
	}

	if onProgress != nil {
		onProgress(FileProgress{Phase: "merge", Read: 1000, Total: 1000, Message: "正在生成字幕"})
	}
	if err := subtitle.WriteStyled(out, final, opt.Style); err != nil {
		return Result{}, err
	}
	return Result{Input: path, Output: out, Message: "完成"}, nil
}

func loadPick(ctx context.Context, videoPath string, pick online.Pick, cfg online.Config, lookup func(provider, id string) (online.Candidate, bool), onProgress func(FileProgress)) ([]subtitle.Cue, func(), error) {
	switch pick.Kind {
	case "embedded":
		probe, err := ProbeContext(ctx, videoPath)
		if err != nil {
			return nil, nil, err
		}
		tr := findTrack(probe.Tracks, pick.Track)
		if tr == nil {
			return nil, nil, fmt.Errorf("找不到字幕轨 %d", pick.Track)
		}
		if !tr.Text {
			return nil, nil, fmt.Errorf("轨道 %d 不是文本字幕", pick.Track)
		}
		cues, err := extractSubtitles(ctx, videoPath, probe, []int{pick.Track}, onProgress)
		if err != nil {
			return nil, nil, err
		}
		return subtitle.ShiftCues(cues[pick.Track], pick.OffsetMs), nil, nil
	case "online":
		cand, ok := lookup(pick.Provider, pick.ID)
		if !ok {
			cand = online.Candidate{Provider: pick.Provider, ID: pick.ID}
		}
		if onProgress != nil {
			onProgress(FileProgress{Phase: "download", Read: 300, Total: 1000, Message: "正在下载字幕"})
		}
		fetched, err := online.Fetch(ctx, cfg, cand)
		if err != nil {
			return nil, nil, err
		}
		cleanup := func() {}
		choice, err := online.ChooseFile(fetched.Files, pick.File, online.ParseName(filepath.Base(videoPath)))
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		_, text, err := online.LoadCues(choice.Path)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		cues := subtitle.ParseSubtitle(choice.Name, text)
		if len(cues) == 0 {
			cleanup()
			return nil, nil, fmt.Errorf("下载的字幕无法解析: %s", choice.Name)
		}
		return subtitle.ShiftCues(cues, pick.OffsetMs), cleanup, nil
	default:
		return nil, nil, fmt.Errorf("请选择主字幕来源")
	}
}
