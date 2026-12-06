package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// formatBytes 人类可读的字节数。
// 下载场景的数字跨度很大（KB 到几十 GB），一位小数比整段长数字好读得多。
func formatBytes(n int64) string {
	if n < 0 {
		return "—"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 3; v /= unit {
		div *= unit
		exp++
	}
	value := float64(n) / float64(div)
	// 大于 100 时小数点意义不大，省掉能少一列抖动
	if value >= 100 {
		return fmt.Sprintf("%.0f %cB", value, "KMGTP"[exp])
	}
	return fmt.Sprintf("%.1f %cB", value, "KMGTP"[exp])
}

// formatSpeed 速度，固定两位有效数字左右，避免每帧长度跳动
func formatSpeed(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "—"
	}
	return formatBytes(int64(bytesPerSec)) + "/s"
}

// formatETA 剩余时间。用粗粒度单位：秒级跳变会让人焦虑，说「约 3 分钟」足够。
func formatETA(remainingBytes int64, speed float64) string {
	if speed <= 0 || remainingBytes <= 0 {
		return ""
	}
	secs := float64(remainingBytes) / speed
	if math.IsInf(secs, 0) || math.IsNaN(secs) {
		return ""
	}
	switch {
	case secs < 1:
		return "<1s"
	case secs < 60:
		return fmt.Sprintf("%.0fs", secs)
	case secs < 3600:
		return fmt.Sprintf("%.0fm", secs/60)
	case secs < 86400:
		return fmt.Sprintf("%.1fh", secs/3600)
	default:
		return fmt.Sprintf("%.0fd", secs/86400)
	}
}

// formatPercent 进度百分比。整数即可，小数点后那位没人看。
func formatPercent(p float64) string {
	if p < 0 {
		return "—"
	}
	if p >= 1 {
		return "100%"
	}
	return fmt.Sprintf("%.0f%%", p*100)
}

// formatWhen 相对时间，如「刚刚」「3 分钟前」。
// 列表里显示的完成时间，精确到秒没有意义。
func formatWhen(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return text("time.now")
	case d < time.Hour:
		return fmt.Sprintf("%d %s", int(d.Minutes()), text("time.min"))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()), text("time.hour"))
	default:
		return t.Format("01-02 15:04")
	}
}

// truncateMiddle 把过长的文件名从中间截断，保留扩展名。
// 下载文件名常常前面一大串相同前缀，掐头去尾才看得出区别。
func truncateMiddle(s string, max int) string {
	// 按 rune 而不是 byte 处理：中文文件名按字节切会切出半个字
	runes := []rune(s)
	if max <= 0 || len(runes) <= max {
		return s
	}
	ext := ""
	if i := strings.LastIndexByte(s, '.'); i > 0 && len(s)-i <= 8 {
		ext = s[i:]
	}
	extLen := len([]rune(ext))
	keepTail := extLen + 6
	if keepTail >= max-1 {
		// 扩展名本身就很长，只能砍扩展名
		return string(runes[:max-1]) + "…"
	}
	head := max - keepTail - 1
	if head < 4 {
		return string(runes[:max-1]) + "…"
	}
	return string(runes[:head]) + "…" + string(runes[len(runes)-keepTail:])
}
