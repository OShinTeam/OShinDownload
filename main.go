// OShinDownload —— 基于 OShinD 的图形化跨平台下载工具。
//
// 这里只做两件事：把 mygo.json 嵌进二进制，然后进界面。
// 其余分层见 internal/：
//
//	internal/app       界面层：状态、窗口、全部视图
//	internal/download  服务层：任务生命周期与引擎交互
//	internal/config    设置读写与版本信息
//	internal/i18n      界面文案
//	internal/format    数字与时间的展示格式
package main

import (
	_ "embed"
	"log"

	"github.com/OShinTeam/OShinDownload/internal/app"
	"github.com/OShinTeam/OShinDownload/internal/config"
)

// mygo.json 是应用元信息的唯一来源：打包时 mygo build 读它写进应用包，
// 运行时这里再嵌一份读版本号，两边不会出现偏差。发版只改这一个文件。
//
//go:embed mygo.json
var mygoMeta []byte

func main() {
	meta, err := config.ParseMeta(mygoMeta)
	if err != nil {
		log.Fatal(err)
	}
	config.SetAppVersion(meta.Version)

	app.Run()
}
