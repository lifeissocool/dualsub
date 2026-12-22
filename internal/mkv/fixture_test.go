package mkv

import (
	"context"
	"os"
	"testing"
)

func TestProbeAndExtractTextTracks(t *testing.T) {
	path := t.TempDir() + "/sample.mkv"
	if err := os.WriteFile(path, SampleMKV(), 0644); err != nil {
		t.Fatal(err)
	}
	probe, err := Probe(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(probe.Tracks) != 3 {
		t.Fatalf("tracks=%d", len(probe.Tracks))
	}
	assCues, _, err := Extract(context.Background(), path, []int{1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(assCues[1]) != 1 {
		t.Fatalf("ass cues=%v", assCues[1])
	}
	cues, _, err := Extract(context.Background(), path, []int{2, 3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues[2]) != 1 || cues[2][0].Text != "你好" {
		t.Fatalf("chi cues=%v", cues[2])
	}
	if len(cues[3]) != 1 || cues[3][0].Text != "Hello" {
		t.Fatalf("eng cues=%v", cues[3])
	}
	if cues[2][0].StartMs != 1000 || cues[2][0].EndMs != 3000 {
		t.Fatalf("timing=%+v", cues[2][0])
	}
	order := make([]int, 0)
	info, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	order = info.SubtitleOrder()
	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Fatalf("order=%v", order)
	}
}
