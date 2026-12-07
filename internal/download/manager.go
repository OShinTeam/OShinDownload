package download

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Manager 统一管理任务的生命周期与引擎交互。
//
// 并发模型：引擎自身的 SubmitDownload 是无上限的，界面需要「同时下载 N 个」
// 这种节奏，所以在管理层做一块并发闸门——超出的任务停在 PhaseQueued，
// 由 pump() 在有任务结束时递补。
type Manager struct {
	mu    sync.Mutex
	items []*Entry
	seq   int64

	// limit 同时下载任务数上限，随设置变化
	limit int

	// baseConfig 提交任务时的默认参数，由界面在设置保存时通过 SetConfig 更新
	baseConfig Config

	// invalidate 请求界面重绘，由 app 注入。
	// 引擎在后台 goroutine 里跑，界面不会自己知道状态变了。
	invalidate func()
	// notify 下载完成/失败时提示，由 app 注入（可以弹系统通知）
	notify func(Entry)
	// onTick 每轮轮询结束后调用，给托盘标题之类的外部展示同步用
	onTick func()

	// ticking 标记轮询 goroutine 是否已启动，只启动一次
	ticking bool
}

// NewManager 建一个任务管理器。
// limit < 1 会被拉成 1，否则队列永远动不了。
func NewManager(limit int, base Config, invalidate func(), notify func(Entry)) *Manager {
	if limit < 1 {
		limit = 1
	}
	return &Manager{
		limit:      limit,
		baseConfig: base,
		invalidate: invalidate,
		notify:     notify,
	}
}

// SetOnTick 注入每轮轮询后的回调（托盘标题用）。
// 单独一个 setter 是因为回调往往在 Manager 建好之后才存在。
func (m *Manager) SetOnTick(fn func()) {
	m.mu.Lock()
	m.onTick = fn
	m.mu.Unlock()
}

// SetConfig 更新后续任务的默认提交参数。
// 已在跑/已排队的任务不受影响——它们的目录在 Add 时就固化了。
func (m *Manager) SetConfig(cfg Config) {
	m.mu.Lock()
	m.baseConfig = cfg
	m.mu.Unlock()
}

// Config 返回当前默认提交参数的副本
func (m *Manager) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.baseConfig
}

// SetLimit 更新并发上限，变小后不会打断已在跑的，只是不再递补
func (m *Manager) SetLimit(limit int) {
	if limit < 1 {
		limit = 1
	}
	m.mu.Lock()
	m.limit = limit
	m.mu.Unlock()
	m.pump()
	m.fire()
}

// List 返回任务快照（倒序，新的在上）。
// 返回的是副本，界面随便读，不必担心与轮询 goroutine 抢数据。
func (m *Manager) List() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entry, 0, len(m.items))
	for i := len(m.items) - 1; i >= 0; i-- {
		out = append(out, *m.items[i])
	}
	return out
}

// Counts 返回各阶段任务数，用于侧边栏角标与筛选
func (m *Manager) Counts() (running, queued, done, failed int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		switch e.Phase {
		case PhaseRunning:
			running++
		case PhaseQueued:
			queued++
		case PhaseDone:
			done++
		case PhaseFailed, PhaseCanceled:
			failed++
		}
	}
	return
}

// Find 按界面主键取任务副本
func (m *Manager) Find(id int64) (Entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		if e.ID == id {
			return *e, true
		}
	}
	return Entry{}, false
}

// Add 新建任务。
// 空闲名额够就直接提交给引擎，否则先排队，由 pump 递补。
func (m *Manager) Add(rawURL string, dir string, sources []string) (int64, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0, fmt.Errorf("empty url")
	}
	if !HasSupportedScheme(rawURL) {
		return 0, fmt.Errorf("unsupported scheme")
	}

	m.mu.Lock()
	if dir == "" {
		dir = m.baseConfig.Dir
	}
	m.seq++
	e := &Entry{
		ID:        m.seq,
		URL:       rawURL,
		FileName:  FileNameFromURL(rawURL),
		Dir:       dir,
		Phase:     PhaseQueued,
		CreatedAt: time.Now(),
		Sources:   append([]string(nil), sources...),
	}
	m.items = append(m.items, e)
	id := e.ID
	m.mu.Unlock()

	m.pump()
	m.fire()
	return id, nil
}

