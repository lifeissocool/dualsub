package online

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const maxArchiveDepth = 2

func ExtractSubtitles(raw []byte, filename, destDir string) ([]FileChoice, error) {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return nil, err
	}
	var out []FileChoice
	if err := extractInto(raw, filename, destDir, 0, &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("压缩包里没有找到文本字幕")
	}
	return out, nil
}

func extractInto(raw []byte, filename, destDir string, depth int, out *[]FileChoice) error {
	switch archiveKind(raw, filename) {
	case "zip":
		return extractZip(raw, destDir, depth, out)
	case "rar", "7z":
		return extractWithTool(raw, destDir, archiveKind(raw, filename), depth, out)
	}
	if !looksLikeSubtitle(raw) {
		if depth == 0 {
			return fmt.Errorf("下载内容不是可识别的字幕文件")
		}
		return nil
	}
	outName := filepath.Base(filename)
	if outName == "" || outName == "." || !IsSubtitleName(outName) {
		outName = "subtitle.srt"
	}
	return addFile(destDir, outName, raw, out)
}

func archiveKind(raw []byte, filename string) string {
	switch {
	case isZip(raw):
		return "zip"
	case isRar(raw):
		return "rar"
	case is7z(raw):
		return "7z"
	}
	name := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(name, ".zip"):
		return "zip"
	case strings.HasSuffix(name, ".rar"):
		return "rar"
	case strings.HasSuffix(name, ".7z"):
		return "7z"
	}
	return ""
}

func extractZip(raw []byte, destDir string, depth int, out *[]FileChoice) error {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("无法打开 zip: %w", err)
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		name := zipEntryName(f)
		nested := isArchiveName(name)
		if !nested && !IsSubtitleName(name) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		rc.Close()
		if err != nil {
			continue
		}
		if nested {
			if depth < maxArchiveDepth {
				_ = extractInto(data, name, destDir, depth+1, out)
			}
			continue
		}
		if err := addFile(destDir, filepath.Base(name), data, out); err != nil {
			return err
		}
	}
	return nil
}

func zipEntryName(f *zip.File) string {
	name := f.Name
	if !utf8.ValidString(name) {
		if s, ok := decodeWith(simplifiedchinese.GBK.NewDecoder(), []byte(name)); ok {
			name = s
		}
	}
	return strings.ReplaceAll(name, "\\", "/")
}

func archiveTool() string {
	for _, cand := range []string{"bsdtar", "7z", "7zz", "7za", "unar"} {
		if p, err := exec.LookPath(cand); err == nil {
			return p
		}
	}
	return ""
}

func extractWithTool(raw []byte, destDir, kind string, depth int, out *[]FileChoice) error {
	tool := archiveTool()
	if tool == "" {
		return fmt.Errorf("压缩包是 %s 格式，当前环境缺少解压工具（bsdtar 或 7z）", kind)
	}
	work, err := os.MkdirTemp(destDir, ".unpack-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "archive."+kind)
	if err := os.WriteFile(src, raw, 0644); err != nil {
		return err
	}
	unpack := filepath.Join(work, "x")
	if err := os.MkdirAll(unpack, 0755); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch base := filepath.Base(tool); {
	case strings.HasPrefix(base, "bsdtar"):
		cmd = exec.Command(tool, "-xf", src, "-C", unpack)
	case strings.HasPrefix(base, "unar"):
		cmd = exec.Command(tool, "-q", "-o", unpack, src)
	default:
		cmd = exec.Command(tool, "x", "-y", "-o"+unpack, src)
	}
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("解压失败: %s", strings.TrimSpace(string(msg)))
	}
	return filepath.Walk(unpack, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		name := info.Name()
		if isArchiveName(name) {
			if depth < maxArchiveDepth {
				if data, err := os.ReadFile(path); err == nil {
					_ = extractInto(data, name, destDir, depth+1, out)
				}
			}
			return nil
		}
		if !IsSubtitleName(name) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		return addFile(destDir, name, data, out)
	})
}

func addFile(destDir, name string, data []byte, out *[]FileChoice) error {
	if strings.EqualFold(filepath.Ext(name), ".txt") && !looksLikeSubtitle(data) {
		return nil
	}
	base := uniqueName(destDir, filepath.Base(name))
	path := filepath.Join(destDir, base)
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	*out = append(*out, FileChoice{Name: base, Path: path})
	return nil
}

func uniqueName(dir, name string) string {
	if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		cand := stem + " (" + strconv.Itoa(i) + ")" + ext
		if _, err := os.Stat(filepath.Join(dir, cand)); os.IsNotExist(err) {
			return cand
		}
	}
}

func isArchiveName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".rar", ".7z":
		return true
	}
	return false
}

func isZip(b []byte) bool { return len(b) >= 4 && b[0] == 'P' && b[1] == 'K' && b[2] == 3 && b[3] == 4 }
func isRar(b []byte) bool { return len(b) >= 4 && string(b[:4]) == "Rar!" }
func is7z(b []byte) bool {
	return len(b) >= 6 && b[0] == 0x37 && b[1] == 0x7A && b[2] == 0xBC && b[3] == 0xAF
}
