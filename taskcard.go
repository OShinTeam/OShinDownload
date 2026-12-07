package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/OShinTeam/OShinDownload/internal/format"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// taskCard 渲染一个任务。
//
// 信息层级：文件名最重，进度条次之，速度/剩余/分片这些辅助信息最轻。
// 操作按状态给：跑着的只给「暂停 / 取消」，停下的给「继续 / 删除」，
// 完成的给「打开 / 定位」。状态越多界面越乱，所以每种状态只留最该做的两三个。
func taskCard(c *ui.Context, e download.Entry, a *application) {
	t := c.Theme()
	selected := false

	card := ui.Column(c).Key(e.ID).FillWidth().Shrink(0).Gap(t.Space(2)).
		Padding(t.Space(3), t.Space(4)).Radius(t.Space(2.5)).
		Border(1, t.Border).Background(t.Surface).
		Transition(ui.ElementTransition{
			// 新任务淡入并轻轻上移，列表出现时不会「啪」地砸出来。
			// 不加 Exit：离场副本要在重绘 pass 里重新走一遍组件树，
			// onevra 有若干组件在纯重绘里拿不到有效布局（见 view.go 的说明），
			// 稳定性优先。
			Duration: 200 * time.Millisecond,
			Ease:     ui.EaseOut,
			Enter:    &ui.Motion{Y: -8, Opacity: 0},
		})
	if selected {
		card.Border(1, t.Accent.Alpha(.5))
	}

	card.Children(func() {
		// 右键菜单：把卡片上那些小图标按钮里的操作也放进来，
		// 图标按钮空间有限，常用动作在右键里更顺手
		components.ContextMenu(c, card, func(m *components.Menu) { taskMenu(m, e, a) })

		// 第一行：文件名 + 状态徽章
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Icon(c, fileIconFor(e.FileName)).Size(t.Space(4.5), t.Space(4.5)).
				TextColor(statusColor(c, e))

			ui.Column(c).Grow(1).MinWidth(0).Gap(t.Space(.5)).Children(func() {
				components.Text(c, e.FileName).Bold().SingleLine().Ellipsis("…")
				components.Text(c, statusLine(e)).FontSize(t.Rem(.78)).
					TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})

			statusBadge(c, e)
		})

		// 第二行：进度条（完成态不画，省一条无意义的满条）
		if e.Phase != download.PhaseDone {
			bar := components.Progress(c, e.Progress()).FillWidth().Label(statusText(e))
			if e.Phase == download.PhasePaused || e.Phase == download.PhaseCanceled || e.Phase == download.PhaseFailed {
				// 非活动态降饱和度，避免一行橙色进度条在暂停任务上抢注意力
				bar.Opacity(.45)
			}
		}

		// 第三行：数值与操作
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
			components.Text(c, metricLine(e)).FontSize(t.Rem(.78)).TextColor(t.TextMuted).
				Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")

			// 完成态：打开文件 / 定位
			if e.Phase == download.PhaseDone {
				if components.IconButton(c, lucide.FolderOpen(), i18n.Text("action.openDir"), components.IconButtonPlain).Clicked() {
					revealInFolder(filepath.Join(e.Dir, e.FileName))
				}
				if components.IconButton(c, lucide.ExternalLink(), i18n.Text("action.openFile"), components.IconButtonPlain).Clicked() {
					openFile(filepath.Join(e.Dir, e.FileName))
				}
			}

			// 运行/排队：暂停 + 取消
			if e.Phase == download.PhaseRunning || e.Phase == download.PhaseQueued {
				if components.IconButton(c, lucide.Pause(), i18n.Text("action.pause"), components.IconButtonPlain).Clicked() {
					a.manager.Pause(e.ID)
				}
				if components.IconButton(c, lucide.X(), i18n.Text("action.cancel"), components.IconButtonPlain).Clicked() {
					a.manager.Cancel(e.ID)
				}
			}

			// 暂停/失败/取消：继续（取消态只给删除）
			if e.Phase == download.PhasePaused || e.Phase == download.PhaseFailed {
				if components.IconButton(c, lucide.Play(), i18n.Text("action.resume"), components.IconButtonPlain).Clicked() {
					_ = a.manager.Resume(e.ID)
				}
			}

			// 删除：除了正在跑的，都直接问一下
			if e.Phase != download.PhaseRunning && e.Phase != download.PhaseQueued {
				if components.IconButton(c, lucide.Trash(), i18n.Text("action.remove"), components.IconButtonPlain).Clicked() {
					a.confirmRemove = e.ID
				}
			}
		})
	})
}