// Remove 删除任务。
// 还在跑的先取消再移除，否则引擎会在后台继续写文件，界面却已经找不到它了。
func (m *Manager) Remove(id int64) {
	m.mu.Lock()
	var target *Entry
	for i, e := range m.items {
		if e.ID == id {
			target = e
			m.items = append(m.items[:i], m.items[i+1:]...)
			break
		}
	}
	engineID := ""
	active := false
	if target != nil {
		engineID = target.EngineID
		active = target.Phase == PhaseRunning || target.Phase == PhaseQueued
	}
	m.mu.Unlock()

	if engineID != "" && active {
		_ = Engine().CancelTask(engineID)
	}
	m.pump()
	m.fire()
}

// Pause 暂停任务，保留断点。
// 排队中的任务直接标暂停即可，它还没进引擎。
func (m *Manager) Pause(id int64) {
	m.mu.Lock()
	var engineID string
	for _, e := range m.items {
		if e.ID != id {
			continue
		}
		switch e.Phase {
		case PhaseQueued:
			e.Phase = PhasePaused
		case PhaseRunning:
			engineID = e.EngineID
			e.Phase = PhasePaused
		}
		break
	}
	m.mu.Unlock()

	if engineID != "" {
		// 引擎内部先把状态置 PAUSED 再 cancel，顺序不能反：
		// 反了会被 failTask 改写成 FAILED
		_ = Engine().PauseTask(engineID)
	}
	m.fire()
}

// Resume 恢复暂停/失败的任务。
// 引擎的 ResumeTask 会移除旧任务再重新提交，拿到的是新 ID。
// 这里走「取消旧任务 + 回队列」再让 pump 重新提交，
// 这样「恢复」和「新建」共用同一条提交路径，不会被并发上限绕过。
func (m *Manager) Resume(id int64) error {
	m.mu.Lock()
	var target *Entry
	for _, e := range m.items {
		if e.ID == id {
			target = e
			break
		}
	}
	if target == nil {
		m.mu.Unlock()
		return fmt.Errorf("task not found")
	}
	// 排队中被暂停的任务没进过引擎，直接回队列
	if target.EngineID == "" {
		target.Phase = PhaseQueued
		target.ErrText = ""
		m.mu.Unlock()
		m.pump()
		m.fire()
		return nil
	}
	engineID := target.EngineID
	target.Phase = PhaseQueued // 先回队列，pump 会按名额重新提交
	target.ErrText = ""
	m.mu.Unlock()

	// 让引擎把旧任务清掉并丢掉断点以外的东西；重新提交交给 pump 做
	_ = Engine().CancelTask(engineID)
	m.pump()
	m.fire()
	return nil
}

// Cancel 取消任务：语义上放弃，不再续传
func (m *Manager) Cancel(id int64) {
	m.mu.Lock()
	var engineID string
	for _, e := range m.items {
		if e.ID != id {
			continue
		}
		switch e.Phase {
		case PhaseQueued:
			e.Phase = PhaseCanceled
			e.DoneAt = time.Now()
		case PhaseRunning, PhasePaused:
			engineID = e.EngineID
			e.Phase = PhaseCanceled
			e.DoneAt = time.Now()
		}
		break
	}
	m.mu.Unlock()

	if engineID != "" {
		_ = Engine().CancelTask(engineID)
	}
	m.pump()
	m.fire()
}

