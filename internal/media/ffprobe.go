package media

import (
	"encoding/json"
	"strconv"
	"strings"

	"dualsub/internal/subtitle"
)

type ffprobeDoc struct {
	Streams []ffStream `json:"streams"`
	Format  ffFormat   `json:"format"`
}

type ffFormat struct {
	Duration string `json:"duration"`
	Format   string `json:"format_name"`
}

type ffStream struct {
	Index     int               `json:"index"`
	CodecType string            `json:"codec_type"`
	CodecName string            `json:"codec_name"`
	Tags      map[string]string `json:"tags"`
}

func parseFFprobeJSON(path string, size int64, raw []byte) (subtitle.ProbeResult, error) {
	var doc ffprobeDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return subtitle.ProbeResult{}, err
	}
	res := subtitle.ProbeResult{
		Path:   path,
		Format: doc.Format.Format,
		Size:   size,
	}
	if d, err := strconv.ParseFloat(doc.Format.Duration, 64); err == nil {
		res.Duration = d
	}
	for _, s := range doc.Streams {
		if s.CodecType != "subtitle" {
			continue
		}
		lang := "und"
		name := ""
		if s.Tags != nil {
			if v := s.Tags["language"]; v != "" {
				lang = strings.ToLower(v)
			}
			if v := s.Tags["LANGUAGE"]; v != "" && lang == "und" {
				lang = strings.ToLower(v)
			}
			name = s.Tags["title"]
			if name == "" {
				name = s.Tags["TITLE"]
			}
		}
		codec := ffCodecToMKV(s.CodecName)
		tr := subtitle.Track{
			Number:   s.Index,
			Language: lang,
			Name:     name,
			Codec:    codec,
			Text:     isTextFF(s.CodecName),
			Bitmap:   isBitmapFF(s.CodecName),
		}
		res.Tracks = append(res.Tracks, tr)
	}
	return res, nil
}

func ffCodecToMKV(name string) string {
	switch strings.ToLower(name) {
	case "subrip", "srt", "mov_text":
		return "S_TEXT/UTF8"
	case "ass", "ssa":
		return "S_TEXT/ASS"
	case "webvtt":
		return "S_TEXT/WEBVTT"
	case "hdmv_pgs_subtitle":
		return "S_HDMV/PGS"
	case "dvd_subtitle":
		return "S_VOBSUB"
	default:
		return name
	}
}

func isTextFF(name string) bool {
	switch strings.ToLower(name) {
	case "subrip", "srt", "ass", "ssa", "webvtt", "mov_text", "text":
		return true
	}
	return false
}

func isBitmapFF(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "pgs") || strings.Contains(n, "dvd") || strings.Contains(n, "dvb")
}
