package online

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Store struct {
	mu   sync.Mutex
	path string
	cfg  Config
}

func DefaultConfig() Config {
	return Config{
		EnableAssrt:         true,
		EnableOpensubtitles: true,
		EnableSubdl:         true,
		EnableShooter:       true,
	}
}

func OpenStore(path string) (*Store, error) {
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			dir = "."
		}
		path = filepath.Join(dir, "dualsub", "online.json")
	}
	s := &Store{path: path, cfg: DefaultConfig()}
	_ = s.load()
	s.applyEnv()
	return s, nil
}

func (s *Store) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(b, &cfg); err != nil {
		return err
	}
	s.cfg = cfg
	return nil
}

func (s *Store) applyEnv() {
	if v := strings.TrimSpace(os.Getenv("DUALSUB_ASSRT_TOKEN")); v != "" {
		s.cfg.AssrtToken = v
	}
	if v := strings.TrimSpace(os.Getenv("DUALSUB_OPENSUBTITLES_KEY")); v != "" {
		s.cfg.OpensubtitlesKey = v
	}
	if v := strings.TrimSpace(os.Getenv("DUALSUB_OPENSUBTITLES_USER")); v != "" {
		s.cfg.OpensubtitlesUser = v
	}
	if v := strings.TrimSpace(os.Getenv("DUALSUB_OPENSUBTITLES_PASSWORD")); v != "" {
		s.cfg.OpensubtitlesPassword = v
	}
	if v := strings.TrimSpace(os.Getenv("DUALSUB_SUBDL_KEY")); v != "" {
		s.cfg.SubdlKey = v
	}
}

func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Store) Public() PublicConfig {
	cfg := s.Get()
	return PublicConfig{
		AssrtToken:            mask(cfg.AssrtToken),
		OpensubtitlesKey:      mask(cfg.OpensubtitlesKey),
		OpensubtitlesUser:     cfg.OpensubtitlesUser,
		OpensubtitlesPassword: mask(cfg.OpensubtitlesPassword),
		SubdlKey:              mask(cfg.SubdlKey),
		EnableAssrt:           cfg.EnableAssrt,
		EnableOpensubtitles:   cfg.EnableOpensubtitles,
		EnableSubdl:           cfg.EnableSubdl,
		EnableShooter:         cfg.EnableShooter,
		HasAssrt:              cfg.AssrtToken != "",
		HasOpensubtitles:      cfg.OpensubtitlesKey != "",
		HasSubdl:              cfg.SubdlKey != "",
	}
}

func (s *Store) Save(in Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.cfg
	if keepMasked(in.AssrtToken) {
		in.AssrtToken = cur.AssrtToken
	}
	if keepMasked(in.OpensubtitlesKey) {
		in.OpensubtitlesKey = cur.OpensubtitlesKey
	}
	if keepMasked(in.OpensubtitlesPassword) {
		in.OpensubtitlesPassword = cur.OpensubtitlesPassword
	}
	if keepMasked(in.SubdlKey) {
		in.SubdlKey = cur.SubdlKey
	}
	s.cfg = in
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0600)
}

func mask(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 4 {
		return "****"
	}
	return "****" + v[len(v)-4:]
}

func keepMasked(v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || strings.HasPrefix(v, "****")
}
