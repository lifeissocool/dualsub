package online

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func Fetch(ctx context.Context, cfg Config, cand Candidate) (Fetched, error) {
	if cached, ok := lookupFetch(cand); ok {
		return cached, nil
	}
	dir, err := os.MkdirTemp("", "dualsub-online-*")
	if err != nil {
		return Fetched{}, err
	}
	files, err := fetchInto(ctx, cfg, cand, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return Fetched{}, err
	}
	fetched := Fetched{Dir: dir, Files: files}
	rememberFetch(cand, fetched)
	return fetched, nil
}

func fetchInto(ctx context.Context, cfg Config, cand Candidate, dir string) ([]FileChoice, error) {
	var (
		raw  []byte
		name string
		err  error
	)
	switch cand.Provider {
	case "assrt":
		return fetchAssrt(ctx, cfg, cand.ID, dir)
	case "opensubtitles":
		raw, name, err = downloadOpenSubtitles(ctx, cfg, firstNonEmpty(cand.FileID, cand.ID))
	case "subdl":
		raw, name, err = downloadSubdl(ctx, cfg, cand)
	case "shooter":
		raw, name, err = downloadShooter(ctx, cand)
	default:
		return nil, fmt.Errorf("未知字幕源 %s", cand.Provider)
	}
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = cand.Release
	}
	return ExtractSubtitles(raw, name, dir)
}

func ChooseFile(files []FileChoice, prefer string, video ParsedName) (FileChoice, error) {
	if len(files) == 0 {
		return FileChoice{}, fmt.Errorf("没有可用字幕文件")
	}
	if prefer != "" {
		for _, f := range files {
			if f.Name == prefer || f.Path == prefer {
				return f, nil
			}
		}
		return FileChoice{}, fmt.Errorf("字幕包里找不到 %s", prefer)
	}
	if len(files) == 1 {
		return files[0], nil
	}
	metas := DescribeFiles(files, video)
	if video.TV && video.Episode > 0 && metas[0].Match != MatchEpisode {
		return FileChoice{}, fmt.Errorf("字幕包里没有 S%02dE%02d，请手动选择文件", video.Season, video.Episode)
	}
	for _, f := range files {
		if f.Name == metas[0].Name {
			return f, nil
		}
	}
	return files[0], nil
}

func LoadCues(path string) ([]byte, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return raw, DecodeText(raw), nil
}

var suffixRe = regexp.MustCompile(`[^\p{L}\p{N}_-]+`)

func SavePath(videoPath, suffix, subName string) string {
	base := strings.TrimSuffix(videoPath, filepath.Ext(videoPath))
	ext := strings.ToLower(filepath.Ext(subName))
	if ext == "" || ext == ".txt" {
		ext = ".srt"
	}
	suffix = strings.Trim(suffixRe.ReplaceAllString(strings.TrimSpace(suffix), "-"), "-")
	if suffix == "" {
		return base + ext
	}
	return base + "." + suffix + ext
}

func SaveFile(choice FileChoice, target string) error {
	_, text, err := LoadCues(choice.Path)
	if err != nil {
		return err
	}
	return os.WriteFile(target, []byte(text), 0644)
}

func Cleanup(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

func SafeBase(name string) string {
	return filepath.Base(name)
}
