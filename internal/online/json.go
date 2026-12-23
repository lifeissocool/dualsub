package online

import (
	"bytes"
	"encoding/json"
	"mime"
	"path/filepath"
	"strconv"
	"strings"
)

type flexFloat float64

func (v *flexFloat) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" || string(b) == `""` {
		*v = 0
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*v = 0
			return nil
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		*v = flexFloat(n)
		return nil
	}
	var n float64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*v = flexFloat(n)
	return nil
}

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
