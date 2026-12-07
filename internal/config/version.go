package config

import "runtime/debug"

// 版本信息的唯一来源是仓库根的 mygo.json。
//
// 根目录的 main 用 //go:embed 把它嵌进二进制，解析出 version 后交给
// SetAppVersion；打包时 mygo build 也从同一个文件读版本写进应用包。
// 所以发版只需要改 mygo.json 一处，开发版和发行版不会有偏差。

// appVersion 启动时由 main 注入；未注入时（单测里直接调）用一个明显
// 不是正式号的占位，避免把假的发布版本显示出去。
var appVersion = "0.0.0-dev"

// SetAppVersion 由 main 在启动时调用，写入 mygo.json 里的版本号
func SetAppVersion(v string) {
	if v != "" {
		appVersion = v
	}
}

// AppVersion 返回程序版本，形如 0.1.0
func AppVersion() string { return appVersion }

// engineModulePath 是下载引擎的模块路径
const engineModulePath = "github.com/mogumc/oshind"

// EngineVersion 返回下载引擎（oshind）的版本，形如 v0.0.7-beta。
//
// 读的是构建时写进二进制的模块依赖表，因此跟随 go.mod：
// 把 require github.com/mogumc/oshind 升到新版本、重新编译，
// 界面显示的引擎版本自动更新。
//
// 引擎被 replace 到本地目录时依赖表里没有真实版本（"(devel)" 或空），
// 这时返回 "unknown"，不把假版本号显示给用户。
func EngineVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, d := range bi.Deps {
		if d.Path != engineModulePath {
			continue
		}
		if v := d.Version; v != "" && v != "(devel)" {
			return v
		}
		return "unknown"
	}
	return "unknown"
}
