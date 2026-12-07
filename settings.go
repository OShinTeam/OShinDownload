package main

import (
	"fmt"
	"runtime"

	"github.com/OShinTeam/OShinDownload/internal/config"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// settingsView 设置页。
//
// 编辑的是 draft 副本，点保存才写盘：下载目录这种改一下就影响后续所有任务，
// 边输入边生效会很烦。离开页面时 draft 被重置，等于「取消」。
//
// 布局：滚动区只放设置项，底部保存条固定在视口里（不放滚动区），
// 否则内容一长保存按钮就被推出可视区，用户找不到落盘入口。
func (a *application) settingsView(c *ui.Context) {
	t := c.Theme()
	saved := a.store.Get()
	dirty := a.draft != saved

	ui.Column(c).Fill().MinHeight(0).Children(func() {
		components.ScrollView(c, components.ScrollViewOptions{}).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(t.Space(5), t.Space(6), t.Space(4), t.Space(6)).
				Gap(t.Space(5)).Children(func() {

				// ---- 下载 ----
				section(c, i18n.Text("settings.download"))
				row(c, i18n.Text("settings.dir"), i18n.Text("settings.dir.hint"), func() {
					ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
						components.TextBox(c, &a.draft.DownloadDir, components.TextBoxOptions{
							LeadingIcon: lucide.Folder(),
						}).Label(i18n.Text("settings.dir")).Grow(1)
						if components.Button(c, i18n.Text("settings.choose"), components.ButtonOutline).Clicked() {
							if dir, ok := a.chooseDirectory(c); ok {
								a.draft.DownloadDir = dir
							}
						}
					})
				})

				// ---- 并发连接 ----
				row(c, i18n.Text("settings.connections"), i18n.Text("settings.connections.hint"), func() {
					value := float64(a.draft.MaxConnections)
					components.NumberInput(c, &value, 1, 64, 1).MinWidth(t.Space(18))
					if int(value) != a.draft.MaxConnections {
						a.draft.MaxConnections = int(value)
					}
				})

				// ---- 分片大小 ----
				row(c, i18n.Text("settings.chunk"), i18n.Text("settings.chunk.hint"), func() {
					// 以 MB 为单位编辑（引擎按 KB 收），4/8/16/32 是常见档位。
					// 单位跟输入框并排，掉到第二行会看起来像另一个字段的说明。
					ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
						value := float64(a.draft.ChunkSizeKB / 1024)
						components.NumberInput(c, &value, 1, 128, 1).MinWidth(t.Space(18))
						if kb := int(value) * 1024; kb != a.draft.ChunkSizeKB {
							a.draft.ChunkSizeKB = kb
						}
						components.Text(c, i18n.Text("settings.unit.mb")).FontSize(t.Rem(.85)).TextColor(t.TextMuted)
					})
				})

				// ---- 同时下载数 ----
				row(c, i18n.Text("settings.concurrent"), i18n.Text("settings.concurrent.hint"), func() {
					value := float64(a.draft.MaxConcurrent)
					components.NumberInput(c, &value, 1, 16, 1).MinWidth(t.Space(18))
					if int(value) != a.draft.MaxConcurrent {
						a.draft.MaxConcurrent = int(value)
					}
				})

				// ---- User-Agent ----
				row(c, i18n.Text("settings.ua"), i18n.Text("settings.ua.hint"), func() {
					components.TextBox(c, &a.draft.UserAgent, components.TextBoxOptions{}).
						Label(i18n.Text("settings.ua")).Placeholder("Mozilla/5.0 …").FillWidth()
				})

			// ---- 外观与语言 ----
			section(c, i18n.Text("settings.appearance"))
			row(c, i18n.Text("settings.language"), i18n.Text("settings.language.hint"), func() {
				// 语言用分段控件而不是下拉：只有两种，多一次点击没必要
				choices := []string{i18n.LangZh, i18n.LangEn}
				labels := []string{"中文", "English"}
				index := 0
				for i, ch := range choices {
					if ch == a.draft.Language {
						index = i
					}
				}
				components.Tabs(c, &index, components.TabsSegmented, labels...)
				if choices[index] != a.draft.Language {
					a.draft.Language = choices[index]
				}
			})
			row(c, i18n.Text("settings.theme"), i18n.Text("settings.theme.hint"), func() {
				choices := []string{config.AppearanceSystem, config.AppearanceLight, config.AppearanceDark}
				labels := []string{i18n.Text("settings.theme.system"), i18n.Text("settings.theme.light"), i18n.Text("settings.theme.dark")}
				index := 0
				for i, ch := range choices {
					if ch == a.draft.Appearance {
						index = i
					}
				}
				components.Tabs(c, &index, components.TabsSegmented, labels...)
				if choices[index] != a.draft.Appearance {
					a.draft.Appearance = choices[index]
				}
			})

				// ---- 托盘 ----
				row(c, i18n.Text("settings.tray"), i18n.Text("settings.tray.hint"), func() {
					components.Switch(c, &a.draft.CloseToTray, i18n.Text("settings.tray"), components.SwitchOptions{HideLabel: true})
				})

				// ---- 关于 ----
				section(c, i18n.Text("settings.about"))
				ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
					aboutRow(c, i18n.Text("settings.version"), appVersion)
					aboutRow(c, i18n.Text("settings.engine"), "OShinD 1.0.0")
					aboutRow(c, "GitHub", "OShinTeam/OShinDownload")
				})

				ui.Box(c).Height(t.Space(2))
			})
		})

		// ---- 底部保存条（固定，不随内容滚动）----
		divider(c)
		ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(t.Space(2)).
			Padding(t.Space(3), t.Space(6)).Children(func() {
			if dirty {
				components.Text(c, i18n.Text("settings.unsaved")).FontSize(t.Rem(.82)).TextColor(t.Warning).Grow(1)
			} else {
				components.Text(c, "").Grow(1)
			}
			if components.Button(c, i18n.Text("settings.reset"), components.ButtonGhost).Clicked() {
				a.draft = config.DefaultSettings()
			}
			if components.Button(c, i18n.Text("settings.save"), components.ButtonPrimary).Disabled(!dirty).Clicked() {
				a.saveSettings(c)
			}
		})
	})
}

