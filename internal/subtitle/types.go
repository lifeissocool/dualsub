package subtitle

type Cue struct {
	StartMs       int64
	EndMs         int64
	Text          string
	PrimaryText   string
	SecondaryText string
}

type Track struct {
	Number     int    `json:"number"`
	Language   string `json:"language"`
	Name       string `json:"name"`
	Codec      string `json:"codec"`
	Default    bool   `json:"default"`
	Forced     bool   `json:"forced"`
	Text       bool   `json:"text"`
	Bitmap     bool   `json:"bitmap"`
	FramesHint int    `json:"framesHint,omitempty"`
}

type ProbeResult struct {
	Path     string  `json:"path"`
	Format   string  `json:"format"`
	Duration float64 `json:"duration"`
	Size     int64   `json:"size"`
	Tracks   []Track `json:"tracks"`
}