// ClearFinished 清掉所有已完成/已取消/失败的任务记录（不动磁盘文件）
func (m *Manager) ClearFinished() int {
	m.mu.Lock()
	kept := m.items[:0]
	removed := 0
	for _, e := range m.items {
		switch e.Phase {
		case PhaseDone, PhaseFailed, PhaseCanceled:
			removed++
		default:
			kept = append(kept, e)
		}
	}
	m.items = kept
	m.mu.Unlock()
	m.fire()
	return removed
}

// pump 在并发名额有空时提交排队任务。
// 反复调用直到没有可提交的，或者名额用尽。
//
// 提交同步失败（协议不支持、URL 非法）时必须把任务移出队列，
// 否则下一轮循环还会挑中它，变成死循环。
func (m *Manager) pump() {
	for {
		m.mu.Lock()
		running := 0
		var next *Entry
		for _, e := range m.items {
			switch e.Phase {
			case PhaseRunning:
				running++
			case PhaseQueued:
				// 队列按创建顺序（items 本身就是追加顺序）
				if next == nil {
					next = e
				}
			}
		}
		if next == nil || running >= m.limit {
			m.mu.Unlock()
			return
		}
		next.Phase = PhaseRunning
		id := next.ID
		rawURL := next.URL
		dir := next.Dir
		src := append([]string(nil), next.Sources...)
		cfg := m.baseConfig
		m.mu.Unlock()

		engineID, err := Engine().SubmitDownload(rawURL, cfg.build(dir, src), nil)
		if err != nil {
			// 标失败并跳出循环：这一轮不再尝试，避免同一个任务被反复取出
			m.mu.Lock()
			for _, e := range m.items {
				if e.ID == id {
					e.Phase = PhaseFailed
					e.ErrText = err.Error()
					e.DoneAt = time.Now()
					break
				}
			}
			m.mu.Unlock()
			m.fire()
			return
		}
		m.mu.Lock()
		for _, e := range m.items {
			if e.ID == id {
				e.EngineID = engineID
				break
			}
		}
		m.mu.Unlock()
	}
}

// refreshFromEngine 把引擎状态同步进界面记录。
// 由轮询 goroutine 周期调用；没有变化的字段保持原样。
// 返回是否有值得重绘的数值变化。
func (m *Manager) refreshFromEngine() bool {
	m.mu.Lock()
	targets := make([]*Entry, 0, len(m.items))
	for _, e := range m.items {
		if e.EngineID != "" {
			targets = append(targets, e)
		}
	}
	m.mu.Unlock()

	changed := false
	finished := make([]Entry, 0, 2)

	for _, e := range targets {
		task, ok := Engine().GetTask(e.EngineID)
		if !ok {
			continue
		}
		snap := readTask(task)

		m.mu.Lock()
		// 以快照为准刷新数值
		if e.Downloaded != snap.downloaded || e.Total != snap.total ||
			speedChanged(e.Speed, snap.speed) || e.Active != snap.active {
			changed = true
		}
		e.Downloaded = snap.downloaded
		e.Total = snap.total
		e.Speed = snap.speed
		e.Chunks = snap.chunks
		e.Active = snap.active
		if snap.fileName != "" {
			e.FileName = snap.fileName
		}
		e.VerifyNote = snap.verifyNote

		prev := e.Phase
		switch snap.phase {
		case PhaseDone:
			e.Phase = PhaseDone
			if prev != PhaseDone {
				e.DoneAt = time.Now()
				finished = append(finished, Entry{ID: e.ID, FileName: e.FileName, Phase: PhaseDone})
				changed = true
			}
			if e.Total > 0 {
				e.Downloaded = e.Total
			}
		case PhaseFailed:
			e.Phase = PhaseFailed
			if prev != PhaseFailed {
				e.ErrText = snap.errText
				e.DoneAt = time.Now()
				finished = append(finished, Entry{ID: e.ID, FileName: e.FileName, Phase: PhaseFailed})
				changed = true
			}
		case PhaseCanceled:
			e.Phase = PhaseCanceled
			if prev != PhaseCanceled {
				e.DoneAt = time.Now()
				changed = true
			}
		case PhasePaused:
			// 用户暂停优先：引擎侧因为 cancel 变 PAUSED 是预期内的
			if prev != PhasePaused {
				e.Phase = PhasePaused
				changed = true
			}
		default:
			// 引擎在跑，界面若已被用户标暂停则保持暂停，不被拉回运行态
		}
		m.mu.Unlock()
	}

	m.mu.Lock()
	notify := m.notify
	m.mu.Unlock()
	for _, e := range finished {
		if notify != nil {
			notify(e)
		}
	}
	if changed {
		m.pump()
	}
	return changed
}

