package download

import (
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/mogumc/oshind/types"
)

// Phase 是界面用的任务阶段，由引擎状态折算而来。
// 引擎状态（PENDING/PROBING/DOWNLOADING/VERIFYING/COMPLETED/FAILED/
// PAUSED/RESUMING/CANCELLED）对用户太细，界面上只区分「在跑 / 排队 /
// 停下来 / 完成 / 失败」这几种，避免每个引擎内部状态都长出一个标签。
type Phase int

const (
	PhaseQueued   Phase = iota // 排队等待并发空位
	PhaseRunning               // 探测、下载、校验中
	PhasePaused                // 用户暂停，可续传
	PhaseDone                  // 下载并校验完成
	PhaseFailed                // 出错
	PhaseCanceled              // 用户取消
)

// String 用于日志，界面文案走 i18n
func (p Phase) String() string {
	switch p {
	case PhaseQueued:
		return "queued"
	case PhaseRunning:
		return "running"
	case PhasePaused:
		return "paused"
	case PhaseDone:
		return "done"
	case PhaseFailed:
		return "failed"
	case PhaseCanceled:
		return "canceled"
	default:
		return "unknown"
	}
}

// Entry 是界面持有的任务记录。
//
// 与引擎的关系：引擎只认自己的 taskID，而「排队」阶段任务还没进引擎，
// 恢复后引擎会换一个新 taskID。所以界面用自己的自增 ID 作主键，
// EngineID 是可变的字段——换过一次就跟着换。
//
// 字段全部导出但只读：Manager 返回的是副本，界面随便读；
// 所有写入都发生在 Manager 的锁内。
type Entry struct {
	ID       int64  // 界面主键，自增，永不变
	EngineID string // 引擎任务 ID，排队阶段为空
	URL      string
	FileName string // 探测到之前的占位名（取自 URL）
	Dir      string // 输出目录（提交时固化，后续改设置不影响已提交任务）

	Phase Phase

	// 以下为引擎汇报值的快照，每帧由 refreshFromEngine 刷新
	Downloaded int64
	Total      int64
	Speed      float64
	Chunks     int
	Active     int
	VerifyNote string // 校验结果摘要（通过/跳过/失败）
	ErrText    string

	CreatedAt time.Time
	DoneAt    time.Time

	// Sources 记录多来源地址（同一文件可能来自多个 CDN）
	Sources []string
}

// Progress 返回 0-1 的进度。总大小未知时返回 -1，交给界面画不确定态。
func (e Entry) Progress() float64 {
	if e.Total <= 0 {
		if e.Phase == PhaseDone {
			return 1
		}
		return -1
	}
	p := float64(e.Downloaded) / float64(e.Total)
	if p > 1 {
		p = 1
	}
	return p
}

// IsActive 是否在跑或排队——这两种状态都还没停，控制器要允许暂停/取消。
func (e Entry) IsActive() bool {
	return e.Phase == PhaseRunning || e.Phase == PhaseQueued
}

// snapshot 是引擎任务的只读快照
type snapshot struct {
	phase      Phase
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
func readTask(task *types.DownloadTask) snapshot {
	snap := task.Snapshot()
	s := snapshot{
		downloaded: snap.Downloaded,
		total:      snap.Size,
		active:     int(snap.ActiveThreads),
		chunks:     snap.ChunkCount,
		fileName:   snap.FileName,
	}

	switch snap.Status {
	case types.TaskStatusCompleted:
		s.phase = PhaseDone
	case types.TaskStatusFailed:
		s.phase = PhaseFailed
	case types.TaskStatusPaused:
		s.phase = PhasePaused
	case types.TaskStatusCancelled:
		s.phase = PhaseCanceled
	default:
		s.phase = PhaseRunning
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

// ---- 纯函数辅助 ----

// HasSupportedScheme 判断是不是引擎支持的协议
func HasSupportedScheme(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	for _, prefix := range []string{"http://", "https://", "ftp://", "sftp://"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// FileNameFromURL 从 URL 末段猜文件名，仅用于探测完成前的占位显示
func FileNameFromURL(rawURL string) string {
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

// instantSpeed 由字节差与时间差算瞬时速度；时间差太小时返回 0，表示这轮不可用。
func instantSpeed(downloaded, prev int64, elapsed float64) (float64, bool) {
	if elapsed <= 0.05 {
		return 0, false
	}
	delta := downloaded - prev
	if delta < 0 {
		delta = 0
	}
	return float64(delta) / elapsed, true
}

// smoothSpeed 一阶平滑，避免数字疯狂跳动。prev 为 0 时直接采用新值。
func smoothSpeed(prev, next float64) float64 {
	if prev > 0 {
		return prev*0.6 + next*0.4
	}
	return next
}

// speedChanged 判断速度变化是否大到值得重绘，避免每帧都刷。
func speedChanged(prev, next float64) bool {
	return math.Abs(next-prev) > 1024
}
