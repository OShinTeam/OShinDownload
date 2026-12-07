package main

// 界面层的语言验证：设置页在两种语言下都要能正常渲染，
// 且语言必须真的从配置里读出来生效。文案层自身的行为测试在
// internal/i18n 里，这里只管界面。

import (
	"testing"

	"github.com/OShinTeam/OShinDownload/internal/config"
	"github.com/OShinTeam/OShinDownload/internal/i18n"
)

// TestRenderBothLanguages 渲染设置页的中英两种语言，确认切换后布局不崩。
func TestRenderBothLanguages(t *testing.T) {
	for _, lang := range []string{i18n.LangZh, i18n.LangEn} {
		t.Run(lang, func(t *testing.T) {
			// 真机上语言是存进配置再读出来的，这里也走同一条路径，
			// 否则 draft.Language 还是默认值，分段控件的高亮会和文案对不上
			dir := t.TempDir()
			store := config.Load(dir + "/settings.json")
			s := store.Get()
			s.Language = lang
			if err := store.Save(s); err != nil {
				t.Fatalf("save: %v", err)
			}
			i18n.SetLanguage(store.Get().Language)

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
	i18n.SetLanguage(i18n.LangZh)
}

// TestSettingsLanguageFromStore 语言必须从配置里读出来并生效
func TestSettingsLanguageFromStore(t *testing.T) {
	dir := t.TempDir()
	store := config.Load(dir + "/settings.json")

	// 默认中文
	if got := store.Get().Language; got != i18n.LangZh {
		t.Errorf("默认语言 = %q，应为 zh", got)
	}

	// 存成英文后读回
	s := store.Get()
	s.Language = i18n.LangEn
	if err := store.Save(s); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded := config.Load(dir + "/settings.json")
	if got := reloaded.Get().Language; got != i18n.LangEn {
		t.Errorf("重载后语言 = %q，应为 en", got)
	}

	// 非法值被拉回中文
	s.Language = "klingon"
	if err := store.Save(s); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := store.Get().Language; got != i18n.LangZh {
		t.Errorf("非法语言应归一为 zh，实际 %q", got)
	}
}
