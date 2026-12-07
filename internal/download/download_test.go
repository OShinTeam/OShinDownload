package download

import "testing"

func TestFileNameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://example.com/files/a.zip":      "a.zip",
		"https://example.com/files/a.zip?x=1":  "a.zip",
		"https://example.com/files/a.zip#frag": "a.zip",
		"https://example.com/files/":           "https://example.com/files/",
	}
	for in, want := range cases {
		if got := FileNameFromURL(in); got != want {
			t.Errorf("FileNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHasSupportedScheme(t *testing.T) {
	for _, ok := range []string{"http://a", "HTTPS://a", "ftp://a", "sftp://a"} {
		if !HasSupportedScheme(ok) {
			t.Errorf("%q should be supported", ok)
		}
	}
	for _, bad := range []string{"magnet:?xt=1", "file:///x", "a.zip", ""} {
		if HasSupportedScheme(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestEntryProgress(t *testing.T) {
	if p := (Entry{Total: 0}).Progress(); p != -1 {
		t.Errorf("unknown total should be -1, got %v", p)
	}
	if p := (Entry{Total: 0, Phase: PhaseDone}).Progress(); p != 1 {
		t.Errorf("done should be 1, got %v", p)
	}
	if p := (Entry{Total: 200, Downloaded: 50}).Progress(); p != 0.25 {
		t.Errorf("want 0.25, got %v", p)
	}
	// 超过总量（多来源重复计数）要夹到 1
	if p := (Entry{Total: 100, Downloaded: 150}).Progress(); p != 1 {
		t.Errorf("over-count should clamp to 1, got %v", p)
	}
}

// TestPhaseString 日志用的短名保持稳定，改名会破坏日志检索
func TestPhaseString(t *testing.T) {
	cases := map[Phase]string{
		PhaseQueued:   "queued",
		PhaseRunning:  "running",
		PhasePaused:   "paused",
		PhaseDone:     "done",
		PhaseFailed:   "failed",
		PhaseCanceled: "canceled",
	}
	for p, want := range cases {
		if got := p.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", int(p), got, want)
		}
	}
}

// TestSmoothSpeed 一阶平滑：首帧直接采用，之后往新值靠但不过冲
func TestSmoothSpeed(t *testing.T) {
	if got := smoothSpeed(0, 100); got != 100 {
		t.Errorf("first sample should be adopted as-is, got %v", got)
	}
	got := smoothSpeed(100, 200)
	if want := 100*0.6 + 200*0.4; got != want {
		t.Errorf("smoothed = %v, want %v", got, want)
	}
	// 结果应该落在两个输入之间，不会过冲
	if got <= 100 || got >= 200 {
		t.Errorf("smoothed %v should stay between 100 and 200", got)
	}
}

// TestInstantSpeed 时间差太小时不给值（首帧 elapsed 可能是 0）
func TestInstantSpeed(t *testing.T) {
	if _, ok := instantSpeed(1000, 0, 0.01); ok {
		t.Error("elapsed below 50ms should be rejected")
	}
	v, ok := instantSpeed(1000, 0, 1.0)
	if !ok || v != 1000 {
		t.Errorf("want 1000/s, got %v (ok=%v)", v, ok)
	}
	// 进度回退（重试导致计数归零）不能算出负速度
	if v, _ := instantSpeed(0, 1000, 1.0); v != 0 {
		t.Errorf("backwards progress should clamp to 0, got %v", v)
	}
}

// TestDefaultConfig 兜底参数要与设置页默认值一致
func TestDefaultConfig(t *testing.T) {
	c := DefaultConfig()
	if c.Connections != 8 || c.ChunkSizeKB != 8192 {
		t.Errorf("DefaultConfig() = %+v，与设置页默认值不一致", c)
	}
}

// TestConfigBuild 任务目录优先于全局目录；没给的项留空交给引擎默认
func TestConfigBuild(t *testing.T) {
	c := Config{Dir: "/global", Connections: 4, ChunkSizeKB: 1024, UserAgent: "ua"}
	cfg := c.build("/task", nil)
	if cfg.OutputDir != "/task" || cfg.TempDir != "/task" {
		t.Errorf("任务目录应覆盖全局，实际 %q/%q", cfg.OutputDir, cfg.TempDir)
	}
	if cfg.MaxConnections != 4 {
		t.Errorf("MaxConnections = %d", cfg.MaxConnections)
	}
	if cfg.ChunkSize != 1024*1024 {
		t.Errorf("ChunkSize = %d", cfg.ChunkSize)
	}
	if cfg.Headers["User-Agent"] != "ua" {
		t.Errorf("User-Agent = %q", cfg.Headers["User-Agent"])
	}

	// dir 空时回落到全局目录
	cfg = c.build("", nil)
	if cfg.OutputDir != "/global" {
		t.Errorf("空目录应回落到全局，实际 %q", cfg.OutputDir)
	}
}

// TestManagerQueueGate 并发闸门：limit=1 时第二个任务必须留在排队态。
//
// 这里只验证排队判定，不真的提交给引擎——submit 会连网。
func TestManagerQueueGate(t *testing.T) {
	m := NewManager(1, DefaultConfig(), nil, nil)
	// 直接塞条目，绕过 Add（Add 会立刻 pump 去提交）
	m.Restore([]Entry{
		{ID: 1, URL: "https://example.com/a.zip", Phase: PhaseRunning},
		{ID: 2, URL: "https://example.com/b.zip", Phase: PhaseQueued},
	})
	running, queued, _, _ := m.Counts()
	if running != 1 || queued != 1 {
		t.Fatalf("Counts() = running %d queued %d，应为 1/1", running, queued)
	}
}

// TestManagerListReversed List 必须新的在上，界面靠这个决定显示顺序
func TestManagerListReversed(t *testing.T) {
	m := NewManager(2, DefaultConfig(), nil, nil)
	m.Restore([]Entry{
		{ID: 1, URL: "https://example.com/1.zip"},
		{ID: 2, URL: "https://example.com/2.zip"},
		{ID: 3, URL: "https://example.com/3.zip"},
	})
	list := m.List()
	if len(list) != 3 {
		t.Fatalf("List() 返回 %d 条", len(list))
	}
	for i, want := range []int64{3, 2, 1} {
		if list[i].ID != want {
			t.Errorf("list[%d].ID = %d，应为 %d", i, list[i].ID, want)
		}
	}
}

// TestManagerAddRejects 非法 URL 不该进队列
func TestManagerAddRejects(t *testing.T) {
	m := NewManager(1, DefaultConfig(), nil, nil)
	if _, err := m.Add("  ", "", nil); err == nil {
		t.Error("空 URL 应被拒绝")
	}
	if _, err := m.Add("magnet:?xt=1", "", nil); err == nil {
		t.Error("不支持的协议应被拒绝")
	}
	if n := len(m.List()); n != 0 {
		t.Errorf("被拒绝的任务不该进队列，实际 %d 条", n)
	}
}

// TestManagerClearFinished 只清已结束的，在跑的必须留着
func TestManagerClearFinished(t *testing.T) {
	m := NewManager(2, DefaultConfig(), nil, nil)
	m.Restore([]Entry{
		{ID: 1, Phase: PhaseRunning},
		{ID: 2, Phase: PhaseDone},
		{ID: 3, Phase: PhaseFailed},
		{ID: 4, Phase: PhaseCanceled},
		{ID: 5, Phase: PhaseQueued},
	})
	if n := m.ClearFinished(); n != 3 {
		t.Errorf("ClearFinished() = %d，应为 3", n)
	}
	list := m.List()
	if len(list) != 2 {
		t.Fatalf("清理后剩 %d 条，应为 2", len(list))
	}
	for _, e := range list {
		if e.Phase == PhaseDone || e.Phase == PhaseFailed || e.Phase == PhaseCanceled {
			t.Errorf("已结束的任务没被清掉：%d (%v)", e.ID, e.Phase)
		}
	}
}

// TestManagerRestoreSyncsSeq 恢复后 Add 不能撞号
func TestManagerRestoreSyncsSeq(t *testing.T) {
	m := NewManager(4, DefaultConfig(), nil, nil)
	m.Restore([]Entry{{ID: 7}, {ID: 3}})
	newID, err := m.Add("https://example.com/x.zip", "", nil)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if newID <= 7 {
		t.Errorf("新任务 ID = %d，应大于已有的最大 ID 7", newID)
	}
}

// TestManagerFind 按 ID 取副本，改副本不影响内部记录
func TestManagerFind(t *testing.T) {
	m := NewManager(2, DefaultConfig(), nil, nil)
	m.Restore([]Entry{{ID: 42, URL: "https://example.com/a.zip", Phase: PhasePaused}})

	got, ok := m.Find(42)
	if !ok {
		t.Fatal("Find(42) 未命中")
	}
	if got.Phase != PhasePaused {
		t.Errorf("Phase = %v", got.Phase)
	}
	got.Phase = PhaseDone // 改副本
	again, _ := m.Find(42)
	if again.Phase != PhasePaused {
		t.Error("Find 返回的必须是副本，改副本不该影响内部状态")
	}
	if _, ok := m.Find(999); ok {
		t.Error("不存在的 ID 应返回 false")
	}
}
