package library

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// fxFileRe matches effect subtitle stems:
// .fx, .fx.2, .fx.beside, .fx.variety-pop, .fx.variety-pop.2, .fx.variety-pop.beside
var fxFileRe = regexp.MustCompile(`(?i)\.fx(?:\.([a-z][a-z0-9]*(?:-[a-z0-9]+)*))?(?:\.\d+)?(?:\.beside)?$`)

func sanitizeFxSlug(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	var b strings.Builder
	prevDash := false
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" || slug == "beside" {
		return "custom"
	}
	return slug
}

// parseFxStem reports whether a filename stem is an effect subtitle and returns its preset slug.
// Legacy names such as .fx and .fx.2 have an empty slug. .beside is the library copy marker, not a preset.
func parseFxStem(stem string) (slug string, ok bool) {
	stem = strings.ToLower(strings.TrimSpace(stem))
	m := fxFileRe.FindStringSubmatch(stem)
	if m == nil {
		return "", false
	}
	slug = m[1]
	if slug == "beside" {
		slug = ""
	}
	return slug, true
}

func parseFxPath(path string) (slug string, ok bool) {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if ext == "" {
		return "", false
	}
	return parseFxStem(strings.TrimSuffix(base, ext))
}

func fxLabelIsFilename(label string) bool {
	lower := strings.ToLower(strings.TrimSpace(label))
	if lower == "" {
		return false
	}
	if strings.HasSuffix(lower, ".ass") || strings.HasSuffix(lower, ".ssa") || strings.HasSuffix(lower, ".srt") {
		return true
	}
	_, ok := parseFxStem(strings.TrimSuffix(lower, filepath.Ext(lower)))
	return ok && strings.Contains(lower, ".fx")
}

func (l *Library) fxDisplayName(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ""
	}
	if slug == "custom" {
		return "自定义特效"
	}
	if p, ok := l.getFxPreset(slug); ok && strings.TrimSpace(p.Name) != "" {
		return p.Name
	}
	return slug
}

// fxLabelForPath recovers the preset name from an effect subtitle filename.
func (l *Library) fxLabelForPath(path string) string {
	slug, ok := parseFxPath(path)
	if !ok {
		return ""
	}
	return l.fxDisplayName(slug)
}

// repairFxRecord restores origin and preset name after a scan replaced the label with a filename.
func (l *Library) repairFxRecord(s *Sub, path string) {
	slug, ok := parseFxPath(path)
	if !ok && s.LibPath != "" {
		slug, ok = parseFxPath(s.LibPath)
	}
	if !ok && s.BesidePath != "" {
		slug, ok = parseFxPath(s.BesidePath)
	}
	if !ok && s.Origin != "fx" {
		return
	}
	changed := false
	if ok && s.Origin != "fx" {
		s.Origin = "fx"
		changed = true
	}
	if s.Origin == "fx" && (s.Label == "" || fxLabelIsFilename(s.Label)) {
		name := l.fxDisplayName(slug)
		if name == "" && path != "" {
			name = l.fxLabelForPath(path)
		}
		if name != "" && s.Label != name {
			s.Label = name
			changed = true
		} else if name == "" && fxLabelIsFilename(s.Label) {
			s.Label = ""
			changed = true
		}
	}
	if changed && s.ID != 0 {
		_ = l.updateSubMeta(*s)
	}
}

// linkBesideFx attaches a beside effect file to the library copy with the same name.
func (l *Library) linkBesideFx(w Work, ep Episode, beside string, st os.FileInfo) bool {
	base := filepath.Base(beside)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	dir := l.episodeLibDir(w, ep)
	for _, cand := range []string{filepath.Join(dir, base), filepath.Join(dir, stem+".beside"+strings.ToLower(ext))} {
		rows, _ := l.subsWhere("lib_path=? LIMIT 1", cand)
		if len(rows) == 0 {
			continue
		}
		s := rows[0]
		s.BesidePath = beside
		s.EpisodeID = ep.ID
		if st != nil {
			s.Mtime = st.ModTime().Unix()
		}
		l.repairFxRecord(&s, beside)
		_ = l.updateSubMeta(s)
		return true
	}
	return false
}

func (l *Library) fxLibPath(w Work, ep Episode, lang, slug string) string {
	st := l.Settings()
	name := episodeStem(w, ep) + "." + st.suffixFor(lang) + ".fx." + sanitizeFxSlug(slug) + ".ass"
	return filepath.Join(l.episodeLibDir(w, ep), name)
}