// taskMenu 任务卡片的右键菜单
func taskMenu(m *components.Menu, e download.Entry, a *application) {
	full := filepath.Join(e.Dir, e.FileName)

	switch e.Phase {
	case download.PhaseDone:
		if m.Item(i18n.Text("action.openFile")).Chosen() {
			openFile(full)
		}
		if m.Item(i18n.Text("action.openDir")).Chosen() {
			revealInFolder(full)
		}
		m.Separator()
	case download.PhaseRunning, download.PhaseQueued:
		if m.Item(i18n.Text("action.pause")).Chosen() {
			a.manager.Pause(e.ID)
		}
		if m.Item(i18n.Text("action.cancel")).Chosen() {
			a.manager.Cancel(e.ID)
		}
		m.Separator()
	case download.PhasePaused, download.PhaseFailed:
		if m.Item(i18n.Text("action.resume")).Chosen() {
			_ = a.manager.Resume(e.ID)
		}
		m.Separator()
	}

	// 复制链接：菜单回调在帧内执行，所以可以直接写剪贴板
	if m.Item(i18n.Text("action.copyLink")).Chosen() {
		if c := uiCurrentContext(); c != nil {
			c.Services().WriteClipboard(e.URL)
		}
	}
	if m.Item(i18n.Text("action.remove")).Disabled(e.Phase == download.PhaseRunning || e.Phase == download.PhaseQueued).Chosen() {
		a.confirmRemove = e.ID
	}
}

// uiCurrentContext 返回当前帧的上下文。
// 菜单回调运行在构建帧内，这里借 card 上的关联拿到上下文；
// 由于没有更直接的入口，统一从 a.buildContext 取。
func uiCurrentContext() *ui.Context {
	return currentBuildContext
}

// statusText 状态文案（用于进度条的无障碍名称）
func statusText(e download.Entry) string {
	switch e.Phase {
	case download.PhaseQueued:
		return i18n.Text("task.queued")
	case download.PhaseRunning:
		if e.Total <= 0 {
			return i18n.Text("list.waiting")
		}
		return i18n.Text("task.running")
	case download.PhasePaused:
		return i18n.Text("task.paused")
	case download.PhaseDone:
		return i18n.Text("task.done")
	case download.PhaseFailed:
		return i18n.Text("task.failed")
	case download.PhaseCanceled:
		return i18n.Text("task.canceled")
	}
	return ""
}

// statusLine 第二行的说明。这一行是界面自己说的话，所以一定是本地化文案：
// 状态解释、失败后的操作提示。引擎抛上来的原始错误不放这里（那会在中文界面
// 里冒出一句英文），统一挪到第三行的「细节」位置，见 metricLine。
func statusLine(e download.Entry) string {
	switch e.Phase {
	case download.PhaseFailed:
		return i18n.Text("task.failedHint")
	case download.PhaseQueued:
		return i18n.Text("task.queued")
	case download.PhaseCanceled:
		return i18n.Text("task.canceled")
	case download.PhaseDone:
		if e.VerifyNote != "" && e.VerifyNote != "skipped" && e.VerifyNote != "failed" {
			return fmt.Sprintf("%s · %s %s", format.Bytes(e.Total), e.VerifyNote, i18n.Text("task.verified"))
		}
		return format.Bytes(e.Total)
	}
	if e.Total > 0 {
		return fmt.Sprintf("%s / %s", format.Bytes(e.Downloaded), format.Bytes(e.Total))
	}
	return format.Bytes(e.Downloaded)
}

