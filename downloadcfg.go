package main

import (
	"sync"

	"github.com/mogumc/oshind/types"
)

// taskConfig 是提交给引擎的下载参数，由全局设置派生。
// Dir 单独拎出来是因为任务在提交时就要固化输出目录：
// 用户改默认目录不应该让已排队的任务跟着漂。
type taskConfig struct {
	Dir        string
	Connections int
	ChunkSizeKB int
	UserAgent  string
	Sources    []string
}

// build 转成引擎的 DownloadConfig。
// 引擎会自己 ValidateConfig，这里只负责映射，不重复校验。
func (t taskConfig) build() *types.DownloadConfig {
	cfg := types.DefaultConfig()
	if t.Dir != "" {
		cfg.OutputDir = t.Dir
		cfg.TempDir = t.Dir
	}
	if t.Connections > 0 {
		cfg.MaxConnections = t.Connections
	}
	if t.ChunkSizeKB > 0 {
		cfg.ChunkSize = int64(t.ChunkSizeKB) * 1024
	}
	if t.UserAgent != "" {
		cfg.Headers["User-Agent"] = t.UserAgent
	}
	if len(t.Sources) > 0 {
		cfg.MultiSources = t.Sources
	}
	return cfg
}

// 全局设置到任务参数的桥。
// manager 提交任务时会调 currentTaskConfig()，而设置改动发生在界面线程，
// 用一个独立的读写锁保证两边不会读到写了一半的结构。
var (
	taskCfgMu   sync.RWMutex
	taskCfgCur  taskConfig
	taskCfgInit bool
)

// setTaskConfig 由设置保存时调用，更新后续任务的默认参数
func setTaskConfig(cfg taskConfig) {
	taskCfgMu.Lock()
	taskCfgCur = cfg
	taskCfgInit = true
	taskCfgMu.Unlock()
}

// currentTaskConfig 返回当前任务参数副本
func currentTaskConfig() taskConfig {
	taskCfgMu.RLock()
	defer taskCfgMu.RUnlock()
	if !taskCfgInit {
		return taskConfig{Connections: 8, ChunkSizeKB: 8192}
	}
	return taskCfgCur
}
