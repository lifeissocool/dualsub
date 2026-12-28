package job

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitJob(t *testing.T, m *Manager, id string) Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s, ok := m.Get(id); ok && s.Status != StatusRunning && s.Status != StatusQueued {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return Snapshot{}
}

func TestStartTaskNRunsItemsInParallel(t *testing.T) {
	m := NewManager()
	items := make([]TaskItem, 6)
	for i := range items {
		items[i] = TaskItem{Key: fmt.Sprint(i), Label: fmt.Sprint(i)}
	}
	var running, peak int32
	snap, err := m.StartTaskN("t", "fx", items, 3, func(ctx context.Context, i int, report Report) (TaskResult, error) {
		n := atomic.AddInt32(&running, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
				break
			}
		}
		report(0.5, "half")
		time.Sleep(40 * time.Millisecond)
		atomic.AddInt32(&running, -1)
		if i == 4 {
			return TaskResult{}, fmt.Errorf("boom")
		}
		return TaskResult{Message: "ok"}, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := waitJob(t, m, snap.ID)
	if peak != 3 {
		t.Fatalf("expected 3 items in flight, peak=%d", peak)
	}
	if s.Done != 6 || s.Status != StatusError || s.Files[4].Status != StatusError || s.Files[5].Status != StatusDone {
		t.Fatalf("unexpected final snapshot: %+v", s)
	}
}

func TestTaskLogTagsItems(t *testing.T) {
	m := NewManager()
	items := []TaskItem{{Key: "a", Label: "S01E01"}, {Key: "b", Label: "S01E02"}}
	snap, _ := m.StartTaskN("日志", "fx", items, 2, func(ctx context.Context, i int, report Report) (TaskResult, error) {
		report(0.3, "AI 标注 1/2")
		Logf(ctx, LogDebug, "custom %d", i)
		if i == 1 {
			return TaskResult{}, fmt.Errorf("坏了")
		}
		return TaskResult{Output: "/x.ass"}, nil
	}, nil)
	waitJob(t, m, snap.ID)
	entries, _, ok := m.Logs(snap.ID)
	if !ok {
		t.Fatal("log missing")
	}
	has := func(item, level, sub string) bool {
		for _, e := range entries {
			if e.Item == item && e.Level == level && strings.Contains(e.Msg, sub) {
				return true
			}
		}
		return false
	}
	for _, c := range [][3]string{
		{"", LogInfo, "任务开始"}, {"S01E01", LogDebug, "AI 标注 1/2"}, {"S01E01", LogDebug, "custom 0"},
		{"S01E01", LogInfo, "/x.ass"}, {"S01E02", LogError, "坏了"}, {"", LogInfo, "任务结束"},
	} {
		if !has(c[0], c[1], c[2]) {
			t.Fatalf("missing %v in %+v", c, entries)
		}
	}
}

func TestBroadcastKeepsLatestWhenSubscriberIsSlow(t *testing.T) {
	m := NewManager()
	ch, cancel := m.Subscribe()
	defer cancel()
	for i := 0; i < 30; i++ {
		m.broadcast(Snapshot{ID: "j", Status: StatusRunning, Done: i})
	}
	m.broadcast(Snapshot{ID: "j", Status: StatusDone, Done: 1, Message: "全部完成"})
	deadline := time.Now().Add(time.Second)
	var last Snapshot
	for time.Now().Before(deadline) {
		select {
		case last = <-ch:
			if last.Status == StatusDone {
				return
			}
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	t.Fatalf("finished snapshot was dropped, last status %s done %d", last.Status, last.Done)
}

func TestStartTaskNCancel(t *testing.T) {
	m := NewManager()
	items := make([]TaskItem, 5)
	started := make(chan struct{}, 5)
	snap, _ := m.StartTaskN("t", "fx", items, 2, func(ctx context.Context, i int, report Report) (TaskResult, error) {
		started <- struct{}{}
		<-ctx.Done()
		return TaskResult{}, ctx.Err()
	}, nil)
	<-started
	m.mu.Lock()
	m.jobs[snap.ID].cancel()
	m.mu.Unlock()
	s := waitJob(t, m, snap.ID)
	if s.Status != StatusCancelled {
		t.Fatalf("expected cancelled, got %s", s.Status)
	}
	for _, f := range s.Files {
		if f.Status != StatusCancelled {
			t.Fatalf("every unfinished item should be cancelled: %+v", s.Files)
		}
	}
}