// metricLine 第三行左侧的「细节」位：运行时是速度/剩余/分片，失败时是引擎原话。
//
// 失败原因放这里而不是第二行，是为了让每种状态的行结构一致——第二行永远是
// 界面文案，第三行永远是数据或引擎给的原始信息，扫读时位置固定。
func metricLine(e download.Entry) string {
	switch e.Phase {
	case download.PhaseRunning:
		parts := []string{}
		if e.Speed > 0 {
			parts = append(parts, format.Speed(e.Speed))
		} else {
			parts = append(parts, i18n.Text("task.probing"))
		}
		if eta := format.ETA(e.Total-e.Downloaded, e.Speed); eta != "" {
			parts = append(parts, fmt.Sprintf(i18n.Text("unit.eta"), eta))
		}
		if e.Chunks > 0 {
			parts = append(parts, fmt.Sprintf(i18n.Text("list.chunks"), e.Chunks))
		}
		return joinParts(parts)
	case download.PhasePaused:
		if e.Total > 0 {
			return format.Percent(e.Progress()) + " · " + format.Bytes(e.Total)
		}
		return format.Percent(e.Progress())
	case download.PhaseDone:
		return format.When(e.DoneAt)
	case download.PhaseFailed:
		// 引擎的原始错误，中英文界面都原样显示：翻译技术错误只会丢信息
		if e.ErrText != "" {
			return e.ErrText
		}
		if e.Downloaded > 0 {
			return format.Bytes(e.Downloaded)
		}
	case download.PhaseCanceled:
		if e.Downloaded > 0 {
			if e.Total > 0 {
				return fmt.Sprintf("%s / %s", format.Bytes(e.Downloaded), format.Bytes(e.Total))
			}
			return format.Bytes(e.Downloaded)
		}
	}
	return ""
}

// statusBadge 右上角状态徽章。
//
// 运行中显示百分比（最关心），其余显示状态名。排队态在第二行已经写了
// 「排队中」，徽章这里不再重复一遍——重复的状态名会让两处信息互相稀释。
func statusBadge(c *ui.Context, e download.Entry) {
	tone := components.BadgeNeutral
	label := statusText(e)
	switch e.Phase {
	case download.PhaseRunning:
		tone = components.BadgeAccent
		if e.Total > 0 {
			label = format.Percent(e.Progress())
		}
	case download.PhaseDone:
		tone = components.BadgeSuccess
	case download.PhaseFailed:
		tone = components.BadgeDanger
	case download.PhasePaused:
		tone = components.BadgeWarning
	case download.PhaseQueued:
		// 排队中：第二行有文案了，徽章用省略号表示「等着」
		if e.Total > 0 {
			label = format.Percent(e.Progress())
		} else {
			label = "…"
		}
	}
	components.Badge(c, label, components.BadgeOptions{Tone: tone})
}

// statusColor 进度条 / 图标的强调色
func statusColor(c *ui.Context, e download.Entry) ui.Color {
	t := c.Theme()
	switch e.Phase {
	case download.PhaseDone:
		return t.Success
	case download.PhaseFailed:
		return t.Danger
	case download.PhasePaused:
		return t.Warning
	case download.PhaseQueued, download.PhaseCanceled:
		return t.TextMuted
	default:
		return t.Accent
	}
}

// fileIconFor 按扩展名给个粗粒度的图标，比统一一个图标好扫读
func fileIconFor(name string) *ui.SVG {
	ext := filepath.Ext(name)
	switch ext {
	case ".zip", ".7z", ".rar", ".tar", ".gz", ".xz", ".bz2":
		return lucide.Archive()
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".flv":
		return lucide.Film()
	case ".mp3", ".flac", ".wav", ".m4a", ".aac":
		return lucide.Music()
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp":
		return lucide.Image()
	case ".pdf":
		return lucide.File()
	case ".exe", ".msi", ".dmg", ".deb", ".rpm", ".appimage":
		return lucide.Package()
	case ".iso":
		return lucide.Disc()
	}
	return lucide.File()
}

// joinParts 用中点连接若干片段，跳过空串
func joinParts(parts []string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += p
	}
	return out
}

// openFile 用系统默认程序打开文件
func openFile(path string) {
	if _, err := os.Stat(path); err != nil {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	_ = cmd.Start()
}

// revealInFolder 在文件管理器里定位到该文件
func revealInFolder(path string) {
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); err != nil {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer", "/select,", path)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
}

// 让 mygo 的导入有用（Toast 走的是 window.Update 路径）
var _ = mygo.App