// section 分组标题
func section(c *ui.Context, label string) {
	t := c.Theme()
	components.Text(c, label).FontSize(t.Rem(.78)).Bold().TextColor(t.TextMuted).
		Padding(t.Space(2), 0, t.Space(.5), 0)
}

// row 一行设置：左侧标题 + 说明，右侧控件。
//
// 标题列宽取 48 个间距单位（192px）：中文说明在这个宽度下基本能压到两行内，
// 英文长句（"1-64; more is heavier on the server"）也刚好。列太窄会让说明
// 涨到三行，把行高撑开、右侧控件对不齐。
func row(c *ui.Context, title, hint string, build func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(5)).Children(func() {
		ui.Column(c).Width(t.Space(48)).Shrink(0).Gap(t.Space(.5)).Children(func() {
			components.Text(c, title).SingleLine().Ellipsis("…")
			if hint != "" {
				components.Text(c, hint).FontSize(t.Rem(.72)).TextColor(t.TextMuted).Wrap()
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(build)
	})
}

// aboutRow 关于页的键值行
func aboutRow(c *ui.Context, key, value string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(t.Space(5)).Children(func() {
		components.Text(c, key).Width(t.Space(48)).Shrink(0).FontSize(t.Rem(.85)).TextColor(t.TextMuted)
		components.Text(c, value).FontSize(t.Rem(.85)).Grow(1).SingleLine().Ellipsis("…")
	})
}

// chooseDirectory 调系统目录选择框
func (a *application) chooseDirectory(c *ui.Context) (string, bool) {
	var parent *mygo.Window
	if a.shell != nil {
		parent = a.shell.Window()
	}
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       i18n.Text("settings.dir"),
		Directory:   true,
		DefaultPath: a.draft.DownloadDir,
	})
	if err != nil || len(dirs) == 0 {
		return "", false
	}
	return dirs[0], true
}

// saveSettings 落盘并让改动立即生效
func (a *application) saveSettings(c *ui.Context) {
	next := a.draft
	if err := a.store.Save(next); err != nil {
		a.toast("保存失败：" + err.Error())
		return
	}
	a.draft = a.store.Get()

	// 立即生效：语言、外观、任务参数、并发上限
	i18n.SetLanguage(next.Language)
	mygo.Theme.SetSource(mygo.ThemeSource(next.Appearance))
	a.manager.SetConfig(taskConfigFromSettings(next))
	a.manager.SetLimit(next.MaxConcurrent)

	a.toast(i18n.Text("settings.saved"))
	if a.shell != nil {
		a.shell.Window().Invalidate()
	}
}

// 让 runtime 的引用有用（不同平台的外观处理在别处）
var _ = runtime.GOOS
var _ = fmt.Sprintf
