package job

import (
	"context"
	"fmt"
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
	if len(items) == 0 {
		return Snapshot{}, fmt.Errorf("没有可处理的项目")
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	files := make([]FileState, len(items))
	for i, it := range items {
		files[i] = FileState{Path: it.Key, Label: it.Label, Status: StatusQueued, Message: "等待中"}
	}
	snap := Snapshot{ID: id, Title: title, Kind: kind, Status: StatusQueued, CreatedAt: time.Now(), Files: files, Total: len(files), Message: "排队中"}
	m.mu.Lock()
	m.jobs[id] = &run{snap: snap, cancel: cancel}
	m.order = append(m.order, id)
	m.trimLocked()
	m.mu.Unlock()
	m.broadcast(snap)
	go func() {
		defer cancel()
		m.update(id, func(s *Snapshot) { s.Status = StatusRunning; s.Message = "处理中" })
		for i := range items {
			if ctx.Err() != nil {
				m.markCancelled(id)
				break
			}
			m.update(id, func(s *Snapshot) {
				s.Files[i].Status = StatusRunning
				s.Files[i].Message = "处理中"
			})
			var last time.Time
			report := func(p float64, msg string) {
				now := time.Now()
				if p < 1 && now.Sub(last) < 200*time.Millisecond {
					return
				}
				last = now
				m.update(id, func(s *Snapshot) {
					s.Files[i].Progress = p
					if msg != "" {
						s.Files[i].Message = msg
					}
				})
			}
			res, err := runSafe(ctx, i, report, fn)
			if err != nil && ctx.Err() != nil {
				m.markCancelled(id)
				break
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
		if ctx.Err() == nil {
			m.finish(id)
		}
		if onFinish != nil {
			if s, ok := m.Get(id); ok {
				onFinish(s)
			}
		}
	}()
	return snap, nil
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
	m.mu.Lock()
	m.jobs[id] = &run{snap: snap, cancel: cancel}
	m.order = append(m.order, id)
	m.trimLocked()
	m.mu.Unlock()
	m.broadcast(snap)
	go func() {
		m.execute(ctx, id, req)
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
			m.update(id, func(s *Snapshot) {
				s.Files[i].Status = StatusError
				s.Files[i].Error = err.Error()
				s.Files[i].Message = "失败"
				s.Done++
			})
			continue
		}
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
		}
	}
}

func cloneSnap(s Snapshot) Snapshot {
	cp := s
	cp.Files = append([]FileState(nil), s.Files...)
	return cp
}
