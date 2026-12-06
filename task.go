package main

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mogumc/oshind/pkg/downloader"
	"github.com/mogumc/oshind/types"
)

// taskPhase 是界面用的任务阶段，由引擎状态折算而来。
// 引擎状态（PENDING/PROBING/DOWNLOADING/VERIFYING/COMPLETED/FAILED/
// PAUSED/RESUMING/CANCELLED）对用户太细，界面上只区分「在跑 / 排队 /
// 停下来 / 完成 / 失败」这几种，避免每个引擎内部状态都长出一个标签。
type taskPhase int

const (
	phaseQueued   taskPhase = iota // 排队等待并发空位
	phaseRunning                   // 探测、下载、校验中
	phasePaused                    // 用户暂停，可续传
	phaseDone                      // 下载并校验完成
	phaseFailed                    // 出错
	phaseCanceled                  // 用户取消
)

// String 用于日志，界面文案走 i18n
func (p taskPhase) String() string {
	switch p {
	case phaseQueued:
		return "queued"
	case phaseRunning:
		return "running"
	case phasePaused:
		return "paused"
	case phaseDone:
		return "done"
	case phaseFailed:
		return "failed"
	case phaseCanceled:
		return "canceled"
	default:
		return "unknown"
	}
}

// entry 是界面持有的任务记录。
//
// 与引擎的关系：引擎只认自己的 taskID，而「排队」阶段任务还没进引擎，
// 恢复（ResumeTask）后引擎会换一个新 taskID。所以界面用自己的自增 id
// 作主键，engineID 是可变的字段——换过一次就跟着换。
type entry struct {
	id       int64  // 界面主键，自增，永不变
	engineID string // 引擎任务 ID，排队阶段为空
	url      string
	fileName string // 探测到之前的占位名（取自 URL）
	dir      string // 输出目录（提交时固化，后续改设置不影响已提交任务）

	phase taskPhase

	// 以下为引擎汇报值的快照，每帧由 refreshFromEngine 刷新
	downloaded int64
	total      int64
	speed      float64
	chunks     int
	active     int
	verifyNote string // 校验结果摘要（通过/跳过/失败）
	errText    string

	createdAt time.Time
	doneAt    time.Time

	// source 记录多来源地址（同一文件可能来自多个 CDN）
	source []string
}

// progress 返回 0-1 的进度。总大小未知时返回 -1，交给界面画不确定态。
func (e *entry) progress() float64 {
	if e.total <= 0 {
		if e.phase == phaseDone {
			return 1
		}
		return -1
	}
	p := float64(e.downloaded) / float64(e.total)
	if p > 1 {
		p = 1
	}
	return p
}

// downloadManager 统一管理任务的生命周期与引擎交互。
//
// 并发模型：引擎自身的 SubmitDownload 是无上限的，界面需要「同时下载 N 个」
// 这种节奏，所以在管理层做一块并发闸门——超出的任务停在 phaseQueued，
// 由 pump() 在有任务结束时递补。
type downloadManager struct {
	mu    sync.Mutex
	items []*entry
	seq   int64

	// limit 同时下载任务数上限，随设置变化
	limit int

	// invalidate 请求界面重绘，由 app 注入。
	// 引擎在后台 goroutine 里跑，界面不会自己知道状态变了。
	invalidate func()
	// notify 下载完成/失败时提示，由 app 注入（可以弹系统通知）
	notify func(e *entry)
	// onTick 每轮轮询结束后调用，给托盘标题之类的外部展示同步用
	onTick func()

	// ticking 标记轮询 goroutine 是否已启动，只启动一次
	ticking bool
}

func newDownloadManager(limit int, invalidate func(), notify func(*entry)) *downloadManager {
	return &downloadManager{limit: limit, invalidate: invalidate, notify: notify}
}

// SetLimit 更新并发上限，变小后不会打断已在跑的，只是不再递补
func (m *downloadManager) SetLimit(limit int) {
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
func (m *downloadManager) List() []entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]entry, 0, len(m.items))
	for i := len(m.items) - 1; i >= 0; i-- {
		out = append(out, *m.items[i])
	}
	return out
}

// Counts 返回各阶段任务数，用于侧边栏角标与筛选
func (m *downloadManager) Counts() (running, queued, done, failed int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		switch e.phase {
		case phaseRunning:
			running++
		case phaseQueued:
			queued++
		case phaseDone:
			done++
		case phaseFailed, phaseCanceled:
			failed++
		}
	}
	return
}

// Find 按界面主键取任务副本
func (m *downloadManager) Find(id int64) (entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		if e.id == id {
			return *e, true
		}
	}
	return entry{}, false
}

