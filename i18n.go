package main

import (
	"fmt"
	"sync/atomic"
)

// 界面文案层。
//
// 不用 mygo 的 catalog：那套要把 JSON 生成成 Go 代码，改一句话就得跑 codegen，
// 对一个下载工具来说是纯粹的构建负担——文案不到百条，两张 map 就够。
//
// 语言是个可切换的设置项（设置 → 外观/通用里的「界面语言」），不是跟系统走：
// 系统语言是 en-US 但用户想看中文的情况太常见了，让用户自己选更省事。
// 默认中文。

// 语言标识，与配置文件里的字符串一一对应
const (
	langZh = "zh"
	langEn = "en"
)

// curLang 当前界面语言。由 UI 线程在启动时按配置写入，之后只在切语言时改，
// 所以用 atomic 而不是锁——text() 会在每帧被调很多次。
var curLang atomic.Value

func init() {
	curLang.Store(langZh)
}

// setLanguage 切换界面语言，非法值回落到中文
func setLanguage(lang string) {
	switch lang {
	case langEn:
		curLang.Store(langEn)
	default:
		curLang.Store(langZh)
	}
}

// language 返回当前语言标识
func language() string {
	if v, ok := curLang.Load().(string); ok {
		return v
	}
	return langZh
}

// text 取一条文案，缺失时回落到 key 本身——漏写的文案会显示成 key，
// 一眼能发现，而不是静默空白。
func text(key string, args ...any) string {
	table := textsZh
	if language() == langEn {
		table = textsEn
	}
	value, ok := table[key]
	if !ok {
		// 英文表漏了某条就回落到中文，比显示 key 体面
		if value, ok = textsZh[key]; !ok {
			value = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(value, args...)
	}
	return value
}

var textsZh = map[string]string{
	// ---- 应用与导航 ----
	"app.name":        "OShinDownload",
	"nav.downloading": "下载中",
	"nav.finished":    "已完成",
	"nav.settings":    "设置",
	"nav.library":     "全部任务",

	// ---- 新建任务 ----
	"new.placeholder": "粘贴或输入下载链接，支持 HTTP / HTTPS / FTP / SFTP",
	"new.label":       "下载链接",
	"new.submit":      "开始下载",
	"new.err.scheme":  "链接格式不支持，需要 http:// https:// ftp:// 或 sftp://",
	"new.err.empty":   "请先输入下载链接",
	"new.err.dir":     "下载目录不可用",
	"new.advanced":    "高级选项",
	"new.multiSource": "多来源地址",
	"new.multiHint":   "一行一个，用于同一文件的多 CDN 加速",

	// ---- 任务状态 ----
	"task.queued":    "排队中",
	"task.running":   "下载中",
	"task.probing":   "解析中",
	"task.verifying": "校验中",
	"task.paused":    "已暂停",
	"task.done":      "已完成",
	"task.failed":    "失败",
	"task.canceled":  "已取消",

	// 失败后的操作提示（放在第二行，替代重复状态名）
	"task.failedHint": "点「继续」可重试",

	// ---- 任务操作 ----
	"action.pause":     "暂停",
	"action.resume":    "继续",
	"action.retry":     "重试",
	"action.cancel":    "取消",
	"action.remove":    "删除任务",
	"action.openFile":  "打开文件",
	"action.openDir":   "打开所在文件夹",
	"action.copyLink":  "复制链接",
	"action.pauseAll":  "全部暂停",
	"action.resumeAll": "全部继续",
	"action.clear":     "清理已完成",

	// ---- 空状态 ----
	"empty.downloading":     "还没有下载任务",
	"empty.downloadingHint": "把链接粘到上面的输入框，回车即可开始",
	"empty.finished":        "还没有已完成的下载",
	"empty.finishedHint":    "下载完成的文件会出现在这里",

	// ---- 列表 ----
	"list.chunks":    "%d 个分片",
	"list.threads":   "%d 线程",
	"list.waiting":   "等待中…",
	"list.verifying": "正在校验…",

	// ---- 设置 ----
	"settings.general":          "常规",
	"settings.download":         "下载",
	"settings.appearance":       "外观",
	"settings.about":            "关于",
	"settings.dir":              "默认下载目录",
	"settings.dir.hint":         "新任务默认保存到这里",
	"settings.choose":           "选择…",
	"settings.connections":      "单任务并发连接",
	"settings.connections.hint": "1-64，越多对服务器压力越大",
	"settings.chunk":            "分片大小",
	"settings.chunk.hint":       "越大重试代价越高",
	"settings.concurrent":       "同时下载数",
	"settings.concurrent.hint":  "超出的任务排队等待",
	"settings.ua":               "自定义 User-Agent",
	"settings.ua.hint":          "留空使用默认值",
	"settings.language":         "界面语言",
	"settings.language.hint":    "切换后立即生效",
	"settings.theme":            "外观",
	"settings.theme.hint":       "跟随系统，或固定浅色 / 深色",
	"settings.theme.system":     "跟随系统",
	"settings.theme.light":      "浅色",
	"settings.theme.dark":       "深色",
	"settings.tray":             "关闭窗口时收进托盘",
	"settings.tray.hint":        "关闭后仍在后台继续下载",
	"settings.save":             "保存",
	"settings.saved":            "设置已保存",
	"settings.reset":            "恢复默认",
	"settings.unsaved":          "有未保存的修改",
	"settings.version":          "版本",
	"settings.engine":           "下载引擎",
	"settings.unit.mb":          "MB",

	// ---- 确认对话框 ----
	"confirm.remove.title": "删除这个任务？",
	"confirm.remove.body":  "任务记录会被移除，已下载的文件保留在磁盘上。",
	"confirm.remove.ok":    "删除",
	"confirm.clear.title":  "清理已完成的任务？",
	"confirm.clear.body":   "只清空列表记录，磁盘上的文件不受影响。",
	"confirm.clear.ok":     "清理",
	"confirm.cancel":       "取消",

	// ---- 提示 ----
	"toast.hiddenToTray": "已收进托盘，下载继续在后台进行",
	"toast.finished":     "%s 下载完成",
	"toast.copied":       "链接已复制",
	"toast.cleared":      "已清理 %d 个任务",
	"toast.noFile":       "文件还没下载完成",

	// ---- 托盘 ----
	"tray.show": "显示主窗口",
	"tray.quit": "退出",

	// ---- 单位 ----
	"unit.speed":   "%s/s",
	"unit.eta":     "剩余 %s",
	"unit.unknown": "未知大小",

	// ---- 时间 ----
	"time.now":  "刚刚",
	"time.min":  "分钟前",
	"time.hour": "小时前",
}

var textsEn = map[string]string{
	// ---- App and navigation ----
	"app.name":        "OShinDownload",
	"nav.downloading": "Downloads",
	"nav.finished":    "Completed",
	"nav.settings":    "Settings",
	"nav.library":     "All tasks",

	// ---- New task ----
	"new.placeholder": "Paste a link — HTTP / HTTPS / FTP / SFTP",
	"new.label":       "Download link",
	"new.submit":      "Download",
	"new.err.scheme":  "Unsupported link — needs http://, https://, ftp:// or sftp://",
	"new.err.empty":   "Enter a link first",
	"new.err.dir":     "Download folder is not usable",
	"new.advanced":    "Advanced",
	"new.multiSource": "Mirror URLs",
	"new.multiHint":   "One per line, for multi-CDN downloads",

	// ---- Task status ----
	"task.queued":    "Queued",
	"task.running":   "Downloading",
	"task.probing":   "Resolving",
	"task.verifying": "Verifying",
	"task.paused":    "Paused",
	"task.done":      "Completed",
	"task.failed":    "Failed",
	"task.canceled":  "Canceled",

	"task.failedHint":   "Click Resume to retry",

	// ---- Task actions ----
	"action.pause":     "Pause",
	"action.resume":    "Resume",
	"action.retry":     "Retry",
	"action.cancel":    "Cancel",
	"action.remove":    "Remove",
	"action.openFile":  "Open file",
	"action.openDir":   "Show in folder",
	"action.copyLink":  "Copy link",
	"action.pauseAll":  "Pause all",
	"action.resumeAll": "Resume all",
	"action.clear":     "Clear completed",

	// ---- Empty states ----
	"empty.downloading":     "No downloads yet",
	"empty.downloadingHint": "Paste a link above and press Enter",
	"empty.finished":        "Nothing completed yet",
	"empty.finishedHint":    "Finished files show up here",

	// ---- Lists ----
	"list.chunks":    "%d chunks",
	"list.threads":   "%d threads",
	"list.waiting":   "Waiting…",
	"list.verifying": "Verifying…",

	// ---- Settings ----
	"settings.general":          "General",
	"settings.download":         "Downloads",
	"settings.appearance":       "Appearance",
	"settings.about":            "About",
	"settings.dir":              "Download folder",
	"settings.dir.hint":         "New tasks are saved here",
	"settings.choose":           "Choose…",
	"settings.connections":      "Connections per task",
	"settings.connections.hint": "1-64; more is heavier on the server",
	"settings.chunk":            "Chunk size",
	"settings.chunk.hint":       "Larger chunks cost more to retry",
	"settings.concurrent":       "Simultaneous downloads",
	"settings.concurrent.hint":  "Extras wait in a queue",
	"settings.ua":               "Custom User-Agent",
	"settings.ua.hint":          "Leave empty for the default",
	"settings.language":         "Language",
	"settings.language.hint":    "Takes effect immediately",
	"settings.theme":            "Appearance",
	"settings.theme.hint":       "Follow the system, or fix light / dark",
	"settings.theme.system":     "System",
	"settings.theme.light":      "Light",
	"settings.theme.dark":       "Dark",
	"settings.tray":             "Close to tray",
	"settings.tray.hint":        "Keep downloading in the background",
	"settings.save":             "Save",
	"settings.saved":            "Settings saved",
	"settings.reset":            "Reset",
	"settings.unsaved":          "Unsaved changes",
	"settings.version":          "Version",
	"settings.engine":           "Engine",
	"settings.unit.mb":          "MB",

	// ---- Confirmation dialogs ----
	"confirm.remove.title": "Remove this task?",
	"confirm.remove.body":  "The record is removed; the file stays on disk.",
	"confirm.remove.ok":    "Remove",
	"confirm.clear.title":  "Clear completed tasks?",
	"confirm.clear.body":   "Only the list is cleared; files stay on disk.",
	"confirm.clear.ok":     "Clear",
	"confirm.cancel":       "Cancel",

	// ---- Toasts ----
	"toast.hiddenToTray": "Minimized to tray — downloads continue",
	"toast.finished":     "%s finished",
	"toast.copied":       "Link copied",
	"toast.cleared":      "Cleared %d tasks",
	"toast.noFile":       "File is not downloaded yet",

	// ---- Tray ----
	"tray.show": "Show window",
	"tray.quit": "Quit",

	// ---- Units ----
	"unit.speed":   "%s/s",
	"unit.eta":     "%s left",
	"unit.unknown": "Unknown size",

	// ---- Time ----
	"time.now":  "just now",
	"time.min":  "min ago",
	"time.hour": "hr ago",
}
