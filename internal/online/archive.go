package online

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func ExtractSubtitles(raw []byte, filename, destDir string) ([]FileChoice, error) {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return nil, err
	}
	name := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(name, ".zip") || isZip(raw):
		return extractZip(raw, destDir)
	case strings.HasSuffix(name, ".rar") || isRar(raw):
		return extractWithTool(raw, destDir, filename, "rar")
	case strings.HasSuffix(name, ".7z") || is7z(raw):
		return extractWithTool(raw, destDir, filename, "7z")
	default:
		if !looksLikeSubtitle(raw) && !IsSubtitleName(filename) {
			return nil, fmt.Errorf("下载内容不是可识别的字幕文件")
		}
		outName := filename
		if outName == "" || !IsSubtitleName(outName) {
			outName = "subtitle.srt"
		}
		path := filepath.Join(destDir, filepath.Base(outName))
		if err := os.WriteFile(path, raw, 0644); err != nil {
			return nil, err
		}
		return []FileChoice{{Name: filepath.Base(path), Path: path}}, nil
	}
}

func extractZip(raw []byte, destDir string) ([]FileChoice, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("无法打开 zip: %w", err)
	}
	var out []FileChoice
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		if !IsSubtitleName(f.Name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 8<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		base := filepath.Base(f.Name)
		path := filepath.Join(destDir, base)
		if err := os.WriteFile(path, data, 0644); err != nil {
			return nil, err
		}
		out = append(out, FileChoice{Name: base, Path: path})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("压缩包里没有找到文本字幕")
	}
	return out, nil
}

func extractWithTool(raw []byte, destDir, filename, kind string) ([]FileChoice, error) {
	tool := ""
	for _, cand := range []string{"7z", "7za", "unar"} {
		if p, err := exec.LookPath(cand); err == nil {
			tool = p
			break
		}
	}
	if tool == "" {
		return nil, fmt.Errorf("压缩包是 %s，当前环境无法解压。请改选 zip/srt 结果，或安装 7z", kind)
	}
	src := filepath.Join(destDir, "archive."+kind)
	if err := os.WriteFile(src, raw, 0644); err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if strings.Contains(filepath.Base(tool), "unar") {
		cmd = exec.Command(tool, "-o", destDir, src)
	} else {
		cmd = exec.Command(tool, "x", "-y", "-o"+destDir, src)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("解压失败: %s", strings.TrimSpace(string(out)))
	}
	var files []FileChoice
	_ = filepath.Walk(destDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if IsSubtitleName(path) {
			files = append(files, FileChoice{Name: info.Name(), Path: path})
		}
		return nil
	})
	if len(files) == 0 {
		return nil, fmt.Errorf("压缩包里没有找到文本字幕")
	}
	_ = filename
	return files, nil
}

func isZip(b []byte) bool { return len(b) >= 4 && b[0] == 'P' && b[1] == 'K' }
func isRar(b []byte) bool { return len(b) >= 4 && string(b[:4]) == "Rar!" }
func is7z(b []byte) bool {
	return len(b) >= 6 && b[0] == 0x37 && b[1] == 0x7A && b[2] == 0xBC && b[3] == 0xAF
}
