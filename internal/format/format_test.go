package format

import (
	"strings"
	"testing"
)

func TestBytes(t *testing.T) {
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
		if got := Bytes(c.in); got != c.want {
			t.Errorf("Bytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestETA(t *testing.T) {
	if got := ETA(0, 100); got != "" {
		t.Errorf("zero remaining should be empty, got %q", got)
	}
	if got := ETA(100, 0); got != "" {
		t.Errorf("zero speed should be empty, got %q", got)
	}
	// 1000 字节 / 500 B/s = 2s
	if got := ETA(1000, 500); got != "2s" {
		t.Errorf("want 2s, got %q", got)
	}
	// 6000 / 100 = 60s -> 1m
	if got := ETA(6000, 100); got != "1m" {
		t.Errorf("want 1m, got %q", got)
	}
}

func TestTruncateMiddle(t *testing.T) {
	if got := TruncateMiddle("short.txt", 40); got != "short.txt" {
		t.Errorf("short name should pass through, got %q", got)
	}
	long := "averylongprefix-that-keeps-going-and-going-file.tar.gz"
	got := TruncateMiddle(long, 24)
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

func TestPercent(t *testing.T) {
	if got := Percent(-1); got != "—" {
		t.Errorf("negative should be dash, got %q", got)
	}
	if got := Percent(1); got != "100%" {
		t.Errorf("full should be 100%%, got %q", got)
	}
	if got := Percent(0.25); got != "25%" {
		t.Errorf("0.25 should be 25%%, got %q", got)
	}
}

func TestSpeed(t *testing.T) {
	if got := Speed(0); got != "—" {
		t.Errorf("zero speed should be dash, got %q", got)
	}
	if got := Speed(1024); got != "1.0 KB/s" {
		t.Errorf("want 1.0 KB/s, got %q", got)
	}
}
