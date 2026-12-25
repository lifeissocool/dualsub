package job

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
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

const (
	maxLogEntries   = 5000
	maxLogFileBytes = 50 << 20
	maxAppLogBytes  = 10 << 20
	logRetention    = 30 * 24 * time.Hour
	logTimeLayout   = "2006-01-02 15:04:05.000"
	jobLogSubdir    = "jobs"
)

type jobLog struct {
	mu      sync.Mutex
	entries []LogEntry
	dropped int
	file    *os.File
	name    string
	written int64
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
	if l.file == nil {
		return
	}
	line := formatLogLine(e)
	if l.written+int64(len(line)) > maxLogFileBytes {
		l.file.WriteString("# 日志文件超过 50MB，后续内容不再写入文件\n")
		l.file.Close()
		l.file = nil
		return
	}
	n, _ := l.file.WriteString(line)
	l.written += int64(n)
}

func (l *jobLog) snapshot() ([]LogEntry, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LogEntry(nil), l.entries...), l.dropped
}

func (l *jobLog) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		l.file.Close()
		l.file = nil
	}
}

func (l *jobLog) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
	l.dropped = 0
}

func (l *jobLog) active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.file != nil
}

// formatLogLine renders "time<TAB>LEVEL<TAB>item<TAB>msg"; newlines in msg are escaped so one entry stays one line.
func formatLogLine(e LogEntry) string {
	msg := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "").Replace(e.Msg)
	item := strings.NewReplacer("\t", " ", "\n", " ").Replace(e.Item)
	return fmt.Sprintf("%s\t%-5s\t%s\t%s\n", e.Time.Format(logTimeLayout), strings.ToUpper(e.Level), item, msg)
}

func parseLogLine(line string) (LogEntry, bool) {
	parts := strings.SplitN(line, "\t", 4)
	if len(parts) != 4 {
		return LogEntry{}, false
	}
	t, err := time.ParseInLocation(logTimeLayout, parts[0], time.Local)
	if err != nil {
		return LogEntry{}, false
	}
	var b strings.Builder
	msg := parts[3]
	for i := 0; i < len(msg); i++ {
		if msg[i] == '\\' && i+1 < len(msg) {
			i++
			if msg[i] == 'n' {
				b.WriteByte('\n')
			} else {
				b.WriteByte(msg[i])
			}
			continue
		}
		b.WriteByte(msg[i])
	}
	return LogEntry{Time: t, Level: strings.ToLower(strings.TrimSpace(parts[1])), Item: parts[2], Msg: b.String()}, true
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

// SetLogDir enables log files: one per job under dir/jobs plus dir/app.log. Files older than 30 days are removed.
func (m *Manager) SetLogDir(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, jobLogSubdir), 0o755); err != nil {
		return err
	}
	m.mu.Lock()
	m.logDir = dir
	m.mu.Unlock()
	if files, err := m.LogFiles(); err == nil {
		cutoff := time.Now().Add(-logRetention)
		for _, f := range files {
			if f.ModTime.Before(cutoff) {
				os.Remove(filepath.Join(dir, jobLogSubdir, f.Name))
			}
		}
	}
	m.AppLogf(LogInfo, "服务启动")
	return nil
}

// LogDir returns the log directory, or "" when logs are memory-only.
func (m *Manager) LogDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.logDir
}

