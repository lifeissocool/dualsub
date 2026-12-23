package online

type Config struct {
	AssrtToken            string `json:"assrtToken"`
	OpensubtitlesKey      string `json:"opensubtitlesKey"`
	OpensubtitlesUser     string `json:"opensubtitlesUser"`
	OpensubtitlesPassword string `json:"opensubtitlesPassword"`
	SubdlKey              string `json:"subdlKey"`
	EnableAssrt           bool   `json:"enableAssrt"`
	EnableOpensubtitles   bool   `json:"enableOpensubtitles"`
	EnableSubdl           bool   `json:"enableSubdl"`
	EnableShooter         bool   `json:"enableShooter"`
}

type PublicConfig struct {
	AssrtToken            string `json:"assrtToken"`
	OpensubtitlesKey      string `json:"opensubtitlesKey"`
	OpensubtitlesUser     string `json:"opensubtitlesUser"`
	OpensubtitlesPassword string `json:"opensubtitlesPassword"`
	SubdlKey              string `json:"subdlKey"`
	EnableAssrt           bool   `json:"enableAssrt"`
	EnableOpensubtitles   bool   `json:"enableOpensubtitles"`
	EnableSubdl           bool   `json:"enableSubdl"`
	EnableShooter         bool   `json:"enableShooter"`
	HasAssrt              bool   `json:"hasAssrt"`
	HasOpensubtitles      bool   `json:"hasOpensubtitles"`
	HasSubdl              bool   `json:"hasSubdl"`
}

type Query struct {
	Text      string `json:"text"`
	VideoPath string `json:"videoPath"`
	FileName  string `json:"fileName"`
	Languages string `json:"languages"`
}

type ParsedName struct {
	Raw      string `json:"raw"`
	Query    string `json:"query"`
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Season   int    `json:"season,omitempty"`
	Episode  int    `json:"episode,omitempty"`
	TV       bool   `json:"tv"`
	FileName string `json:"fileName,omitempty"`
}

type Candidate struct {
	Provider    string  `json:"provider"`
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Release     string  `json:"release"`
	Language    string  `json:"language"`
	Format      string  `json:"format"`
	Downloads   int     `json:"downloads"`
	HashMatch   bool    `json:"hashMatch"`
	FPS         float64 `json:"fps,omitempty"`
	Season      int     `json:"season,omitempty"`
	Episode     int     `json:"episode,omitempty"`
	Bilingual   bool    `json:"bilingual"`
	Score       int     `json:"score"`
	Note        string  `json:"note,omitempty"`
	DownloadURL string  `json:"-"`
	FileID      string  `json:"-"`
}

type SearchResult struct {
	Query    ParsedName  `json:"query"`
	Items    []Candidate `json:"items"`
	Warnings []string    `json:"warnings,omitempty"`
}

type FileChoice struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Fetched struct {
	Dir   string       `json:"dir"`
	Files []FileChoice `json:"files"`
}

type Pick struct {
	Kind     string `json:"kind"` // embedded | online | none
	Track    int    `json:"track"`
	Provider string `json:"provider"`
	ID       string `json:"id"`
	File     string `json:"file"`
	OffsetMs int64  `json:"offsetMs"`
}
