package main

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/OShinTeam/OShinDownload/internal/format"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"
)

// sidebarView 左侧导航。
//
// 布局从上到下：应用标识 → 三个导航项 → 底部汇总（在 LeftToolbar 里）。
// 顶部留出 shell 浮动标题栏的高度，否则第一行会被标题栏压住。
func (a *application) sidebarView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(sidebar.HeaderHeight(c)+t.Space(2), t.Space(2), t.Space(2), t.Space(2)).
		Children(func() {

		// 应用标识：图标块 + 名字 + 版本提示
		ui.Row(c).FillWidth().Gap(t.Space(2)).Padding(t.Space(1), t.Space(2)).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(t.Space(7), t.Space(7)).Radius(t.Space(2)).Background(t.Accent).
				Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				components.Icon(c, lucide.ArrowDown()).Size(t.Space(4), t.Space(4)).TextColor(t.AccentText)
			})
			ui.Column(c).Gap(0).MinWidth(0).Shrink(1).Children(func() {
				components.Text(c, appName).Bold().SingleLine().Ellipsis("…")
				components.Text(c, appVersion).FontSize(t.Rem(.72)).TextColor(t.TextMuted).SingleLine()
			})
		})

		ui.Box(c).Height(t.Space(2))

		running, queued, done, _ := a.manager.Counts()

		navItem := func(label, icon string, index int, badge int, dot bool) {
			var svg *ui.SVG
			switch icon {
			case "download":
				svg = lucide.ArrowDown()
			case "check":
				svg = lucide.CircleCheck()
			case "settings":
				svg = lucide.Settings()
			}
			selected := a.tab == index
			element := components.SidebarItemWithSlots(c, label, selected,
				func(c *ui.Context, size float32) {
					// 图标跟着选中态走：选中是强调色，未选中用次要文字色，
					// 全靠颜色区分比整行底色更安静
					color := t.TextMuted
					if selected {
						color = t.Accent
					}
					components.Icon(c, svg).Size(size, size).TextColor(color).
						Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})
				},
				func(c *ui.Context, size float32) {
					if badge > 0 {
						components.Text(c, fmt.Sprint(badge)).FontSize(t.Rem(.75)).
							TextColor(t.TextMuted).SingleLine()
					}
				})
			// 选中底色的淡入淡出。SidebarItem 内部是按 selected 直接给
			// Background 的，不套 Transition 就是硬切。
			element.Transition(ui.ElementTransition{
				Colors:   true,
				Duration: 160 * time.Millisecond,
				Ease:     ui.EaseOut,
			})
			if element.Clicked() {
				a.switchTab(index)
			}
		}

		// 「下载中」的角标包含排队数量：用户关心的是「还有几个没下来」
		navItem(i18n.Text("nav.downloading"), "download", 0, running+queued, true)
		navItem(i18n.Text("nav.finished"), "check", 1, done, false)
		ui.Box(c).Height(t.Space(1))
		navItem(i18n.Text("nav.settings"), "settings", 2, 0, false)

		ui.Spacer(c)

		// 底部：全局速度概览
		if running > 0 {
			var total float64
			for _, e := range a.manager.List() {
				if e.Phase == download.PhaseRunning {
					total += e.Speed
				}
			}
			ui.Column(c).FillWidth().Padding(t.Space(1.5), t.Space(2)).Gap(t.Space(1)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					components.Icon(c, lucide.Zap()).Size(t.Space(3.5), t.Space(3.5)).TextColor(t.Accent)
					components.Text(c, format.Speed(total)).FontSize(t.Rem(.8)).TextColor(t.TextMuted).Grow(1)
				})
				if queued > 0 {
					components.Text(c, fmt.Sprintf("%d %s", queued, i18n.Text("task.queued"))).
						FontSize(t.Rem(.72)).TextColor(t.TextMuted)
				}
			})
		}
	})
}

// sidebarToolbar 侧边栏底部工具条：批量暂停 / 继续。
// 放在 shell 的 LeftToolbar 里而不是 sidebarView 末尾，
// 这样它不会随内容滚动，始终贴着窗口底部。
func (a *application) sidebarToolbar(c *ui.Context) {
	t := c.Theme()
	running, queued, _, _ := a.manager.Counts()
	paused := 0
	for _, e := range a.manager.List() {
		if e.Phase == download.PhasePaused {
			paused++
		}
	}
	ui.Row(c).FillWidth().Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
		if running+queued > 0 {
			if components.Button(c, i18n.Text("action.pauseAll"), components.ButtonGhost).FillWidth().Clicked() {
				a.manager.PauseAll()
			}
		} else if paused > 0 {
			if components.Button(c, i18n.Text("action.resumeAll"), components.ButtonGhost).FillWidth().Clicked() {
				a.manager.ResumeAll()
			}
		}
	})
}

// contentTitle 顶部标题区（在浮动标题栏里，避开侧边栏开关）
func (a *application) contentTitle(c *ui.Context) {
	t := c.Theme()
	switch a.tab {
	case 0:
		components.Text(c, i18n.Text("nav.downloading")).Bold().FontSize(t.Rem(1)).SingleLine()
	case 1:
		components.Text(c, i18n.Text("nav.finished")).Bold().FontSize(t.Rem(1)).SingleLine()
	default:
		components.Text(c, i18n.Text("nav.settings")).Bold().FontSize(t.Rem(1)).SingleLine()
	}
}

