package library

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"dualsub/internal/online"
)

func TestFxPresetsAndBesideIsolation(t *testing.T) {
	dir := t.TempDir()
	mediaDir := filepath.Join(dir, "media", "The Bear", "Season 1")
	if err := os.MkdirAll(mediaDir, 0755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(mediaDir, "The.Bear.S01E01.mkv")
	if err := os.WriteFile(videoPath, []byte("fakemkv"), 0644); err != nil {
		t.Fatal(err)
	}
	libRoot := filepath.Join(dir, "lib")
	t.Setenv("DUALSUB_LIBRARY", libRoot)

	l, err := Open(filepath.Join(dir, "cfg"), []string{filepath.Join(dir, "media")}, nil, func() online.Config { return online.Config{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	// 1. Builtin presets + custom save + JSON import/export
	pv, err := l.ListFxPresets()
	if err != nil || len(pv.Presets) != 7 {
		t.Fatalf("expected 7 builtin presets, got %d err=%v", len(pv.Presets), err)
	}
	if err := l.DeleteFxPreset("clean-fade"); err == nil {
		t.Fatal("builtin preset must not be deletable")
	}
	saved, _, err := l.SaveFxPreset(FxPresetSaveRequest{
		Name:        "我的花字",
		Description: "自定义",
		Config:      pv.Presets[2].Config,
	})
	if err != nil || saved.Source != "user" {
		t.Fatalf("save preset failed: %v %+v", err, saved)
	}
	exported, err := l.ExportFxPresets([]string{saved.ID}, true)
	if err != nil {
		t.Fatal(err)
	}
	imp, err := l.ImportFxPresets(FxImportRequest{JSON: string(exported), DryRun: true, Conflict: "copy"})
	if err != nil || imp.Conflicts != 1 || imp.Items[0].Action != "copy" {
		t.Fatalf("dryRun import expected conflict->copy, got %+v err=%v", imp, err)
	}

	// 2. Store a normal subtitle beside the video, then generate an FX subtitle beside the video:
	// the normal subtitle's beside file MUST remain untouched!
	w, err := l.ensureWork("tv:the bear:0", "The Bear", 0, "tv")
	if err != nil {
		t.Fatal(err)
	}
	res, err := l.db.Exec("INSERT INTO episodes(work_id, season, episode, video_path, missing, status, updated_at) VALUES(?,1,1,?,0,'done',?)", w.ID, videoPath, now())
	if err != nil {
		t.Fatal(err)
	}
	epID, _ := res.LastInsertId()
	ep, _ := l.getEpisode(epID)

	normalSRT := "1\n00:00:01,000 --> 00:00:04,000\n是的主厨，快跑！\nYes chef, run!\n\n"
	normalSub, err := l.storeText(w, ep, normalSRT, ".srt", "bi", "merge", true)
	if err != nil {
		t.Fatal(err)
	}
	if normalSub.BesidePath == "" {
		t.Fatal("expected normal subtitle beside path")
	}

	// Mock AI server to verify AI annotation + cache hit (second plan reports AllCached=true and 0 API calls)
	var aiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&aiCalls, 1)
		rw.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		for _, want := range []string{`"enable_thinking":false`, `"response_format":{"type":"json_object"}`, `"max_tokens":`} {
			if !strings.Contains(string(body), want) {
				t.Errorf("fx request should carry %s", want)
			}
		}
		if strings.Contains(string(body), "fx 白名单") {
			_, _ = rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"mood\":\"comedy\",\"cues\":[{\"i\":1,\"tone\":\"excited\",\"keywords\":[\"快跑\"],\"fx\":{\"enter\":\"bounce\",\"enterMs\":240,\"rotate\":-5,\"outlineColor\":\"#FF3D7F\",\"outline\":5}}]}"}}]}`))
			return
		}
		_, _ = rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"[{\"i\":1,\"type\":\"dialogue\",\"tone\":\"shout\",\"keywords\":[\"快跑\"],\"emphasis\":2}]"}}]}`))
	}))
	defer srv.Close()

	st := l.Settings()
	st.AI.BaseURL = srv.URL
	st.AI.Model = "test-fx-model"
	st.AI.APIKey = "sk-test"
	st.FxConflict = "overwrite" // this test regenerates the same effect file and checks the new content
	if _, err := l.SaveSettings(st); err != nil {
		t.Fatal(err)
	}

	fxRes, err := l.fxEpisode(context.Background(), ep, FxRequest{
		EpisodeIDs: []int64{epID},
		Lang:       "any",
		Rule:       "auto",
		PresetID:   "ai-emotion",
		Beside:     true,
	}, pv.Presets[5].Config, "情绪强调（AI）", "ai-emotion", nil, func(float64, string) {})
	if err != nil {
		t.Fatalf("fxEpisode failed: %v", err)
	}
	if atomic.LoadInt32(&aiCalls) != 1 {
		t.Fatalf("expected 1 AI call, got %d", aiCalls)
	}

	// Verify normal beside file still exists AND fx beside file carries the preset id
	reloadedNormal, err := l.getSub(normalSub.ID)
	if err != nil || reloadedNormal.BesidePath == "" || !fileExists(reloadedNormal.BesidePath) {
		t.Fatalf("normal beside subtitle was clobbered: %+v err=%v", reloadedNormal, err)
	}
	fxBeside := filepath.Join(mediaDir, "The.Bear.S01E01.chs-eng.fx.ai-emotion.ass")
	if !fileExists(fxBeside) {
		t.Fatalf("expected extra fx beside file %s, output=%s", fxBeside, fxRes.Output)
	}
	fxContent, _ := os.ReadFile(fxBeside)
	if !strings.Contains(string(fxContent), `\fscx114\fscy114)`) || !strings.Contains(string(fxContent), `\b1`) || !strings.Contains(string(fxContent), "快跑") {
		t.Fatalf("expected AI shout + keyword emphasis in fx.ass: %s", string(fxContent))
	}

	// Plan again with UseAI=true: must hit cache (AllCached=true, UncachedBatches=0)
	plan2, err := l.FxPlan(FxRequest{EpisodeIDs: []int64{epID}, Lang: "any", Rule: "auto", PresetID: "ai-emotion"})
	if err != nil || !plan2.AllCached || plan2.UncachedBatches != 0 {
		t.Fatalf("expected AI cache hit in FxPlan, got %+v err=%v", plan2, err)
	}

	// 3. AI director (variety): different cache entry -> one more call; directive rendered into the .fx.ass.
	dirRes, err := l.fxEpisode(context.Background(), ep, FxRequest{
		EpisodeIDs: []int64{epID}, Lang: "any", Rule: "auto", PresetID: "variety-director", Beside: true,
	}, pv.Presets[6].Config, "综艺导演（AI）", "variety-director", nil, func(float64, string) {})
	if err != nil {
		t.Fatalf("director fxEpisode failed: %v", err)
	}
	if atomic.LoadInt32(&aiCalls) != 2 {
		t.Fatalf("director mode should make exactly one new AI call, got %d total", aiCalls)
	}
	if !strings.Contains(dirRes.Message, "AI 导演") {
		t.Fatalf("task message should summarise the director: %s", dirRes.Message)
	}
	dirBeside := filepath.Join(mediaDir, "The.Bear.S01E01.chs-eng.fx.variety-director.ass")
	dirContent, _ := os.ReadFile(dirBeside)
	for _, want := range []string{`\frz-5`, `\3c&H007F3DFF`, `\bord5`, `\t(0,108,`} {
		if !strings.Contains(string(dirContent), want) {
			lib, _ := os.ReadFile(dirRes.Output)
			t.Fatalf("director effect %q missing\nbeside=%s\nlib=%s", want, dirContent, lib)
		}
	}
}
