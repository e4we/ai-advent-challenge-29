package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.OllamaURL != "http://localhost:11434" {
		t.Errorf("OllamaURL = %q, want %q", cfg.OllamaURL, "http://localhost:11434")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("could not get home dir: %v", err)
	}
	wantHistory := filepath.Join(home, ".codechat", "history")
	if cfg.HistoryDir != wantHistory {
		t.Errorf("HistoryDir = %q, want %q", cfg.HistoryDir, wantHistory)
	}

	if cfg.DefaultProfile != "default" {
		t.Errorf("DefaultProfile = %q, want %q", cfg.DefaultProfile, "default")
	}

	if len(cfg.Profiles) != 3 {
		t.Fatalf("len(Profiles) = %d, want 3", len(cfg.Profiles))
	}

	// Verify "default" profile
	def := cfg.Profiles["default"]
	if def.ModelName != "llama3.2" {
		t.Errorf("default.ModelName = %q, want %q", def.ModelName, "llama3.2")
	}
	if def.Temperature != 0.7 {
		t.Errorf("default.Temperature = %v, want 0.7", def.Temperature)
	}
	if def.MaxTokens != 2048 {
		t.Errorf("default.MaxTokens = %d, want 2048", def.MaxTokens)
	}
	if def.ContextWindow != 4096 {
		t.Errorf("default.ContextWindow = %d, want 4096", def.ContextWindow)
	}
	if def.TopP != 0.9 {
		t.Errorf("default.TopP = %v, want 0.9", def.TopP)
	}
	if def.RepeatPenalty != 1.1 {
		t.Errorf("default.RepeatPenalty = %v, want 1.1", def.RepeatPenalty)
	}
	if def.SystemPromptTemplate != "code-assistant" {
		t.Errorf("default.SystemPromptTemplate = %q, want %q", def.SystemPromptTemplate, "code-assistant")
	}

	// Verify "precise" profile
	precise := cfg.Profiles["precise"]
	if precise.Temperature != 0.1 {
		t.Errorf("precise.Temperature = %v, want 0.1", precise.Temperature)
	}
	if precise.ContextWindow != 8192 {
		t.Errorf("precise.ContextWindow = %d, want 8192", precise.ContextWindow)
	}

	// Verify "creative" profile
	creative := cfg.Profiles["creative"]
	if creative.Temperature != 0.9 {
		t.Errorf("creative.Temperature = %v, want 0.9", creative.Temperature)
	}
	if creative.MaxTokens != 4096 {
		t.Errorf("creative.MaxTokens = %d, want 4096", creative.MaxTokens)
	}
	if creative.TopP != 0.95 {
		t.Errorf("creative.TopP = %v, want 0.95", creative.TopP)
	}
	if creative.RepeatPenalty != 1.0 {
		t.Errorf("creative.RepeatPenalty = %v, want 1.0", creative.RepeatPenalty)
	}
}

func TestLoadSaveConfig(t *testing.T) {
	cfg := DefaultConfig()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.json")

	if err := SaveConfig(cfg, path); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if loaded.OllamaURL != cfg.OllamaURL {
		t.Errorf("OllamaURL = %q, want %q", loaded.OllamaURL, cfg.OllamaURL)
	}
	if loaded.HistoryDir != cfg.HistoryDir {
		t.Errorf("HistoryDir = %q, want %q", loaded.HistoryDir, cfg.HistoryDir)
	}
	if loaded.DefaultProfile != cfg.DefaultProfile {
		t.Errorf("DefaultProfile = %q, want %q", loaded.DefaultProfile, cfg.DefaultProfile)
	}
	if len(loaded.Profiles) != len(cfg.Profiles) {
		t.Fatalf("len(Profiles) = %d, want %d", len(loaded.Profiles), len(cfg.Profiles))
	}

	for name, orig := range cfg.Profiles {
		got, ok := loaded.Profiles[name]
		if !ok {
			t.Errorf("profile %q missing after round-trip", name)
			continue
		}
		if got.ModelName != orig.ModelName {
			t.Errorf("profile %q ModelName = %q, want %q", name, got.ModelName, orig.ModelName)
		}
		if got.Temperature != orig.Temperature {
			t.Errorf("profile %q Temperature = %v, want %v", name, got.Temperature, orig.Temperature)
		}
	}
}

func TestGetProfile(t *testing.T) {
	cfg := DefaultConfig()

	p, err := GetProfile(cfg, "default")
	if err != nil {
		t.Fatalf("GetProfile(default): %v", err)
	}
	if p.ModelName != "llama3.2" {
		t.Errorf("ModelName = %q, want %q", p.ModelName, "llama3.2")
	}

	_, err = GetProfile(cfg, "nonexistent")
	if err == nil {
		t.Error("GetProfile(nonexistent) should return error")
	}
}

func TestExpandHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("could not get home dir: %v", err)
	}

	tests := []struct {
		input string
		want  string
	}{
		{"~", home},
		{"~/foo/bar", filepath.Join(home, "foo", "bar")},
		{"~/.codechat/history", filepath.Join(home, ".codechat", "history")},
		{"/absolute/path", "/absolute/path"},
		{"relative/path", "relative/path"},
	}

	for _, tt := range tests {
		got := ExpandHomePath(tt.input)
		if got != tt.want {
			t.Errorf("ExpandHomePath(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