// StartTicker 启动后台轮询：每 400ms 拉一次引擎状态并请求重绘。
// 只在有活动任务时才需要重绘，空闲时几乎零开销。
func (m *Manager) StartTicker() {
	m.mu.Lock()
	if m.ticking {
		m.mu.Unlock()
		return
	}
	m.ticking = true
	m.mu.Unlock()

	go func() {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		lastBytes := make(map[int64]int64)
		lastAt := time.Now()
		for range ticker.C {
			now := time.Now()
			elapsed := now.Sub(lastAt).Seconds()
			changed := m.refreshFromEngine()

			// 速度由差分算：引擎不填 Speed，而且差分能天然平滑掉抖动
			m.mu.Lock()
			for _, e := range m.items {
				if e.Phase != PhaseRunning || e.EngineID == "" {
					delete(lastBytes, e.ID)
					if e.Speed != 0 {
						e.Speed = 0
						changed = true
					}
					continue
				}
				prev, ok := lastBytes[e.ID]
				if ok {
					if inst, valid := instantSpeed(e.Downloaded, prev, elapsed); valid {
						next := smoothSpeed(e.Speed, inst)
						if speedChanged(e.Speed, next) {
							changed = true
						}
						e.Speed = next
					}
				}
				lastBytes[e.ID] = e.Downloaded
			}
			onTick := m.onTick
			invalidate := m.invalidate
			m.mu.Unlock()
			lastAt = now

			if onTick != nil {
				onTick()
			}
			if invalidate == nil {
				continue
			}
			if changed {
				invalidate()
			}
			// 即使没有数值变化，只要有任务在跑也定时重绘：
			// 不确定态进度条、已用时间之类的东西会自己走
			if m.HasActive() {
				invalidate()
			}
		}
	}()
}

// HasActive 是否有正在跑或排队的任务
func (m *Manager) HasActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		if e.Phase == PhaseRunning || e.Phase == PhaseQueued {
			return true
		}
	}
	return false
}

// Restore 用给定列表替换当前任务表，并同步自增主键。
//
// 用途是有序恢复：从持久化状态载入上次会话的任务时，ID 必须原样保留，
// 且后续 Add 不能撞号。这里刻意不触发 pump——恢复出来的任务由调用方
// 决定何时开始跑（渲染测试就是用它注入样例数据）。
func (m *Manager) Restore(entries []Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = make([]*Entry, 0, len(entries))
	var maxID int64
	for i := range entries {
		e := entries[i]
		if e.Sources != nil {
			e.Sources = append([]string(nil), e.Sources...)
		}
		m.items = append(m.items, &e)
		if e.ID > maxID {
			maxID = e.ID
		}
	}
	if maxID > m.seq {
		m.seq = maxID
	}
}

// PauseAll 暂停所有在跑/排队的任务
func (m *Manager) PauseAll() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.items))
	for _, e := range m.items {
		if e.Phase == PhaseRunning || e.Phase == PhaseQueued {
			ids = append(ids, e.ID)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Pause(id)
	}
}

// ResumeAll 恢复所有暂停的任务
func (m *Manager) ResumeAll() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.items))
	for _, e := range m.items {
		if e.Phase == PhasePaused {
			ids = append(ids, e.ID)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Resume(id)
	}
}

// fire 强制请求一次重绘（设置变更后用）
func (m *Manager) fire() {
	m.mu.Lock()
	invalidate := m.invalidate
	m.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}
