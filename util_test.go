package main

import "testing"

func TestFileNameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://example.com/files/a.zip":      "a.zip",
		"https://example.com/files/a.zip?x=1":  "a.zip",
		"https://example.com/files/a.zip#frag": "a.zip",
		"https://example.com/files/":           "https://example.com/files/",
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
