package main

import (
	"runtime"

	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/OShinTeam/OShinDownload/internal/format"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
	"github.com/egoist/mygo"
)

// createTray 装系统托盘。
//
// 托盘对一个下载工具是必需品：下大文件时窗口会关掉，没有托盘就既看不到
// 进度、也没法再把窗口叫回来。
func (a *application) createTray() {
	icon := trayIconPNG()
	if icon == nil {
		return
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:          "main",
		Icon:        icon,
		ToolTip:     appName,
		Title:       appName,
		Menu:        nil,
	})
	if err != nil {
		return
	}
	a.tray = tray

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: i18n.Text("tray.show"), Click: func(*mygo.MenuItem, *mygo.Window) { a.reopen() }},
		mygo.Separator(),
		{Label: i18n.Text("tray.quit"), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})

	if runtime.GOOS == "linux" {
		// Linux 的 StatusNotifier 只支持菜单，没有点击事件
		tray.SetMenu(menu)
		return
	}
	// macOS / Windows：左键直接唤回窗口，右键弹菜单。
	// 若在 TrayOptions 里直接给 Menu，macOS 上左键会被菜单吃掉。
	tray.OnClick(func() { a.reopen() })
	tray.OnRightClick(func() {
		tray.SetMenu(menu)
		defer tray.SetMenu(nil)
		tray.PopUpMenu()
	})

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
}

// updateTrayTitle 在托盘上显示当前速度（macOS 才有文字标题）
func (a *application) updateTrayTitle() {
	if a.tray == nil {
		return
	}
	running, _, _, _ := a.manager.Counts()
	if running == 0 {
		a.tray.SetTitle(appName)
		return
	}
	var total float64
	for _, e := range a.manager.List() {
		if e.Phase == download.PhaseRunning {
			total += e.Speed
		}
	}
	a.tray.SetTitle(appName + "  " + format.Speed(total))
}
