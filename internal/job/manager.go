package job

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"dualsub/internal/media"
	"dualsub/internal/online"
	"dualsub/internal/subtitle"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusDone      Status = "done"
	StatusError     Status = "error"
	StatusCancelled Status = "cancelled"
)

type FileState struct {
	Path     string  `json:"path"`
	Label    string  `json:"label,omitempty"`
	Status   Status  `json:"status"`
	Phase    string  `json:"phase"`
	Progress float64 `json:"progress"`
	Message  string  `json:"message"`
	Output   string  `json:"output,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type Snapshot struct {
	ID        string      `json:"id"`
	Title     string      `json:"title,omitempty"`
	Kind      string      `json:"kind,omitempty"`
	Status    Status      `json:"status"`
	CreatedAt time.Time   `json:"createdAt"`
	Files     []FileState `json:"files"`
	Done      int         `json:"done"`
	Total     int         `json:"total"`
	Message   string      `json:"message"`
}

type Request struct {
	Files         []string                 `json:"files"`
	PrimaryLang   string                   `json:"primaryLang"`
	SecondaryLang string                   `json:"secondaryLang"`
	SkipExisting  bool                     `json:"skipExisting"`
	Overrides     map[string]TrackOverride `json:"overrides"`
	Style         subtitle.Style           `json:"style"`
	Online        *OnlineMerge             `json:"online,omitempty"`
}

type OnlineMerge struct {
	Primary   online.Pick `json:"primary"`
	Secondary online.Pick `json:"secondary"`
}

type TrackOverride struct {
	Primary   int `json:"primary"`
	Secondary int `json:"secondary"`
}

type Manager struct {
	mu        sync.Mutex
	jobs      map[string]*run
	order     []string
	subs      map[chan Snapshot]struct{}
	onlineCfg func() online.Config
	lookup    func(provider, id string) (online.Candidate, bool)
	onDone    func(Snapshot)
	logDir    string
	appMu     sync.Mutex
}

// OnLegacyDone is called after a classic convert/merge job finishes.
func (m *Manager) OnLegacyDone(fn func(Snapshot)) { m.onDone = fn }

type TaskItem struct {
	Key   string
	Label string
}

// Report updates the current item's progress (0..1) and message.
type Report func(progress float64, msg string)

// TaskResult describes the outcome of a single task item.
type TaskResult struct {
	Output  string
	Skipped bool
	Message string
}

type TaskFunc func(ctx context.Context, i int, report Report) (TaskResult, error)

// StartTask runs fn for every item sequentially and tracks progress like a regular job.
func (m *Manager) StartTask(title, kind string, items []TaskItem, fn TaskFunc, onFinish func(Snapshot)) (Snapshot, error) {
	return m.StartTaskN(title, kind, items, 1, fn, onFinish)
}

// StartTaskN is StartTask with up to workers items running at the same time.
func (m *Manager) StartTaskN(title, kind string, items []TaskItem, workers int, fn TaskFunc, onFinish func(Snapshot)) (Snapshot, error) {
	if len(items) == 0 {
		return Snapshot{}, fmt.Errorf("没有可处理的项目")
	}
	workers = max(1, min(workers, len(items)))
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	files := make([]FileState, len(items))
	for i, it := range items {
		files[i] = FileState{Path: it.Key, Label: it.Label, Status: StatusQueued, Message: "等待中"}
	}
	snap := Snapshot{ID: id, Title: title, Kind: kind, Status: StatusQueued, CreatedAt: time.Now(), Files: files, Total: len(files), Message: "排队中"}
	jl := m.newJobLog(id, title, snap.CreatedAt)
	m.mu.Lock()
	m.jobs[id] = &run{snap: snap, cancel: cancel, log: jl}
	m.order = append(m.order, id)
	m.trimLocked()
	m.mu.Unlock()
	m.broadcast(snap)
	go func() {
		defer cancel()
		defer jl.close()
		started := time.Now()
		root := withLog(ctx, jl, "")
		m.AppLogf(LogInfo, "任务开始：%s（%d 项）日志文件 %s", title, len(items), firstNonEmpty(jl.name, "无"))
		Logf(root, LogInfo, "任务开始：%s（%d 项，同时处理 %d 项）", title, len(items), workers)
		m.update(id, func(s *Snapshot) { s.Status = StatusRunning; s.Message = "处理中" })
		next := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range next {
					m.runTaskItem(withLog(ctx, jl, items[i].Label), id, i, fn)
				}
			}()
		}
	feed:
		for i := range items {
			select {
			case next <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(next)
		wg.Wait()
		if ctx.Err() != nil {
			m.markCancelled(id)
		} else {
			m.finish(id)
		}
		if s, ok := m.Get(id); ok {
			elapsed := time.Since(started).Round(100 * time.Millisecond)
			Logf(root, LogInfo, "任务结束：%s，耗时 %s", s.Message, elapsed)
			lv := LogInfo
			if s.Status != StatusDone {
				lv = LogWarn
			}
			m.AppLogf(lv, "任务结束：%s → %s，耗时 %s", title, s.Message, elapsed)
		}
		if onFinish != nil {
			if s, ok := m.Get(id); ok {
				onFinish(s)
			}
		}
	}()
	return snap, nil
}

func (m *Manager) runTaskItem(ctx context.Context, id string, i int, fn TaskFunc) {
	if ctx.Err() != nil {
		return
	}
	m.update(id, func(s *Snapshot) {
		s.Files[i].Status = StatusRunning
		s.Files[i].Message = "处理中"
	})
	started := time.Now()
	Logf(ctx, LogInfo, "开始处理")
	var mu sync.Mutex
	var last time.Time
	var lastMsg string
	report := func(p float64, msg string) {
		mu.Lock()
		if msg != "" && msg != lastMsg {
			lastMsg = msg
			Logf(ctx, LogDebug, "%s（%.0f%%）", msg, p*100)
		}
		now := time.Now()
		if p < 1 && now.Sub(last) < 200*time.Millisecond {
			mu.Unlock()
			return
		}
		last = now
		mu.Unlock()
		m.update(id, func(s *Snapshot) {
			s.Files[i].Progress = p
			if msg != "" {
				s.Files[i].Message = msg
			}
		})
	}
	res, err := runSafe(ctx, i, report, fn)
	elapsed := time.Since(started).Round(100 * time.Millisecond)
	if err != nil && ctx.Err() != nil {
		Logf(ctx, LogWarn, "已取消（%s）", elapsed)
		return
	}
	switch {
	case err != nil:
		Logf(ctx, LogError, "失败（%s）：%v", elapsed, err)
	case res.Output != "":
		Logf(ctx, LogInfo, "完成（%s）：%s → %s", elapsed, firstNonEmpty(res.Message, "完成"), res.Output)
	default:
		Logf(ctx, LogInfo, "完成（%s）：%s", elapsed, firstNonEmpty(res.Message, "完成"))
	}
	m.update(id, func(s *Snapshot) {
		s.Done++
		if err != nil {
			s.Files[i].Status = StatusError
			s.Files[i].Error = err.Error()
			s.Files[i].Message = "失败"
			return
		}
		s.Files[i].Status = StatusDone
		s.Files[i].Progress = 1
		s.Files[i].Output = res.Output
		switch {
		case res.Message != "":
			s.Files[i].Message = res.Message
		case res.Skipped:
			s.Files[i].Message = "已跳过"
		default:
			s.Files[i].Message = "完成"
		}
	})
}

func runSafe(ctx context.Context, i int, report Report, fn TaskFunc) (res TaskResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("内部错误: %v", r)
		}
	}()
	return fn(ctx, i, report)
}

func (m *Manager) markCancelled(id string) {
	m.update(id, func(s *Snapshot) {
		s.Status = StatusCancelled
		s.Message = "已取消"
		for j := range s.Files {
			if s.Files[j].Status == StatusQueued || s.Files[j].Status == StatusRunning {
				s.Files[j].Status = StatusCancelled
				s.Files[j].Message = "已取消"
			}
		}
	})
}

func (m *Manager) finish(id string) {
	m.update(id, func(s *Snapshot) {
		errCount := 0
		for _, f := range s.Files {
			if f.Status == StatusError {
				errCount++
			}
		}
		if errCount > 0 {
			s.Status = StatusError
			s.Message = fmt.Sprintf("完成，%d 个失败", errCount)
		} else {
			s.Status = StatusDone
			s.Message = "全部完成"
		}
	})
}

// trimLocked keeps the job history bounded.
func (m *Manager) trimLocked() {
	for len(m.order) > 60 {
		old := m.order[0]
		if r, ok := m.jobs[old]; ok && (r.snap.Status == StatusQueued || r.snap.Status == StatusRunning) {
			break
		}
		delete(m.jobs, old)
		m.order = m.order[1:]
	}
}

func (m *Manager) SetOnline(cfg func() online.Config, lookup func(provider, id string) (online.Candidate, bool)) {
	m.onlineCfg = cfg
	m.lookup = lookup
}

type run struct {
	snap   Snapshot
	cancel context.CancelFunc
	log    *jobLog
}

func NewManager() *Manager {
	return &Manager{
		jobs: map[string]*run{},
		subs: map[chan Snapshot]struct{}{},
	}
}

func (m *Manager) Subscribe() (chan Snapshot, func()) {
	ch := make(chan Snapshot, 8)
	m.mu.Lock()
	m.subs[ch] = struct{}{}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs, ch)
		m.mu.Unlock()
		close(ch)
	}
}

func (m *Manager) List() []Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Snapshot, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		if r, ok := m.jobs[m.order[i]]; ok {
			out = append(out, cloneSnap(r.snap))
		}
	}
	return out
}

func (m *Manager) Get(id string) (Snapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.jobs[id]
	if !ok {
		return Snapshot{}, false
	}
	return cloneSnap(r.snap), true
}

func (m *Manager) Start(req Request) (Snapshot, error) {
	if len(req.Files) == 0 {
		return Snapshot{}, fmt.Errorf("没有可处理的文件")
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	files := make([]FileState, len(req.Files))
	for i, p := range req.Files {
		files[i] = FileState{Path: p, Status: StatusQueued, Message: "等待中"}
	}
	snap := Snapshot{
		ID:        id,
		Status:    StatusQueued,
		CreatedAt: time.Now(),
		Files:     files,
		Total:     len(files),
		Message:   "排队中",
	}
	jl := m.newJobLog(id, "转换合并", snap.CreatedAt)
	m.mu.Lock()
	m.jobs[id] = &run{snap: snap, cancel: cancel, log: jl}
	m.order = append(m.order, id)
	m.trimLocked()
	m.mu.Unlock()
	m.broadcast(snap)
	go func() {
		m.AppLogf(LogInfo, "任务开始：转换合并（%d 个文件）日志文件 %s", len(req.Files), firstNonEmpty(jl.name, "无"))
		m.execute(ctx, id, req)
		jl.close()
		if s, ok := m.Get(id); ok {
			m.AppLogf(LogInfo, "任务结束：转换合并 → %s", s.Message)
		}
		if m.onDone != nil {
			if s, ok := m.Get(id); ok {
				m.onDone(s)
			}
		}
	}()
	return snap, nil
}

func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	r, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("任务不存在")
	}
	r.cancel()
	return nil
}

func (m *Manager) execute(ctx context.Context, id string, req Request) {
	jl := m.jobLogOf(id)
	Logf(withLog(ctx, jl, ""), LogInfo, "任务开始：转换合并 %d 个文件", len(req.Files))
	m.update(id, func(s *Snapshot) {
		s.Status = StatusRunning
		s.Message = "处理中"
	})
	for i, path := range req.Files {
		if ctx.Err() != nil {
			m.update(id, func(s *Snapshot) {
				s.Status = StatusCancelled
				s.Message = "已取消"
				for j := range s.Files {
					if s.Files[j].Status == StatusQueued || s.Files[j].Status == StatusRunning {
						s.Files[j].Status = StatusCancelled
						s.Files[j].Message = "已取消"
					}
				}
			})
			return
		}
		m.update(id, func(s *Snapshot) {
			s.Files[i].Status = StatusRunning
			s.Files[i].Phase = "probe"
			s.Files[i].Message = "正在读取字幕轨"
		})
		ctx := withLog(ctx, jl, filepath.Base(path))
		fileStart := time.Now()
		Logf(ctx, LogInfo, "开始处理")
		var lastMsg string
		opt := media.Options{
			PrimaryLang:   req.PrimaryLang,
			SecondaryLang: req.SecondaryLang,
			SkipExisting:  req.SkipExisting,
			Style:         req.Style,
		}
		if ov, ok := req.Overrides[path]; ok && ov.Primary >= 0 {
			opt.ForceTracks = true
			opt.PrimaryTrack = ov.Primary
			opt.SecondaryTrack = ov.Secondary
		}
		var lastProgress time.Time
		var lastPct float64
		progress := func(p media.FileProgress) {
			progress := 0.0
			if p.Total > 0 {
				progress = float64(p.Read) / float64(p.Total)
			}
			now := time.Now()
			if !lastProgress.IsZero() && now.Sub(lastProgress) < 200*time.Millisecond && progress < 1 && progress-lastPct < 0.01 {
				return
			}
			lastProgress = now
			lastPct = progress
			if p.Message != "" && p.Message != lastMsg {
				lastMsg = p.Message
				Logf(ctx, LogDebug, "[%s] %s", p.Phase, p.Message)
			}
			m.update(id, func(s *Snapshot) {
				s.Files[i].Phase = p.Phase
				s.Files[i].Progress = progress
				s.Files[i].Message = p.Message
			})
		}
		var res media.Result
		var err error
		if req.Online != nil {
			cfg := online.Config{}
			if m.onlineCfg != nil {
				cfg = m.onlineCfg()
			}
			res, err = media.ProcessOnline(ctx, path, media.OnlineOptions{
				PrimaryLang:   req.PrimaryLang,
				SecondaryLang: req.SecondaryLang,
				SkipExisting:  req.SkipExisting,
				Style:         req.Style,
				Primary:       req.Online.Primary,
				Secondary:     req.Online.Secondary,
			}, cfg, m.lookup, progress)
		} else {
			res, err = media.ProcessFile(ctx, path, opt, progress)
		}
		if err != nil {
			if ctx.Err() != nil {
				m.update(id, func(s *Snapshot) {
					s.Status = StatusCancelled
					s.Message = "已取消"
					for j := range s.Files {
						if s.Files[j].Status == StatusQueued || s.Files[j].Status == StatusRunning {
							s.Files[j].Status = StatusCancelled
							s.Files[j].Message = "已取消"
						}
					}
				})
				return
			}
			Logf(ctx, LogError, "失败（%s）：%v", time.Since(fileStart).Round(100*time.Millisecond), err)
			m.update(id, func(s *Snapshot) {
				s.Files[i].Status = StatusError
				s.Files[i].Error = err.Error()
				s.Files[i].Message = "失败"
				s.Done++
			})
			continue
		}
		Logf(ctx, LogInfo, "完成（%s）：%s", time.Since(fileStart).Round(100*time.Millisecond), firstNonEmpty(res.Output, "已跳过"))
		m.update(id, func(s *Snapshot) {
			s.Files[i].Status = StatusDone
			s.Files[i].Progress = 1
			s.Files[i].Output = res.Output
			if res.Skipped {
				s.Files[i].Message = "已跳过"
			} else {
				s.Files[i].Message = "完成"
			}
			s.Done++
		})
	}
	m.update(id, func(s *Snapshot) {
		errCount := 0
		for _, f := range s.Files {
			if f.Status == StatusError {
				errCount++
			}
		}
		if errCount > 0 {
			s.Status = StatusError
			s.Message = fmt.Sprintf("完成，%d 个失败", errCount)
		} else {
			s.Status = StatusDone
			s.Message = "全部完成"
		}
	})
}

func (m *Manager) update(id string, fn func(*Snapshot)) {
	m.mu.Lock()
	r, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	fn(&r.snap)
	snap := cloneSnap(r.snap)
	m.mu.Unlock()
	m.broadcast(snap)
}

func (m *Manager) broadcast(snap Snapshot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch := range m.subs {
		select {
		case ch <- snap:
		default:
			// The subscriber is behind. Drop one stale snapshot so the latest
			// progress, including the finished state, is not lost.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- snap:
			default:
			}
		}
	}
}

func cloneSnap(s Snapshot) Snapshot {
	cp := s
	cp.Files = append([]FileState(nil), s.Files...)
	return cp
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
