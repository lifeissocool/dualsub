package online

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

func DecodeText(raw []byte) string {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return string(raw[3:])
	}
	if len(raw) >= 2 && ((raw[0] == 0xFF && raw[1] == 0xFE) || (raw[0] == 0xFE && raw[1] == 0xFF)) {
		decoded, _, err := transform.Bytes(unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder(), raw)
		if err == nil {
			return string(decoded)
		}
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	if s, ok := decodeWith(simplifiedchinese.GBK.NewDecoder(), raw); ok {
		return s
	}
	if s, ok := decodeWith(traditionalchinese.Big5.NewDecoder(), raw); ok {
		return s
	}
	return string(raw)
}

func decodeWith(dec transform.Transformer, raw []byte) (string, bool) {
	out, _, err := transform.Bytes(dec, raw)
	if err != nil || !utf8.Valid(out) {
		return "", false
	}
	return string(out), true
}

func IsSubtitleName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".srt", ".ass", ".ssa", ".vtt", ".txt":
		return true
	}
	return false
}

func looksLikeSubtitle(raw []byte) bool {
	text := DecodeText(raw)
	return strings.Contains(text, "-->") || strings.Contains(strings.ToLower(text), "[script info]") || bytes.Contains(raw, []byte("Dialogue:"))
}
