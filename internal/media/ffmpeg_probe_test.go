package media

import "testing"

func TestParseFFmpegInfoReadsSubtitleStreams(t *testing.T) {
	raw := `Input #0, matroska,webm, from 'a.mkv':
  Duration: 00:00:05.00, bitrate: 0 kb/s
  Stream #0:0(chi): Subtitle: ass (default)
    Metadata:
      title           : Simplified Chinese & English
  Stream #0:1(chi): Subtitle: subrip (default)
    Metadata:
      title           : Simplified Chinese
  Stream #0:2(eng): Subtitle: subrip (default)
    Metadata:
      title           : English
`
	res := parseFFmpegInfo("a.mkv", 99, raw)
	if res.Duration != 5 || len(res.Tracks) != 3 {
		t.Fatalf("%+v", res)
	}
	if res.Tracks[1].Number != 1 || res.Tracks[1].Name != "Simplified Chinese" || !res.Tracks[1].Text {
		t.Fatalf("%+v", res.Tracks[1])
	}
	if res.Tracks[2].Language != "eng" {
		t.Fatalf("%+v", res.Tracks[2])
	}
}
