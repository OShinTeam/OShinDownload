package download

import (
	"sync"

	"github.com/mogumc/oshind/pkg/downloader"
	"github.com/mogumc/oshind/types"
)

// Config 是提交给引擎的下载参数，由全局设置派生。
// Dir 单独留一个字段，是因为任务在提交时就要固化输出目录：
// 用户改默认目录不应该让已排队的任务跟着漂。
type Config struct {
	Dir         string
	Connections int
	ChunkSizeKB int
	UserAgent   string
}

// DefaultConfig 是没设置过任何东西时的兜底参数，
// 与设置页的默认值保持一致。
func DefaultConfig() Config {
	return Config{Connections: 8, ChunkSizeKB: 8192}
}

// build 转成引擎的 DownloadConfig。
// 引擎会自己 ValidateConfig，这里只负责映射，不重复校验。
// dir 非空时覆盖 OutputDir/TempDir——任务自己的目录优先于全局设置。
func (c Config) build(dir string, sources []string) *types.DownloadConfig {
	cfg := types.DefaultConfig()
	if dir == "" {
		dir = c.Dir
	}
	if dir != "" {
		cfg.OutputDir = dir
		cfg.TempDir = dir
	}
	if c.Connections > 0 {
		cfg.MaxConnections = c.Connections
	}
	if c.ChunkSizeKB > 0 {
		cfg.ChunkSize = int64(c.ChunkSizeKB) * 1024
	}
	if c.UserAgent != "" {
		cfg.Headers["User-Agent"] = c.UserAgent
	}
	if len(sources) > 0 {
		cfg.MultiSources = sources
	}
	return cfg
}

// Engine 返回下载引擎单例。
// 引擎内部自带任务表与锁，跟随进程生命周期，不需要显式关闭。
var (
	engineOnce sync.Once
	engineInst *downloader.Engine
)

func Engine() *downloader.Engine {
	engineOnce.Do(func() {
		engineInst = downloader.NewEngine(nil)
	})
	return engineInst
}
