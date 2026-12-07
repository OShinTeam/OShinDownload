package config

import "testing"

func TestSettingsNormalized(t *testing.T) {
	s := Settings{MaxConnections: 999, ChunkSizeKB: 1, MaxConcurrent: 0, Appearance: "neon"}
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
	if got.Appearance != AppearanceSystem {
		t.Errorf("Appearance = %q, want system", got.Appearance)
	}
	if got.DownloadDir == "" {
		t.Error("DownloadDir should fall back to a default")
	}
}

func TestInvalidLanguageFallsBack(t *testing.T) {
	s := Settings{Language: "fr"}
	if got := s.normalized(); got.Language != LanguageZh {
		t.Errorf("Language = %q, want %q", got.Language, LanguageZh)
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	store := Load(t.TempDir() + "/nonexistent.json")
	if got := store.Get().MaxConnections; got != 8 {
		t.Errorf("MaxConnections = %d, want default 8", got)
	}
}

func TestSaveAndReload(t *testing.T) {
	path := t.TempDir() + "/settings.json"
	store := Load(path)

	next := store.Get()
	next.Language = LanguageEn
	next.MaxConnections = 4
	if err := store.Save(next); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded := Load(path)
	if got := reloaded.Get().Language; got != LanguageEn {
		t.Errorf("Language = %q, want %q", got, LanguageEn)
	}
	if got := reloaded.Get().MaxConnections; got != 4 {
		t.Errorf("MaxConnections = %d, want 4", got)
	}
}
