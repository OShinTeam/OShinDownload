package main

import (
	"strings"
	"testing"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{8 * 1024 * 1024, "8.0 MB"},
		{150 * 1024 * 1024, "150 MB"},
		{3 * 1024 * 1024 * 1024, "3.0 GB"},
		{-1, "—"},
	}
	for _, c := range cases {
		if got := formatBytes(c.in); got != c.want {
			t.Errorf("formatBytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFormatETA(t *testing.T) {
	if got := formatETA(0, 100); got != "" {
		t.Errorf("zero remaining should be empty, got %q", got)
	}
	if got := formatETA(100, 0); got != "" {
		t.Errorf("zero speed should be empty, got %q", got)
	}
	// 1000 字节 / 500 B/s = 2s
	if got := formatETA(1000, 500); got != "2s" {
		t.Errorf("want 2s, got %q", got)
	}
	// 6000 / 100 = 60s -> 1m
	if got := formatETA(6000, 100); got != "1m" {
		t.Errorf("want 1m, got %q", got)
	}
}

func TestTruncateMiddle(t *testing.T) {
	if got := truncateMiddle("short.txt", 40); got != "short.txt" {
		t.Errorf("short name should pass through, got %q", got)
	}
	long := "averylongprefix-that-keeps-going-and-going-file.tar.gz"
	got := truncateMiddle(long, 24)
	if len(long) <= 24 {
		t.Fatal("test name should be longer than limit")
	}
	// 按 rune 数而不是字节数检查：省略号是多字节字符
	if n := len([]rune(got)); n > 24 {
		t.Errorf("truncated runes %d exceeds 24: %q", n, got)
	}
	if !strings.HasSuffix(got, ".gz") && !strings.HasSuffix(got, ".tar.gz") {
		t.Errorf("extension not preserved: %q", got)
	}
}

func TestFileNameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://example.com/files/a.zip":       "a.zip",
		"https://example.com/files/a.zip?x=1":   "a.zip",
		"https://example.com/files/a.zip#frag":  "a.zip",
		"https://example.com/files/":            "https://example.com/files/",
	}
	for in, want := range cases {
		if got := fileNameFromURL(in); got != want {
			t.Errorf("fileNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHasSupportedScheme(t *testing.T) {
	for _, ok := range []string{"http://a", "HTTPS://a", "ftp://a", "sftp://a"} {
		if !hasSupportedScheme(ok) {
			t.Errorf("%q should be supported", ok)
		}
	}
	for _, bad := range []string{"magnet:?xt=1", "file:///x", "a.zip", ""} {
		if hasSupportedScheme(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestSettingsNormalized(t *testing.T) {
	s := settings{MaxConnections: 999, ChunkSizeKB: 1, MaxConcurrent: 0, Appearance: "neon"}
	got := s.normalized()
	if got.MaxConnections != 64 {
		t.Errorf("MaxConnections = %d, want 64", got.MaxConnections)
	}
	if got.ChunkSizeKB != 64 {
		t.Errorf("ChunkSizeKB = %d, want 64", got.ChunkSizeKB)
	}
	if got.MaxConcurrent != 1 {
		t.Errorf("MaxConcurrent = %d, want 1", got.MaxConcurrent)
	}
	if got.Appearance != appearanceSystem {
		t.Errorf("Appearance = %q, want system", got.Appearance)
	}
	if got.DownloadDir == "" {
		t.Error("DownloadDir should fall back to a default")
	}
}

func TestEntryProgress(t *testing.T) {
	if p := (&entry{total: 0}).progress(); p != -1 {
		t.Errorf("unknown total should be -1, got %v", p)
	}
	if p := (&entry{total: 0, phase: phaseDone}).progress(); p != 1 {
		t.Errorf("done should be 1, got %v", p)
	}
	if p := (&entry{total: 200, downloaded: 50}).progress(); p != 0.25 {
		t.Errorf("want 0.25, got %v", p)
	}
	// 超过总量（多来源重复计数）要夹到 1
	if p := (&entry{total: 100, downloaded: 150}).progress(); p != 1 {
		t.Errorf("over-count should clamp to 1, got %v", p)
	}
}