// Add 新建任务。
// 空闲名额够就直接提交给引擎，否则先排队，由 pump 递补。
func (m *downloadManager) Add(rawURL string, cfg taskConfig) (int64, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0, fmt.Errorf("empty url")
	}
	if !hasSupportedScheme(rawURL) {
		return 0, fmt.Errorf("unsupported scheme")
	}

	m.mu.Lock()
	m.seq++
	e := &entry{
		id:        m.seq,
		url:       rawURL,
		fileName:  fileNameFromURL(rawURL),
		dir:       cfg.Dir,
		phase:     phaseQueued,
		createdAt: time.Now(),
	}
	m.items = append(m.items, e)
	id := e.id
	m.mu.Unlock()

	m.pump()
	m.fire()
	return id, nil
}

// Remove 删除任务。
// 还在跑的先取消再移除，否则引擎会在后台继续写文件，界面却已经找不到它了。
func (m *downloadManager) Remove(id int64) {
	m.mu.Lock()
	var target *entry
	for i, e := range m.items {
		if e.id == id {
			target = e
			m.items = append(m.items[:i], m.items[i+1:]...)
			break
		}
	}
	engineID := ""
	active := false
	if target != nil {
		engineID = target.engineID
		active = target.phase == phaseRunning || target.phase == phaseQueued
	}
	m.mu.Unlock()

	if engineID != "" && active {
		_ = engine().CancelTask(engineID)
	}
	m.pump()
	m.fire()
}

// Pause 暂停任务，保留断点。
// 排队中的任务直接标暂停即可，它还没进引擎。
func (m *downloadManager) Pause(id int64) {
	m.mu.Lock()
	var engineID string
	for _, e := range m.items {
		if e.id != id {
			continue
		}
		switch e.phase {
		case phaseQueued:
			e.phase = phasePaused
		case phaseRunning:
			engineID = e.engineID
			e.phase = phasePaused
		}
		break
	}
	m.mu.Unlock()

	if engineID != "" {
		// 引擎内部先把状态置 PAUSED 再 cancel，顺序不能反：
		// 反了会被 failTask 改写成 FAILED
		_ = engine().PauseTask(engineID)
	}
	m.fire()
}

// Resume 恢复暂停/失败的任务。
// 引擎的 ResumeTask 会移除旧任务再重新提交，拿到的是新 ID。
func (m *downloadManager) Resume(id int64, cfg taskConfig) error {
	m.mu.Lock()
	var target *entry
	for _, e := range m.items {
		if e.id == id {
			target = e
			break
		}
	}
	if target == nil {
		m.mu.Unlock()
		return fmt.Errorf("task not found")
	}
	// 排队中被暂停的任务没进过引擎，直接回队列
	if target.engineID == "" {
		target.phase = phaseQueued
		target.errText = ""
		m.mu.Unlock()
		m.pump()
		m.fire()
		return nil
	}
	engineID := target.engineID
	target.phase = phaseQueued // 先回队列，pump 会按名额重新提交
	target.errText = ""
	m.mu.Unlock()

	// 让引擎把旧任务清掉并丢掉断点以外的东西；重新提交交给 pump 做，
	// 这样「恢复」和「新建」共用同一条提交路径，不会被并发上限绕过
	_ = engine().CancelTask(engineID)
	m.pump()
	m.fire()
	return nil
}

// Cancel 取消任务：语义上放弃，不再续传
func (m *downloadManager) Cancel(id int64) {
	m.mu.Lock()
	var engineID string
	for _, e := range m.items {
		if e.id != id {
			continue
		}
		switch e.phase {
		case phaseQueued:
			e.phase = phaseCanceled
			e.doneAt = time.Now()
		case phaseRunning, phasePaused:
			engineID = e.engineID
			e.phase = phaseCanceled
			e.doneAt = time.Now()
		}
		break
	}
	m.mu.Unlock()

	if engineID != "" {
		_ = engine().CancelTask(engineID)
	}
	m.pump()
	m.fire()
}

