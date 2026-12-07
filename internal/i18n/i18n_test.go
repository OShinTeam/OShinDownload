package i18n

// 文案层自身的验证：两种语言切换、缺失键回落、两张表键对齐。

import "testing"

// TestLanguageSwitch 验证 Text() 在两种语言下返回正确的文案，
// 且缺失的键会回落而不是显示空白。
func TestLanguageSwitch(t *testing.T) {
	defer SetLanguage(LangZh)

	SetLanguage(LangZh)
	if got := Text("nav.downloading"); got != "下载中" {
		t.Errorf("中文：nav.downloading = %q", got)
	}
	if got := Text("task.queued"); got != "排队中" {
		t.Errorf("中文：task.queued = %q", got)
	}

	SetLanguage(LangEn)
	if got := Text("nav.downloading"); got != "Downloads" {
		t.Errorf("英文：nav.downloading = %q", got)
	}
	if got := Text("task.queued"); got != "Queued" {
		t.Errorf("英文：task.queued = %q", got)
	}

	// 带格式化的文案
	SetLanguage(LangZh)
	if got := Text("list.chunks", 8); got != "8 个分片" {
		t.Errorf("中文格式化：list.chunks = %q", got)
	}
	SetLanguage(LangEn)
	if got := Text("list.chunks", 8); got != "8 chunks" {
		t.Errorf("英文格式化：list.chunks = %q", got)
	}

	// 未知键回落到 key 本身
	if got := Text("nonexistent.key"); got != "nonexistent.key" {
		t.Errorf("未知键 = %q，应回落到 key", got)
	}

	// 非法语言值回落到中文
	SetLanguage("fr")
	if got := Text("nav.downloading"); got != "下载中" {
		t.Errorf("非法语言应回落中文，实际 %q", got)
	}
}

// TestTextTablesAligned 两张表的键必须一一对应，
// 否则切到某种语言会漏掉文案（或回落到中文，看着像 bug）。
func TestTextTablesAligned(t *testing.T) {
	for key := range textsZh {
		if _, ok := textsEn[key]; !ok {
			t.Errorf("英文表缺键：%s", key)
		}
	}
	for key := range textsEn {
		if _, ok := textsZh[key]; !ok {
			t.Errorf("中文表缺键：%s", key)
		}
	}
}

// TestNoEmptyTranslations 任何一条文案都不该是空串——空白在界面上比显示出
// key 更难排查。
func TestNoEmptyTranslations(t *testing.T) {
	for key, v := range textsZh {
		if v == "" {
			t.Errorf("中文文案为空：%s", key)
		}
	}
	for key, v := range textsEn {
		if v == "" {
			t.Errorf("英文文案为空：%s", key)
		}
	}
}

// TestCurrentLanguage 默认中文，切过之后 Current() 要如实反映。
func TestCurrentLanguage(t *testing.T) {
	defer SetLanguage(LangZh)

	SetLanguage(LangZh)
	if got := Current(); got != LangZh {
		t.Errorf("Current() = %q，应为 %q", got, LangZh)
	}
	SetLanguage(LangEn)
	if got := Current(); got != LangEn {
		t.Errorf("Current() = %q，应为 %q", got, LangEn)
	}
}
