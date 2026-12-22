package server

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dualsub/internal/media"
)

type Entry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir"`
	Video bool   `json:"video"`
	Size  int64  `json:"size"`
}

func (s *Server) resolve(p string) (string, error) {
	if p == "" {
		if len(s.roots) == 0 {
			return "", fmt.Errorf("未配置可访问目录")
		}
		return s.roots[0], nil
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	for _, root := range s.roots {
		if abs == root || strings.HasPrefix(abs, root+string(os.PathSeparator)) {
			return abs, nil
		}
	}
	return "", fmt.Errorf("路径超出允许范围")
}

func listDir(path string) ([]Entry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(path, name)
		info, err := e.Info()
		if err != nil {
			continue
		}
		item := Entry{
			Name:  name,
			Path:  full,
			Dir:   e.IsDir(),
			Video: !e.IsDir() && media.IsVideo(full),
			Size:  info.Size(),
		}
		lower := strings.ToLower(name)
		if item.Dir || item.Video || strings.HasSuffix(lower, ".srt") || strings.HasSuffix(lower, ".ass") {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}
