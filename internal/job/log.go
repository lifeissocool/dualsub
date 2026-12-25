package job

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Log levels.
const (
	LogDebug = "debug"
	LogInfo  = "info"
	LogWarn  = "warn"
	LogError = "error"
)

// LogEntry is one line of a job's execution log (developer mode).
type LogEntry struct {
	Time  time.Time `json:"time"`
	Level string    `json:"level"`
	Item  string    `json:"item,omitempty"`
	Msg   string    `json:"msg"`
}

const maxLogEntries = 5000

type jobLog struct {
	mu      sync.Mutex
	entries []LogEntry
	dropped int
}

func (l *jobLog) add(e LogEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) >= maxLogEntries {
		// Keep the head (setup) and drop the oldest of the rest.
		const keepHead = 200
		copy(l.entries[keepHead:], l.entries[keepHead+1:])
		l.entries = l.entries[:len(l.entries)-1]
		l.dropped++
	}
	l.entries = append(l.entries, e)
}

func (l *jobLog) snapshot() ([]LogEntry, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LogEntry(nil), l.entries...), l.dropped
}

type logScope struct {
	log  *jobLog
	item string
}

type logCtxKey struct{}

func withLog(ctx context.Context, l *jobLog, item string) context.Context {
	return context.WithValue(ctx, logCtxKey{}, logScope{log: l, item: item})
}

// Logf appends to the log of the job running ctx; it is a no-op outside a job.
func Logf(ctx context.Context, level, format string, args ...any) {
	if ctx == nil {
		return
	}
	sc, ok := ctx.Value(logCtxKey{}).(logScope)
	if !ok || sc.log == nil {
		return
	}
	sc.log.add(LogEntry{Time: time.Now(), Level: level, Item: sc.item, Msg: fmt.Sprintf(format, args...)})
}

// Logs returns a copy of the job's log and how many middle lines were dropped to stay bounded.
func (m *Manager) Logs(id string) ([]LogEntry, int, bool) {
	m.mu.Lock()
	r, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok || r.log == nil {
		return nil, 0, ok
	}
	entries, dropped := r.log.snapshot()
	return entries, dropped, true
}

func (m *Manager) jobLogOf(id string) *jobLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.jobs[id]; ok {
		return r.log
	}
	return nil
}
