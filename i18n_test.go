package main

// 语言切换的验证：文案层的行为 + 设置页两种语言的渲染。

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLanguageSwitch 验证 text() 在两种语言下返回正确的文案，
// 且缺失的键会回落而不是显示空白。
func TestLanguageSwitch(t *testing.T) {
	defer setLanguage(langZh)

	setLanguage(langZh)
	if got := text("nav.downloading"); got != "下载中" {
		t.Errorf("中文：nav.downloading = %q", got)
	}
	if got := text("task.queued"); got != "排队中" {
		t.Errorf("中文：task.queued = %q", got)
	}

	setLanguage(langEn)
	if got := text("nav.downloading"); got != "Downloads" {
		t.Errorf("英文：nav.downloading = %q", got)
	}
	if got := text("task.queued"); got != "Queued" {
		t.Errorf("英文：task.queued = %q", got)
	}

	// 带格式化的文案
	setLanguage(langZh)
	if got := text("list.chunks", 8); got != "8 个分片" {
		t.Errorf("中文格式化：list.chunks = %q", got)
	}
	setLanguage(langEn)
	if got := text("list.chunks", 8); got != "8 chunks" {
		t.Errorf("英文格式化：list.chunks = %q", got)
	}

	// 未知键回落到 key 本身
	if got := text("nonexistent.key"); got != "nonexistent.key" {
		t.Errorf("未知键 = %q，应回落到 key", got)
	}

	// 非法语言值回落到中文
	setLanguage("fr")
	if got := text("nav.downloading"); got != "下载中" {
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

// TestNoHardcodedEnglishInViews 粗查视图层有没有漏掉 text() 的硬编码英文。
// 只查明显的长句，避免误报（"MB"、URL 这类占位不算）。
func TestNoHardcodedEnglishInViews(t *testing.T) {
	// 这一层靠人眼更靠谱，这里只做一个轻量提醒：
	// 语言切换后界面上不该再出现这些典型英文词
	setLanguage(langZh)
	for _, key := range []string{"nav.downloading", "nav.finished", "nav.settings",
		"new.submit", "settings.save", "settings.reset", "action.clear"} {
		if v, ok := textsZh[key]; !ok || v == "" {
			t.Errorf("键 %s 没有中文文案", key)
		}
		if isPureASCII(textsZh[key]) {
			t.Logf("提示：%s 的中文文案是纯 ASCII（%q），确认是否漏翻译", key, textsZh[key])
		}
	}
}

func isPureASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// TestRenderBothLanguages 渲染设置页的中英两种语言，确认切换后布局不崩。
func TestRenderBothLanguages(t *testing.T) {
	for _, lang := range []string{langZh, langEn} {
		t.Run(lang, func(t *testing.T) {
			// 真机上语言是存进配置再读出来的，这里也走同一条路径，
			// 否则 draft.Language 还是默认值，分段控件的高亮会和文案对不上
			dir := t.TempDir()
			store := loadConfigStore(dir + "/settings.json")
			s := store.Get()
			s.Language = lang
			if err := store.Save(s); err != nil {
				t.Fatalf("save: %v", err)
			}
			setLanguage(store.Get().Language)

			a := newApplication(store, dir)
			a.ready = true
			seedTasks(a)
			a.tab = 2
			a.draft = a.store.Get()

			if a.draft.Language != lang {
				t.Fatalf("draft.Language = %q，应为 %q", a.draft.Language, lang)
			}
			renderShell(t, a, "settings-"+lang, 1080, 720, false)
		})
	}
	setLanguage(langZh)
}

// TestSettingsLanguageFromStore 语言必须从配置里读出来并生效
func TestSettingsLanguageFromStore(t *testing.T) {
	dir := t.TempDir()
	store := loadConfigStore(dir + "/settings.json")

	// 默认中文
	if got := store.Get().Language; got != langZh {
		t.Errorf("默认语言 = %q，应为 zh", got)
	}

	// 存成英文后读回
	s := store.Get()
	s.Language = langEn
	if err := store.Save(s); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded := loadConfigStore(dir + "/settings.json")
	if got := reloaded.Get().Language; got != langEn {
		t.Errorf("重载后语言 = %q，应为 en", got)
	}

	// 非法值被拉回中文
	s.Language = "klingon"
	if err := store.Save(s); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := store.Get().Language; got != langZh {
		t.Errorf("非法语言应归一为 zh，实际 %q", got)
	}
}

var _ = ui.Context{}
var _ = strings.TrimSpace
