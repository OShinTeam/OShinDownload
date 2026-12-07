package app

// 测试入口：把 mygo.json 里的版本号注入 config，模拟真实启动流程。
//
// 生产路径是 main() 解析 //go:embed 进去的 mygo.json 再注入；测试不经过
// main，若不补这一步，界面上会显示 config 的兜底占位 "0.0.0-dev"。
// 这里直接读仓库里的同一个文件，保证截图反映的是真实版本号。

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OShinTeam/OShinDownload/internal/config"
)

func TestMain(m *testing.M) {
	// 本包在 internal/app，仓库根是上两级
	if data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json")); err == nil {
		if meta, err := config.ParseMeta(data); err == nil {
			config.SetAppVersion(meta.Version)
		}
	}
	os.Exit(m.Run())
}