// newJobLog creates the log for a job and, when a log dir is set, its file.
func (m *Manager) newJobLog(id, title string, created time.Time) *jobLog {
	jl := &jobLog{}
	dir := m.LogDir()
	if dir == "" {
		return jl
	}
	name := fmt.Sprintf("%s-%s.log", created.Format("20060102-150405"), id)
	f, err := os.OpenFile(filepath.Join(dir, jobLogSubdir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		m.AppLogf(LogError, "无法创建任务日志文件 %s：%v", name, err)
		return jl
	}
	header := fmt.Sprintf("# 任务：%s\n# ID：%s\n# 创建时间：%s\n", title, id, created.Format(logTimeLayout))
	n, _ := f.WriteString(header)
	jl.file, jl.name, jl.written = f, name, int64(n)
	return jl
}

// AppLogf writes one line to app.log (service-level events, one per task start/end).
func (m *Manager) AppLogf(level, format string, args ...any) {
	m.appMu.Lock()
	defer m.appMu.Unlock()
	dir := m.LogDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "app.log")
	if st, err := os.Stat(path); err == nil && st.Size() > maxAppLogBytes {
		os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString(formatLogLine(LogEntry{Time: time.Now(), Level: level, Msg: fmt.Sprintf(format, args...)}))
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

// LogFileName returns the job's log file name ("" when it has none).
func (m *Manager) LogFileName(id string) string {
	if jl := m.jobLogOf(id); jl != nil {
		return jl.name
	}
	return ""
}

func (m *Manager) jobLogOf(id string) *jobLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.jobs[id]; ok {
		return r.log
	}
	return nil
}

func (m *Manager) closeJobLog(id string) {
	if jl := m.jobLogOf(id); jl != nil {
		jl.close()
	}
}

// LogFile describes one task log file on disk.
type LogFile struct {
	Name    string    `json:"name"`
	Title   string    `json:"title"`
	JobID   string    `json:"jobId"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Active  bool      `json:"active"`
}

// LogFiles lists task log files, newest first.
func (m *Manager) LogFiles() ([]LogFile, error) {
	dir := m.LogDir()
	if dir == "" {
		return nil, nil
	}
	ents, err := os.ReadDir(filepath.Join(dir, jobLogSubdir))
	if err != nil {
		return nil, err
	}
	active := m.activeLogNames()
	out := make([]LogFile, 0, len(ents))
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		title, id := readLogHeader(filepath.Join(dir, jobLogSubdir, e.Name()))
		out = append(out, LogFile{Name: e.Name(), Title: title, JobID: id, Size: info.Size(), ModTime: info.ModTime(), Active: active[e.Name()]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

func readLogHeader(path string) (title, id string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; i < 3 && sc.Scan(); i++ {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "# 任务："); ok {
			title = v
		} else if v, ok := strings.CutPrefix(line, "# ID："); ok {
			id = v
		}
	}
	return title, id
}

func (m *Manager) activeLogNames() map[string]bool {
	m.mu.Lock()
	logs := make([]*jobLog, 0, len(m.jobs))
	for _, r := range m.jobs {
		if r.log != nil {
			logs = append(logs, r.log)
		}
	}
	m.mu.Unlock()
	out := map[string]bool{}
	for _, l := range logs {
		if l.active() {
			out[l.name] = true
		}
	}
	return out
}

// LogFilePath validates a log file name and returns its full path.
func (m *Manager) LogFilePath(name string) (string, error) {
	dir := m.LogDir()
	if dir == "" {
		return "", fmt.Errorf("日志文件未启用")
	}
	if name == "app.log" || name == "app.log.1" {
		return filepath.Join(dir, name), nil
	}
	if name != filepath.Base(name) || !strings.HasSuffix(name, ".log") || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("无效的日志文件名")
	}
	return filepath.Join(dir, jobLogSubdir, name), nil
}

// ReadLogFile parses a task log file back into entries.
func (m *Manager) ReadLogFile(name string) (title string, entries []LogEntry, err error) {
	path, err := m.LogFilePath(name)
	if err != nil {
		return "", nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", nil, fmt.Errorf("日志文件不存在")
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "# 任务："); ok {
			title = v
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if e, ok := parseLogLine(line); ok {
			entries = append(entries, e)
		}
	}
	return title, entries, sc.Err()
}

// ClearLogs deletes log files of finished tasks, truncates app.log and drops in-memory logs of finished tasks.
// Logs of running tasks are kept. It returns how many files were removed.
func (m *Manager) ClearLogs() (int, error) {
	m.mu.Lock()
	var finished []*jobLog
	for _, r := range m.jobs {
		if r.log != nil && r.snap.Status != StatusQueued && r.snap.Status != StatusRunning {
			finished = append(finished, r.log)
		}
	}
	m.mu.Unlock()
	for _, l := range finished {
		l.clear()
	}
	files, err := m.LogFiles()
	if err != nil {
		return 0, err
	}
	dir := m.LogDir()
	removed := 0
	for _, f := range files {
		if f.Active {
			continue
		}
		if os.Remove(filepath.Join(dir, jobLogSubdir, f.Name)) == nil {
			removed++
		}
	}
	m.appMu.Lock()
	os.Remove(filepath.Join(dir, "app.log.1"))
	os.WriteFile(filepath.Join(dir, "app.log"), nil, 0o644)
	m.appMu.Unlock()
	m.AppLogf(LogInfo, "日志已清除（删除 %d 个任务日志文件）", removed)
	return removed, nil
}

// DeleteLogFile removes one finished task's log file.
func (m *Manager) DeleteLogFile(name string) error {
	path, err := m.LogFilePath(name)
	if err != nil {
		return err
	}
	if m.activeLogNames()[name] {
		return fmt.Errorf("任务还在运行，不能删除它的日志")
	}
	if name == "app.log" {
		m.appMu.Lock()
		defer m.appMu.Unlock()
		return os.WriteFile(path, nil, 0o644)
	}
	return os.Remove(path)
}
