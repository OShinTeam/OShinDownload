package config

import "testing"

// TestParseMeta 确保能正确读出 mygo.json 里的版本号
func TestParseMeta(t *testing.T) {
	data := []byte(`{
		"name": "OShinDownload",
		"identifier": "com.oshinteam.oshindownload",
		"version": "1.2.3",
		"out": "build"
	}`)
	m, err := ParseMeta(data)
	if err != nil {
		t.Fatalf("ParseMeta 失败: %v", err)
	}
	if m.Version != "1.2.3" {
		t.Errorf("Version = %q，应为 1.2.3", m.Version)
	}
	if m.Name != "OShinDownload" {
		t.Errorf("Name = %q", m.Name)
	}
}

// TestParseMetaRejects 缺 version 或畸形 JSON 都要报错，
// 否则会把空版本号显示到界面上
func TestParseMetaRejects(t *testing.T) {
	cases := map[string]string{
		"缺 version": `{"name":"x"}`,
		"空 version": `{"version":""}`,
		"畸形 JSON":   `{not json`,
	}
	for name, data := range cases {
		if _, err := ParseMeta([]byte(data)); err == nil {
			t.Errorf("%s：应当报错但没有", name)
		}
	}
}

// TestAppVersionInjected 注入后要能读到；注入空串不能覆盖已有值
func TestAppVersionInjected(t *testing.T) {
	orig := AppVersion()
	defer SetAppVersion(orig)

	SetAppVersion("9.9.9")
	if got := AppVersion(); got != "9.9.9" {
		t.Errorf("AppVersion() = %q，应为 9.9.9", got)
	}

	SetAppVersion("")
	if got := AppVersion(); got != "9.9.9" {
		t.Errorf("空串不该覆盖已有版本，实际 %q", got)
	}
}

// TestEngineVersion 引擎版本来自构建信息，必须是 go.mod 里的真实依赖版本
func TestEngineVersion(t *testing.T) {
	v := EngineVersion()
	if v == "" {
		t.Fatal("EngineVersion() 返回空串")
	}
	if v == "unknown" {
		t.Skip("当前构建读不到模块依赖表（测试二进制会被裁剪），跳过")
	}
	if v[0] != 'v' {
		t.Errorf("引擎版本 %q 不像一个 Go 模块版本（应以 v 开头）", v)
	}
}