// contentView 右侧主区。顶部留出标题栏高度，其余交给各页自己排。
// currentBuildContext 指向当前正在构建的帧上下文，供帧内回调（如右键菜单）
// 访问剪贴板这类只允许在帧内调用的服务。
// UI 全程单线程构建，所以一个包级变量足够。
var currentBuildContext *ui.Context

func (a *application) contentView(c *ui.Context) {
	// 提示只能在这里塞给 MyGo：Context.Toast 是帧内 API
	currentBuildContext = c
	a.flushToasts(c)

	// 全局快捷键：Cmd/Ctrl+1/2/3 切页签，Cmd/Ctrl+V 粘贴链接直接开下
	c.OnWindowShortcut(ui.Cmd, ui.Key1, func() { a.switchTab(0) })
	c.OnWindowShortcut(ui.Cmd, ui.Key2, func() { a.switchTab(1) })
	c.OnWindowShortcut(ui.Cmd, ui.Key3, func() { a.switchTab(2) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyV, func() { a.pasteAndDownload(c) })

	ui.Column(c).Fill().Padding(sidebar.HeaderHeight(c), 0, 0, 0).Children(func() {
		// 页签切换的过渡：新的一页从下方轻推淡入。
		//
		// 只做 Enter，不做 Exit。Exit 会让框架为离场的页面复制一份快照再重绘，
		// 而 onevra 的 Tabs（设置页的「System / Light / Dark」）在纯重绘 pass 里
		// 调 LayoutBounds() 会拿到上一 pass 已失效的 Element，直接 panic
		// （ui: element from pass N used in pass N+1）。少一层离场动效换取稳定，
		// 视觉上「新页淡入」已经足够表达切换了。
		ui.Column(c).Key(a.tab).Fill().MinHeight(0).
			Transition(ui.ElementTransition{
				Duration: 180 * time.Millisecond,
				Ease:     ui.EaseOut,
				Enter:    &ui.Motion{Y: 8, Opacity: 0},
			}).Children(func() {
			switch a.tab {
			case 1:
				a.finishedView(c)
			case 2:
				a.settingsView(c)
			default:
				a.downloadingView(c)
			}
		})
	})
	// 确认框放最外层，任何页签都能弹
	a.dialogs(c)
}

// switchTab 切换页签并处理草稿重置
func (a *application) switchTab(index int) {
	if a.tab == index {
		return
	}
	a.tab = index
	if index != 2 {
		// 离开设置页丢弃未保存的修改
		a.draft = a.store.Get()
	}
	a.invalidate()
}

// pasteAndDownload 读剪贴板里的链接直接提交。
// 这是下载工具最常用的动作：在外面复制了链接切过来就想开始下。
func (a *application) pasteAndDownload(c *ui.Context) {
	clip := c.Services().ReadClipboard()
	if clip == "" {
		return
	}
	// 剪贴板可能带换行或多余空格
	clip = strings.TrimSpace(clip)
	if !download.HasSupportedScheme(clip) {
		return
	}
	a.newURL = clip
	a.submitNewURL(c)
}

// downloadingView 下载中页面：顶部新建任务栏 + 任务列表
func (a *application) downloadingView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().MinHeight(0).Children(func() {

		// 新建任务区
		ui.Column(c).FillWidth().Shrink(0).Padding(t.Space(4), t.Space(6)).Gap(t.Space(2)).Children(func() {
			submit := func() {
				a.submitNewURL(c)
			}
			box := components.TextBox(c, &a.newURL, components.TextBoxOptions{
				LeadingIcon: lucide.Link(),
			}).Placeholder(i18n.Text("new.placeholder")).Label(i18n.Text("new.label")).FillWidth()
			// 回车直接开始，这是下载工具最顺手的交互
			if box.Submitted() {
				submit()
			}
			ui.Row(c).FillWidth().Gap(t.Space(2)).Children(func() {
				if a.inputErr != "" {
					components.Text(c, a.inputErr).TextColor(t.Danger).FontSize(t.Rem(.8)).Grow(1).Wrap()
				} else {
					components.Text(c, a.store.Get().DownloadDir).TextColor(t.TextMuted).
						FontSize(t.Rem(.75)).Grow(1).SingleLine().Ellipsis("…")
				}
				if components.Button(c, i18n.Text("new.submit"), components.ButtonPrimary).Clicked() {
					submit()
				}
			})
		})

		divider(c)

		// 任务列表
		items := a.activeTasks()
		if len(items) == 0 {
			emptyState(c, lucide.ArrowDown(), i18n.Text("empty.downloading"), i18n.Text("empty.downloadingHint"))
			return
		}
		components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(t.Space(2)).Padding(t.Space(2), t.Space(6), t.Space(6), t.Space(6)).
				Children(func() {
					for _, e := range items {
						taskCard(c, e, a)
					}
				})
		})
	})
}

