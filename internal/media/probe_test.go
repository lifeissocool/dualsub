package media

import "testing"

func TestIsVideoAcceptsCommonContainers(t *testing.T) {
	yes := []string{
		"a.mkv", "A.MP4", "clip.m4v", "movie.flv", "show.rmvb", "show.RM",
		"cam.avi", "rec.ts", "disc.m2ts", "tape.wmv", "old.mpg",
	}
	for _, name := range yes {
		if !IsVideo(name) {
			t.Errorf("%s should be recognized as a video", name)
		}
	}
	for _, name := range []string{"a.srt", "a.ass", "a.txt", "a.mkv.part", "noext"} {
		if IsVideo(name) {
			t.Errorf("%s should not be recognized as a video", name)
		}
	}
}
