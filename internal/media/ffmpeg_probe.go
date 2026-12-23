package media

import (
	"regexp"
	"strconv"
	"strings"

	"dualsub/internal/subtitle"
)

var (
	ffmpegDurationRe = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
	ffmpegStreamRe   = regexp.MustCompile(`Stream #0:(\d+)(?:\[[^\]]+\])?(?:\(([^)]*)\))?: Subtitle:\s*([^\s,]+)(.*)`)
	ffmpegTitleRe    = regexp.MustCompile(`(?i)^\s*(title|handler_name)\s*:\s*(.+)$`)
)

func parseFFmpegInfo(path string, size int64, raw string) subtitle.ProbeResult {
	res := subtitle.ProbeResult{
		Path:   path,
		Size:   size,
		Tracks: []subtitle.Track{},
	}
	if m := ffmpegDurationRe.FindStringSubmatch(raw); m != nil {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		res.Duration = float64(h*3600+min*60) + sec
	}
	lines := strings.Split(raw, "\n")
	var current *subtitle.Track
	flush := func() {
		if current != nil {
			res.Tracks = append(res.Tracks, *current)
			current = nil
		}
	}
	for _, line := range lines {
		if m := ffmpegStreamRe.FindStringSubmatch(line); m != nil {
			flush()
			idx, _ := strconv.Atoi(m[1])
			lang := strings.ToLower(strings.TrimSpace(m[2]))
			if lang == "" {
				lang = "und"
			}
			codec := strings.ToLower(m[3])
			flags := strings.ToLower(m[4])
			current = &subtitle.Track{
				Number:   idx,
				Language: lang,
				Codec:    ffCodecToMKV(codec),
				Default:  strings.Contains(flags, "default"),
				Forced:   strings.Contains(flags, "forced"),
				Text:     isTextFF(codec),
				Bitmap:   isBitmapFF(codec),
			}
			continue
		}
		if current != nil {
			if strings.Contains(line, "Stream #") {
				flush()
				continue
			}
			if m := ffmpegTitleRe.FindStringSubmatch(line); m != nil && current.Name == "" {
				current.Name = strings.TrimSpace(m[2])
			}
		}
	}
	flush()
	return res
}
