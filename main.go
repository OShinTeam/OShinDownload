// OShinDownload —— 基于 OShinD 的图形化跨平台下载工具。
//
// 这里只做一件事：进界面。其余分层见 internal/：
//
//	internal/app       界面层：状态、窗口、全部视图
//	internal/download  服务层：任务生命周期与引擎交互
//	internal/config    设置读写
//	internal/i18n      界面文案
//	internal/format    数字与时间的展示格式
package main

import "github.com/OShinTeam/OShinDownload/internal/app"

func main() {
	app.Run()
}
