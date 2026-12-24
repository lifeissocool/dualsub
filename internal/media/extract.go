package media

import (
	"context"
	"path/filepath"
	"strings"

	"dualsub/internal/mkv"
	"dualsub/internal/subtitle"
)

// ExtractTracks probes the video and extracts the given text subtitle tracks.
// onProgress receives a 0..1 fraction.
func ExtractTracks(ctx context.Context, path string, tracks []int, onProgress func(float64)) (map[int][]subtitle.Cue, error) {
	probe, err := ProbeContext(ctx, path)
	if err != nil {
		return nil, err
	}
	for _, n := range tracks {
		tr := findTrack(probe.Tracks, n)
		if tr == nil {
			return nil, errString("找不到字幕轨")
		}
		if !tr.Text {
			return nil, errString("图形字幕无法提取为文本")
		}
	}
	return extractSubtitles(ctx, path, probe, tracks, func(p FileProgress) {
		if onProgress != nil && p.Total > 0 {
			onProgress(float64(p.Read) / float64(p.Total))
		}
	})
}

func extractSubtitles(ctx context.Context, path string, probe subtitle.ProbeResult, streamIndexes []int, onProgress func(FileProgress)) (map[int][]subtitle.Cue, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".mkv" || ext == ".webm" {
		cues, err := extractMKVNative(ctx, path, probe, streamIndexes, onProgress)
		if err == nil {
			return cues, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return extractWithFFmpeg(ctx, path, streamIndexes, probe.Duration, onProgress)
}

func extractMKVNative(ctx context.Context, path string, probe subtitle.ProbeResult, streamIndexes []int, onProgress func(FileProgress)) (map[int][]subtitle.Cue, error) {
	info, err := mkv.Open(path)
	if err != nil {
		return nil, err
	}
	mapped, err := mapStreamIndexes(probe, info)
	if err != nil {
		return nil, err
	}
	trackNumbers := make([]int, 0, len(streamIndexes))
	for _, idx := range streamIndexes {
		track, ok := mapped[idx]
		if !ok {
			return nil, errString("无法把字幕流对应到 MKV 轨道")
		}
		trackNumbers = append(trackNumbers, track)
	}
	raw, _, err := mkv.Extract(ctx, path, trackNumbers, func(read, total int64) {
		if onProgress != nil {
			onProgress(FileProgress{Phase: "extract", Read: read, Total: total, Message: "正在提取字幕"})
		}
	})
	if err != nil {
		return nil, err
	}
	out := make(map[int][]subtitle.Cue, len(streamIndexes))
	for _, idx := range streamIndexes {
		track := mapped[idx]
		codec := info.TrackCodec(track)
		if tr := findTrack(probe.Tracks, idx); tr != nil && tr.Codec != "" {
			codec = tr.Codec
		}
		cues := subtitle.CuesFromTrack(codec, raw[track])
		if len(cues) == 0 {
			return nil, errString("提取到的字幕为空")
		}
		out[idx] = cues
	}
	return out, nil
}

func mapStreamIndexes(probe subtitle.ProbeResult, info *mkv.FileInfo) (map[int]int, error) {
	order := info.SubtitleOrder()
	if len(order) != len(probe.Tracks) {
		return nil, errString("字幕轨数量与容器不一致")
	}
	mapped := make(map[int]int, len(order))
	for i, tr := range probe.Tracks {
		mapped[tr.Number] = order[i]
	}
	return mapped, nil
}

type constError string

func (e constError) Error() string { return string(e) }

func errString(s string) error { return constError(s) }
