package online

import (
	"encoding/json"
	"mime"
	"path/filepath"
	"strings"
)

func jsonUnmarshal(b []byte, dest any) error {
	return json.Unmarshal(b, dest)
}

func filenameFromDisposition(v string) string {
	if v == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(v)
	if err != nil {
		return ""
	}
	name := params["filename"]
	if name == "" {
		name = params["filename*"]
	}
	return filepath.Base(strings.TrimSpace(name))
}
