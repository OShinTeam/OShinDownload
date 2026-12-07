package main

// 这组测试把界面渲染成 PNG，用来在没有窗口的环境里检查布局。
// 走的是 mygo 自带的无头渲染器（ui.NewTester + Tester.Image），
// 不需要开窗口、不需要截屏工具。
//
//	go test -run TestRenderScreens -v
//
// 产物落在 ./_render/ 下。

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OShinTeam/OShinDownload/internal/config"
	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/theme"
)

// renderApplication 造一个用于渲染的 application：
// 配置写临时目录，不碰真实用户数据。
func renderApplication(t *testing.T) *application {
	t.Helper()
	dir := t.TempDir()
	store := config.Load(filepath.Join(dir, "settings.json"))
	a := newApplication(store, dir)
	a.ready = true
	return a
}

// seedTasks 塞一批各状态的任务，覆盖卡片的每种形态。
// 走 Manager.Restore，跟真实载入路径一致（不直接摸 items）。
func seedTasks(a *application) {
	now := time.Now()
	var seed []download.Entry
	mk := func(id int64, phase download.Phase, name string, done, total int64, speed float64, extra func(*download.Entry)) {
		e := download.Entry{
			ID:         id,
			URL:        "https://example.com/files/" + name,
			FileName:   name,
			Dir:        a.store.Get().DownloadDir,
			Phase:      phase,
			Downloaded: done,
			Total:      total,
			Speed:      speed,
			Chunks:     8,
			Active:     8,
			CreatedAt:  now.Add(-time.Duration(id) * time.Minute),
		}
		if extra != nil {
			extra(&e)
		}
		seed = append(seed, e)
	}

	mk(1, download.PhaseRunning, "ubuntu-24.04.1-desktop-amd64.iso", 1_284_000_000, 2_150_000_000, 12.4e6, nil)
	mk(2, download.PhaseRunning, "archive-2024.tar.gz", 44_300_000, 180_000_000, 3.1e6, nil)
	mk(3, download.PhaseQueued, "report-final.pdf", 0, 8_400_000, 0, nil)
	mk(4, download.PhasePaused, "video-lecture-week03.mp4", 320_000_000, 900_000_000, 0, nil)
	mk(5, download.PhaseFailed, "dataset-part2.zip", 12_000_000, 64_000_000, 0, func(e *download.Entry) {
		e.ErrText = "connection reset by peer"
	})
	mk(6, download.PhaseDone, "font-pack.zip", 24_000_000, 24_000_000, 0, func(e *download.Entry) {
		e.DoneAt = now.Add(-25 * time.Minute)
		e.VerifyNote = "sha256"
	})
	mk(7, download.PhaseDone, "photo-set.zip", 130_000_000, 130_000_000, 0, func(e *download.Entry) {
		e.DoneAt = now.Add(-3 * time.Hour)
	})

	a.manager.Restore(seed)
}

// renderShell 用 shell 的真实构建路径渲染一帧，写出 PNG。
//
// shell.build 是未导出方法，这里用 shell 自己暴露的 page 容器重建同样的
// 组合：侧边栏 + 内容区 + 标题栏高度。布局参数与 createWindow 保持一致，
// 改了窗口尺寸记得同步。
func renderShell(t *testing.T, a *application, name string, width, height int, dark bool) string {
	t.Helper()

	view := func(c *ui.Context) {
		c.SetTheme(theme.Onevra(c))

		// 复刻 sidebar shell 的骨架：左侧固定宽度、右侧内容
		leftWidth := float32(236)
		header := float32(48)

		ui.Row(c).Fill().Background(c.Theme().Background).Children(func() {
			ui.Column(c).Width(leftWidth).Shrink(0).FillHeight().
				Background(c.Theme().Surface).Children(func() {
				a.sidebarView(c)
			})
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				// 标题栏区域
				ui.Row(c).FillWidth().Height(header).Shrink(0).
					Padding(0, c.Theme().Space(6)).AlignItems(ui.Center).Children(func() {
					a.contentTitle(c)
				})
				ui.Column(c).Fill().MinHeight(0).Children(func() { a.contentView(c) })
			})
		})
	}

	var tester *ui.Tester
	if dark {
		tester = ui.NewTesterWith(view, width, height, ui.TesterOptions{Dark: true})
	} else {
		tester = ui.NewTester(view, width, height)
	}

	outDir := filepath.Join("_render")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(outDir, name+".png")
	img := tester.Image()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	abs, _ := filepath.Abs(path)
	t.Logf("wrote %s (%dx%d)", abs, img.Bounds().Dx(), img.Bounds().Dy())
	return abs
}

func TestRenderScreens(t *testing.T) {
	// 渲染逻辑跟 GUI 无关，但 application 里的 manager 会起 goroutine
	for _, tab := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("tab%d", tab), func(t *testing.T) {
			a := renderApplication(t)
			seedTasks(a)
			a.tab = tab
			if tab != 2 {
				// 设置页要留 draft 与 store 一致，否则保存条一直是 dirty
				a.draft = a.store.Get()
			}
			renderShell(t, a, fmt.Sprintf("tab%d-light", tab), 1080, 720, false)
		})
	}

	t.Run("downloading-dark", func(t *testing.T) {
		a := renderApplication(t)
		seedTasks(a)
		a.tab = 0
		renderShell(t, a, "tab0-dark", 1080, 720, true)
	})

	t.Run("settings-dark", func(t *testing.T) {
		a := renderApplication(t)
		seedTasks(a)
		a.tab = 2
		a.draft = a.store.Get()
		renderShell(t, a, "tab2-dark", 1080, 720, true)
	})

	t.Run("empty", func(t *testing.T) {
		a := renderApplication(t)
		a.tab = 0
		renderShell(t, a, "tab0-empty", 1080, 720, false)
	})

	t.Run("narrow", func(t *testing.T) {
		a := renderApplication(t)
		seedTasks(a)
		a.tab = 0
		renderShell(t, a, "tab0-narrow", 820, 560, false)
	})
}

// TestRenderToasts 顺带看看提示条的观感
func TestRenderToast(t *testing.T) {
	a := renderApplication(t)
	a.toast("Downloaded font-pack.zip")
	abs := renderShell(t, a, "toast", 1080, 720, false)
	_ = abs
}

var _ = components.ToastTop