// finishedView 已完成页面
func (a *application) finishedView(c *ui.Context) {
	t := c.Theme()
	items := a.finishedTasks()
	if len(items) == 0 {
		emptyState(c, lucide.CircleCheck(), i18n.Text("empty.finished"), i18n.Text("empty.finishedHint"))
		return
	}
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		// 顶部一行操作：清理记录
		ui.Row(c).FillWidth().Shrink(0).Padding(t.Space(3), t.Space(6)).AlignItems(ui.Center).Gap(t.Space(2)).
			Children(func() {
				components.Text(c, fmt.Sprintf("%d", len(items))).FontSize(t.Rem(.85)).TextColor(t.TextMuted).Grow(1)
				if components.Button(c, i18n.Text("action.clear"), components.ButtonGhost).Clicked() {
					a.confirmClear = true
				}
			})
		components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
			ui.Column(c).FillWidth().Gap(t.Space(2)).Padding(0, t.Space(6), t.Space(6), t.Space(6)).Children(func() {
				for _, e := range items {
					taskCard(c, e, a)
				}
			})
		})
	})
}

// activeTasks 过滤出下载中/排队/暂停/失败的任务（也就是「还没完成」的）
func (a *application) activeTasks() []download.Entry {
	all := a.manager.List()
	out := make([]download.Entry, 0, len(all))
	for _, e := range all {
		if e.Phase != download.PhaseDone {
			out = append(out, e)
		}
	}
	return out
}

// finishedTasks 过滤出已完成的任务
func (a *application) finishedTasks() []download.Entry {
	all := a.manager.List()
	out := make([]download.Entry, 0, len(all))
	for _, e := range all {
		if e.Phase == download.PhaseDone {
			out = append(out, e)
		}
	}
	return out
}

// submitNewURL 校验并提交新建任务
func (a *application) submitNewURL(c *ui.Context) {
	raw := a.newURL
	if raw == "" {
		a.inputErr = i18n.Text("new.err.empty")
		return
	}
	if !download.HasSupportedScheme(raw) {
		a.inputErr = i18n.Text("new.err.scheme")
		return
	}
	if _, err := a.manager.Add(raw, a.store.Get().DownloadDir, nil); err != nil {
		a.inputErr = i18n.Text("new.err.scheme")
		return
	}
	a.inputErr = ""
	a.newURL = ""
}

// divider 一条 1px 分隔线
func divider(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(t.Border)
}

// emptyState 空状态：图标 + 标题 + 说明，垂直居中
func emptyState(c *ui.Context, icon *ui.SVG, title, hint string) {
	t := c.Theme()
	ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Gap(t.Space(2)).Padding(0, t.Space(10)).
		Children(func() {
			ui.Box(c).Size(t.Space(14), t.Space(14)).Radius(t.Space(7)).
				Background(t.SurfaceHover).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				components.Icon(c, icon).Size(t.Space(6), t.Space(6)).TextColor(t.TextMuted.Alpha(.7))
			})
			components.Text(c, title).FontSize(t.Rem(1.05)).Bold().TextColor(t.Text)
			components.Text(c, hint).FontSize(t.Rem(.85)).TextColor(t.TextMuted).Wrap().TextAlign(ui.Center)
		})
}

// dialogs 全局确认框。放在窗口根上，任何页面都能弹。
func (a *application) dialogs(c *ui.Context) {
	// 删除单个任务
	if a.confirmRemove != 0 {
		result := components.AlertDialog(c, ptrBool(a.confirmRemove != 0), components.AlertDialogOptions{
			DialogOptions: components.DialogOptions{Label: i18n.Text("confirm.remove.title")},
			Title:         i18n.Text("confirm.remove.title"),
			Message:       i18n.Text("confirm.remove.body"),
			ConfirmLabel:  i18n.Text("confirm.remove.ok"),
			CancelLabel:   i18n.Text("confirm.cancel"),
		})
		switch result {
		case components.DialogConfirmed:
			a.manager.Remove(a.confirmRemove)
			a.confirmRemove = 0
		case components.DialogCancelled:
			a.confirmRemove = 0
		}
	}

	// 批量清理
	if a.confirmClear {
		result := components.AlertDialog(c, ptrBool(a.confirmClear), components.AlertDialogOptions{
			DialogOptions: components.DialogOptions{Label: i18n.Text("confirm.clear.title")},
			Title:         i18n.Text("confirm.clear.title"),
			Message:       i18n.Text("confirm.clear.body"),
			ConfirmLabel:  i18n.Text("confirm.clear.ok"),
			CancelLabel:   i18n.Text("confirm.cancel"),
		})
		switch result {
		case components.DialogConfirmed:
			n := a.manager.ClearFinished()
			a.confirmClear = false
			a.toast(fmt.Sprintf(i18n.Text("toast.cleared"), n))
		case components.DialogCancelled:
			a.confirmClear = false
		}
	}
}

// ptrBool 给 Dialog 需要一个 *bool 开关的 API 用
func ptrBool(v bool) *bool { return &v }

// 让编译器别抱怨 runtime 未使用（Windows 分支里会用到）
var _ = runtime.GOOS
