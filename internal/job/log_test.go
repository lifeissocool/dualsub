package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTaskLogWrittenToFileAndCleared(t *testing.T) {
	dir := t.TempDir()
	m := NewManager()
	if err := m.SetLogDir(dir); err != nil {
		t.Fatal(err)
	}
	items := []TaskItem{{Key: "a", Label: "S01E01"}, {Key: "b", Label: "S01E02"}}
	snap, err := m.StartTaskN("特效字幕 · 测试", "fx", items, 2, func(ctx context.Context, i int, report Report) (TaskResult, error) {
		Logf(ctx, LogWarn, "多行\n错误\\细节")
		if i == 1 {
			return TaskResult{}, errors.New("boom")
		}
		return TaskResult{Message: "ok"}, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, m, snap.ID)
	name := m.LogFileName(snap.ID)
	if name == "" {
		t.Fatal("job has no log file")
	}
	deadline := time.Now().Add(2 * time.Second)
	for m.activeLogNames()[name] && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	files, err := m.LogFiles()
	if err != nil || len(files) != 1 || files[0].Title != "特效字幕 · 测试" || files[0].JobID != snap.ID || files[0].Active {
		t.Fatalf("files = %+v, err = %v", files, err)
	}
	title, entries, err := m.ReadLogFile(name)
	if err != nil || title != "特效字幕 · 测试" {
		t.Fatalf("title = %q, err = %v", title, err)
	}
	mem, _, _ := m.Logs(snap.ID)
	if len(entries) != len(mem) {
		t.Fatalf("file has %d entries, memory %d", len(entries), len(mem))
	}
	var sawMultiline, sawError bool
	for _, e := range entries {
		if e.Msg == "多行\n错误\\细节" && e.Level == LogWarn && e.Item != "" {
			sawMultiline = true
		}
		if e.Level == LogError && e.Item == "S01E02" && strings.Contains(e.Msg, "boom") {
			sawError = true
		}
	}
	if !sawMultiline || !sawError {
		t.Fatalf("round trip lost data: %+v", entries)
	}
	app, _ := os.ReadFile(filepath.Join(dir, "app.log"))
	if !strings.Contains(string(app), "任务结束：特效字幕 · 测试") {
		t.Fatalf("app.log = %s", app)
	}

	if _, err := m.LogFilePath("../library.db"); err == nil {
		t.Fatal("path traversal accepted")
	}
	n, err := m.ClearLogs()
	if err != nil || n != 1 {
		t.Fatalf("cleared %d, err %v", n, err)
	}
	if files, _ := m.LogFiles(); len(files) != 0 {
		t.Fatalf("files left: %+v", files)
	}
	if mem, _, _ := m.Logs(snap.ID); len(mem) != 0 {
		t.Fatalf("memory log not cleared: %d", len(mem))
	}
}
