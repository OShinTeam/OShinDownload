package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OShinTeam/OShinDownload/internal/download"
	"github.com/mogumc/oshind/types"
)

// TestEngineEndToEnd 用本地 HTTP 服务跑一次真实下载，
// 验证「提交 → 进度 → 完成」这条链路，以及文件确实落盘。
//
// 需要外部准备一个可下载的地址，通过 TEST_DL_URL 传入；
// 没有设置时跳过，避免默认 go test 依赖网络。
func TestEngineEndToEnd(t *testing.T) {
	url := os.Getenv("TEST_DL_URL")
	if url == "" {
		t.Skip("TEST_DL_URL not set")
	}

	dir := t.TempDir()
	cfg := types.DefaultConfig()
	cfg.OutputDir = dir
	cfg.TempDir = dir
	cfg.MaxConnections = 4
	cfg.ChunkSize = 1024 * 1024

	id, err := download.Engine().SubmitDownload(url, cfg, nil)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		task, ok := download.Engine().GetTask(id)
		if !ok {
			t.Fatal("task disappeared")
		}
		snap := task.Snapshot()
		switch snap.Status {
		case types.TaskStatusCompleted:
			var size int64
			entries, _ := os.ReadDir(dir)
			for _, de := range entries {
				if filepath.Ext(de.Name()) == ".oshin" {
					continue
				}
				if info, err := de.Info(); err == nil {
					size += info.Size()
				}
			}
			if size == 0 {
				t.Fatalf("completed but no output file in %s", dir)
			}
			if snap.Size > 0 && size != snap.Size {
				t.Fatalf("size mismatch: wrote %d, expected %d", size, snap.Size)
			}
			t.Logf("downloaded %d bytes to %s (chunks=%d)", size, dir, snap.ChunkCount)
			return
		case types.TaskStatusFailed:
			t.Fatalf("task failed: %v", snap.Error)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out waiting for completion")
}