// ClearFinished 清掉所有已完成/已取消/失败的任务记录（不动磁盘文件）
func (m *downloadManager) ClearFinished() int {
	m.mu.Lock()
	kept := m.items[:0]
	removed := 0
	for _, e := range m.items {
		switch e.phase {
		case phaseDone, phaseFailed, phaseCanceled:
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
func (m *downloadManager) pump() {
	for {
		m.mu.Lock()
		running := 0
		var next *entry
		for _, e := range m.items {
			switch e.phase {
			case phaseRunning:
				running++
			case phaseQueued:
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
		next.phase = phaseRunning
		id := next.id
		rawURL := next.url
		dir := next.dir
		src := append([]string(nil), next.source...)
		m.mu.Unlock()

		cfg := currentTaskConfig()
		cfg.Dir = dir
		cfg.Sources = src
		engineID, err := engine().SubmitDownload(rawURL, cfg.build(), nil)
		if err != nil {
			// 标失败并跳出循环：这一轮不再尝试，避免同一个任务被反复取出
			m.mu.Lock()
			for _, e := range m.items {
				if e.id == id {
					e.phase = phaseFailed
					e.errText = err.Error()
					e.doneAt = time.Now()
					break
				}
			}
			m.mu.Unlock()
			m.fire()
			return
		}
		m.mu.Lock()
		for _, e := range m.items {
			if e.id == id {
				e.engineID = engineID
				break
			}
		}
		m.mu.Unlock()
	}
}

// refreshFromEngine 把引擎状态同步进界面记录。
// 由轮询 goroutine 周期调用；没有变化的字段保持原样。
func (m *downloadManager) refreshFromEngine() bool {
	m.mu.Lock()
	targets := make([]*entry, 0, len(m.items))
	for _, e := range m.items {
		if e.engineID != "" {
			targets = append(targets, e)
		}
	}
	m.mu.Unlock()

	changed := false
	finished := make([]*entry, 0, 2)

	for _, e := range targets {
		task, ok := engine().GetTask(e.engineID)
		if !ok {
			continue
		}
		snapshot := readTask(task)

		m.mu.Lock()
		// 以快照为准刷新数值
		if e.downloaded != snapshot.downloaded || e.total != snapshot.total ||
			math.Abs(e.speed-snapshot.speed) > 512 || e.active != snapshot.active {
			changed = true
		}
		e.downloaded = snapshot.downloaded
		e.total = snapshot.total
		e.speed = snapshot.speed
		e.chunks = snapshot.chunks
		e.active = snapshot.active
		if snapshot.fileName != "" {
			e.fileName = snapshot.fileName
		}
		e.verifyNote = snapshot.verifyNote

		prev := e.phase
		switch snapshot.phase {
		case phaseDone:
			e.phase = phaseDone
			if prev != phaseDone {
				e.doneAt = time.Now()
				finished = append(finished, &entry{id: e.id, fileName: e.fileName, phase: phaseDone})
				changed = true
			}
			if e.total > 0 {
				e.downloaded = e.total
			}
		case phaseFailed:
			e.phase = phaseFailed
			if prev != phaseFailed {
				e.errText = snapshot.errText
				e.doneAt = time.Now()
				finished = append(finished, &entry{id: e.id, fileName: e.fileName, phase: phaseFailed})
				changed = true
			}
		case phaseCanceled:
			e.phase = phaseCanceled
			if prev != phaseCanceled {
				e.doneAt = time.Now()
				changed = true
			}
		case phasePaused:
			// 用户暂停优先：引擎侧因为 cancel 变 PAUSED 是预期内的
			if prev != phasePaused {
				e.phase = phasePaused
				changed = true
			}
		default:
			// 引擎在跑，界面若已被用户标暂停则保持暂停，不被拉回运行态
			if prev == phaseRunning {
				// 保持 running
			}
		}
		m.mu.Unlock()
	}

	for _, e := range finished {
		if m.notify != nil {
			m.notify(e)
		}
	}
	if changed {
		m.pump()
	}
	return changed
}

// taskSnapshot 是引擎任务的只读快照
type taskSnapshot struct {
	phase      taskPhase
	downloaded int64
	total      int64
	speed      float64
	chunks     int
	active     int
	fileName   string
	errText    string
	verifyNote string
}

// readTask 把引擎任务翻成界面快照。
// 走 DownloadTask.Snapshot()：引擎在下载 goroutine 里无锁写 FileName /
// Metadata / Verify，直接读字段是数据竞争。
// 速度引擎自己不算（ProgressInfo.Speed 没人写），由 ticker 差分得出。
func readTask(task *types.DownloadTask) taskSnapshot {
	snap := task.Snapshot()
	s := taskSnapshot{
		downloaded: snap.Downloaded,
		total:      snap.Size,
		active:     int(snap.ActiveThreads),
		chunks:     snap.ChunkCount,
		fileName:   snap.FileName,
	}

	switch snap.Status {
	case types.TaskStatusCompleted:
		s.phase = phaseDone
	case types.TaskStatusFailed:
		s.phase = phaseFailed
	case types.TaskStatusPaused:
		s.phase = phasePaused
	case types.TaskStatusCancelled:
		s.phase = phaseCanceled
	default:
		s.phase = phaseRunning
	}

	if s.total <= 0 && snap.FileSize > 0 {
		s.total = snap.FileSize
	}

	if v := snap.Verify; v != nil {
		switch {
		case v.Skipped:
			s.verifyNote = "skipped"
		case v.Passed:
			s.verifyNote = v.Method
		default:
			s.verifyNote = "failed"
		}
	}
	if snap.Error != nil {
		s.errText = snap.Error.Error()
	}
	return s
}

// ticker 启动后台轮询：每 400ms 拉一次引擎状态并请求重绘。
// 只在有活动任务时才需要重绘，空闲时几乎零开销。
func (m *downloadManager) startTicker() {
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
				if e.phase != phaseRunning || e.engineID == "" {
					delete(lastBytes, e.id)
					if e.speed != 0 {
						e.speed = 0
						changed = true
					}
					continue
				}
				prev, ok := lastBytes[e.id]
				if ok && elapsed > 0.05 {
					delta := e.downloaded - prev
					if delta < 0 {
						delta = 0
					}
					speed := float64(delta) / elapsed
					// 一阶平滑，避免数字疯狂跳动
					if e.speed > 0 {
						speed = e.speed*0.6 + speed*0.4
					}
					if math.Abs(speed-e.speed) > 1024 {
						changed = true
					}
					e.speed = speed
				}
				lastBytes[e.id] = e.downloaded
			}
			m.mu.Unlock()
			lastAt = now

			if m.onTick != nil {
				m.onTick()
			}
			active := m.hasActive()
			if changed && m.invalidate != nil {
				m.invalidate()
			}
			// 即使没有数值变化，只要有任务在跑也定时重绘：
			// 不确定态进度条、已用时间之类的东西会自己走
			if active && m.invalidate != nil {
				m.invalidate()
			}
		}
	}()
}

// hasActive 是否有正在跑的任务
func (m *downloadManager) hasActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		if e.phase == phaseRunning || e.phase == phaseQueued {
			return true
		}
	}
	return false
}

