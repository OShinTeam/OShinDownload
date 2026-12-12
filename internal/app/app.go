// Package app 是界面层：应用状态、窗口生命周期与全部视图。
//
// 分层约定：
//   - 这个包只管「怎么显示、怎么响应交互」，不碰网络与磁盘
//   - 具体业务全部经 internal/download 的 Manager，设置经 internal/config
//   - 根目录的 main.go 只负责调用 Run()，不持有任何状态
package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/OShinTeam/OShinDownload/internal/config"
	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/sidebar"
	"github.com/oneo-me/onevra/source/theme"
)

// 应用标识。单实例锁、用户数据目录都靠它保持一致。
const (
	appName       = "OShinDownload"
	appIdentifier = "com.oshinteam.oshindownload"
)

// appVersion 返回界面显示的版本号。
// 单一来源是 mygo.json：main 启动时解析并注入 config，这里只负责取。
func appVersion() string { return config.AppVersion() }

// Run 是应用入口：装配环境、建窗口、进事件循环。
// 根目录的 main 只调这一个函数。
func Run() {
	mygo.App.SetName(appName)
	mygo.App.SetVersion(appVersion())

	// 用户数据目录固定到 identifier 下，避免不同产品的同名 app 互相覆盖配置
	configBase, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dataDir := filepath.Join(configBase, appIdentifier)
	mygo.App.SetPath(mygo.PathUserData, dataDir)

	store := config.Load(filepath.Join(dataDir, "settings.json"))

	// 外观与语言必须在建窗口前设好，否则启动瞬间会闪一下系统主题/语言再切过去
	mygo.Theme.SetSource(mygo.ThemeSource(store.Get().Appearance))
	i18n.SetLanguage(store.Get().Language)

	// 单实例：第二次启动把已有窗口唤回前台，而不是开第二个进程
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	a := newApplication(store, dataDir)

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnActivate(func(bool) {
		if a.ready {
			a.reopen()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.ready {
			a.reopen()
		}
	})
	mygo.App.WhenReady(a.start)

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// application 持有全部界面状态。
//
// 线程约束：manager 内部的引擎交互有自己的锁；这里其余字段都只在 UI 线程
// 读写。后台轮询通过 Window.Invalidate 把重绘请求投回主线程。
type application struct {
	store   *config.Store
	dataDir string
	manager *download.Manager

	shell    *sidebar.Shell
	tray     *mygo.Tray
	ready    bool
	quitting bool
	hidNote  bool // 是否已提示过「收进托盘」

	// 导航：0 下载中 1 已完成 2 设置
	tab int

	// 新建任务的输入框绑定值
	newURL   string
	inputErr string

	// 设置页的编辑副本：改了没保存，离开即丢弃
	draft config.Settings

	// 待确认删除的任务 id，0 表示没有
	confirmRemove int64

	// 待弹出的提示队列，由视图构建时消费
	pendingToasts []string
	// 批量清理的确认框
	confirmClear bool
}

func newApplication(store *config.Store, dataDir string) *application {
	a := &application{
		store:   store,
		dataDir: dataDir,
		draft:   store.Get(),
	}
	a.manager = download.NewManager(store.Get().MaxConcurrent, taskConfigFromSettings(store.Get()), a.invalidate, a.onTaskFinished)
	a.manager.SetOnTick(a.updateTrayTitle)
	return a
}

// taskConfigFromSettings 把设置映射成引擎参数
func taskConfigFromSettings(s config.Settings) download.Config {
	return download.Config{
		Dir:         s.DownloadDir,
		Connections: s.MaxConnections,
		ChunkSizeKB: s.ChunkSizeKB,
		UserAgent:   s.UserAgent,
	}
}

// invalidate 请求重绘，可从任意 goroutine 调用
func (a *application) invalidate() {
	if a.shell != nil {
		a.shell.Window().Invalidate()
	}
}

// start 应用就绪后的入口：建窗口、装托盘、起轮询
func (a *application) start() {
	a.ready = true
	a.createWindow()
	a.createTray()
	a.manager.StartTicker()
	a.updateTrayTitle()
}

// createWindow 创建主窗口。
// 用 sidebar shell：左侧导航常驻、右侧内容随页签切换；
// Windows 上拿 Mica 材质，标题栏由 shell 自己画，和系统按钮共用一行。
//
// LeftMaxWidth 必须给：shell 默认只在窗口右缘 -3 处封顶，不配上限就等于
// 没有上限，拖拽分隔条能把侧边栏拉到整窗宽、把内容区压成 0。400 是
// 「导航够宽但内容区仍可读」的折中值，窗口最小宽 820 时内容区还剩 420。
func (a *application) createWindow() {
	a.shell = sidebar.NewShell(sidebar.ShellOptions{
		Title:        appName,
		Width:        1080,
		Height:       720,
		MinWidth:     820,
		MinHeight:    560,
		StateKey:     "main",
		Theme:        theme.Onevra,
		LeftWidth:    236,
		LeftMaxWidth: 400,
		Left:         a.sidebarView,
		Content:      a.contentView,
		ContentTitle: a.contentTitle,
		LeftToolbar:  a.sidebarToolbar,
		Toasts:       components.ToastOptions{Placement: components.ToastTop},
	})
	a.shell.Window().OnClose(a.onWindowClose)

	// 拖入链接或 .txt 里的链接都能直接建任务：
	// 拖拽是下载工具绕不开的输入方式，比复制粘贴少一步
	a.shell.Window().OnFileDrop(func(e *mygo.FileDropEvent) {
		for _, path := range e.Paths {
			a.handleDroppedPath(path)
		}
	})
}

// handleDroppedPath 处理拖进窗口的文件。
// 目前只认 .txt（里面可能是一行链接），其余当作本地文件忽略：
// 本工具是下载器，不是 BT/本地分发客户端。
func (a *application) handleDroppedPath(path string) {
	if !strings.HasSuffix(strings.ToLower(path), ".txt") {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	dir := a.store.Get().DownloadDir
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if download.HasSupportedScheme(line) {
			_, _ = a.manager.Add(line, dir, nil)
		}
	}
}

// onWindowClose 决定关窗行为：收进托盘还是退出
func (a *application) onWindowClose(e *mygo.CloseEvent) {
	if a.quitting {
		return
	}
	if a.store.Get().CloseToTray && a.tray != nil {
		e.PreventDefault()
		a.shell.Window().Hide()
		if !a.hidNote {
			a.hidNote = true
			a.toast(i18n.Text("toast.hiddenToTray"))
		}
		return
	}
	mygo.App.Quit()
}

// reopen 把已隐藏的窗口唤回前台
func (a *application) reopen() {
	if a.shell == nil {
		return
	}
	win := a.shell.Window()
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
	a.updateDock()
}

// updateDock 在 macOS 上按窗口可见性处理 Dock 图标
func (a *application) updateDock() {
	if runtime.GOOS != "darwin" {
		return
	}
	if a.shell != nil && a.shell.Window().IsVisible() {
		mygo.App.Dock.Show()
	}
}

// toast 弹一条一次性提示。
//
// 提示只能在下一次构建帧时交给 MyGo（Context.Toast 是帧内 API），
// 而调用方可能在回调里、也可能在 goroutine 里，所以先入队、由
// flushToasts 在视图构建时统一取出。队列有上限，异常循环不会撑爆内存。
func (a *application) toast(msg string) {
	if msg == "" {
		return
	}
	a.pendingToasts = append(a.pendingToasts, msg)
	if len(a.pendingToasts) > 8 {
		a.pendingToasts = a.pendingToasts[len(a.pendingToasts)-8:]
	}
	a.invalidate()
}

// flushToasts 在视图里把排队的提示交给 MyGo。
// 必须在 root 构建时调用一次，每帧只取一次快照。
func (a *application) flushToasts(c *ui.Context) {
	if len(a.pendingToasts) == 0 {
		return
	}
	queue := a.pendingToasts
	a.pendingToasts = nil
	for _, msg := range queue {
		c.Toast(msg)
	}
}

// onTaskFinished 任务结束时提示用户。
//
// 只在窗口不可见时发系统通知：可见时帧内 toast 已经够了，
// 再弹系统通知是重复打扰。
func (a *application) onTaskFinished(e download.Entry) {
	if e.Phase != download.PhaseDone {
		return
	}
	visible := a.shell != nil && a.shell.Window().IsVisible() && a.shell.Window().IsFocused()
	if visible {
		a.toast(i18n.Text("toast.finished", e.FileName))
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title:  appName,
		Body:   i18n.Text("toast.finished", e.FileName),
		Group:  "downloads",
		Silent: false,
	})
	n.OnClick(func() { a.reopen() })
	_ = n.Show()
}
