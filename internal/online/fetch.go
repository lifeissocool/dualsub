package online

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func Fetch(ctx context.Context, cfg Config, cand Candidate) (Fetched, error) {
	if cached, ok := lookupFetch(cand); ok {
		return cached, nil
	}
	var (
		raw  []byte
		name string
		err  error
	)
	switch cand.Provider {
	case "assrt":
		raw, name, err = downloadAssrt(ctx, cfg, cand.ID)
	case "opensubtitles":
		raw, name, err = downloadOpenSubtitles(ctx, cfg, firstNonEmpty(cand.FileID, cand.ID))
	case "subdl":
		raw, name, err = downloadSubdl(ctx, cfg, cand)
	case "shooter":
		raw, name, err = downloadShooter(ctx, cand)
	default:
		return Fetched{}, fmt.Errorf("未知字幕源 %s", cand.Provider)
	}
	if err != nil {
		return Fetched{}, err
	}
	dir, err := os.MkdirTemp("", "dualsub-online-*")
	if err != nil {
		return Fetched{}, err
	}
	if name == "" {
		name = cand.Release
	}
	files, err := ExtractSubtitles(raw, name, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return Fetched{}, err
	}
	fetched := Fetched{Dir: dir, Files: files}
	rememberFetch(cand, fetched)
	return fetched, nil
}

func ChooseFile(files []FileChoice, prefer string) (FileChoice, error) {
	if len(files) == 0 {
		return FileChoice{}, fmt.Errorf("没有可用字幕文件")
	}
	if prefer != "" {
		for _, f := range files {
			if f.Name == prefer || f.Path == prefer {
				return f, nil
			}
		}
	}
	if len(files) == 1 {
		return files[0], nil
	}
	// Prefer srt over ass when user has not chosen.
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".srt") {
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

func Cleanup(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

func SafeBase(name string) string {
	return filepath.Base(name)
}