// hasRunning 是否有正在下载（非排队）的任务
func (m *downloadManager) hasRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.items {
		if e.phase == phaseRunning {
			return true
		}
	}
	return false
}

// PauseAll 暂停所有在跑/排队的任务
func (m *downloadManager) PauseAll() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.items))
	for _, e := range m.items {
		if e.phase == phaseRunning || e.phase == phaseQueued {
			ids = append(ids, e.id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Pause(id)
	}
}

// ResumeAll 恢复所有暂停的任务
func (m *downloadManager) ResumeAll() {
	m.mu.Lock()
	ids := make([]int64, 0, len(m.items))
	for _, e := range m.items {
		if e.phase == phasePaused {
			ids = append(ids, e.id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Resume(id, currentTaskConfig())
	}
}

// pulse 强制请求一次重绘（设置变更后用）
func (m *downloadManager) fire() {
	if m.invalidate != nil {
		m.invalidate()
	}
}

// ---- 辅助 ----

// hasSupportedScheme 判断是不是引擎支持的协议
func hasSupportedScheme(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	for _, prefix := range []string{"http://", "https://", "ftp://", "sftp://"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// fileNameFromURL 从 URL 末段猜文件名，仅用于探测完成前的占位显示
func fileNameFromURL(rawURL string) string {
	trimmed := rawURL
	if i := strings.IndexAny(trimmed, "?#"); i >= 0 {
		trimmed = trimmed[:i]
	}
	hadTrailingSlash := strings.HasSuffix(trimmed, "/")
	trimmed = strings.TrimSuffix(trimmed, "/")
	base := filepath.Base(trimmed)
	// 纯域名或空路径没有可信的文件名，直接把整个 URL 当占位名，
	// 别拿 host 冒充文件名误导用户
	if base == "." || base == "/" || base == "" || hadTrailingSlash {
		return rawURL
	}
	if len(base) > 120 {
		base = base[:120]
	}
	return base
}

// sortEntries 按创建时间排序（供导出或测试使用）
func sortEntries(items []entry) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].createdAt.Before(items[j].createdAt)
	})
}

// engine 返回下载引擎单例。
// 引擎内部自带任务表与锁，跟随进程生命周期，不需要显式关闭。
var (
	engineOnce sync.Once
	engineInst *downloader.Engine
)

func engine() *downloader.Engine {
	engineOnce.Do(func() {
		engineInst = downloader.NewEngine(nil)
	})
	return engineInst
}
