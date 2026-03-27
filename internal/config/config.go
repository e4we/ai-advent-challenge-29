package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ModelProfile holds parameters for a specific model configuration.
type ModelProfile struct {
	Name                 string  `json:"name"`
	ModelName            string  `json:"model_name"`
	Temperature          float64 `json:"temperature"`
	MaxTokens            int     `json:"max_tokens"`
	ContextWindow        int     `json:"context_window"`
	TopP                 float64 `json:"top_p"`
	RepeatPenalty        float64 `json:"repeat_penalty"`
	SystemPromptTemplate string  `json:"system_prompt_template"`
}

// AppConfig holds the top-level application configuration.
type AppConfig struct {
	OllamaURL      string                  `json:"ollama_url"`
	HistoryDir     string                  `json:"history_dir"`
	DefaultProfile string                  `json:"default_profile"`
	Profiles       map[string]ModelProfile `json:"profiles"`
}

// DefaultConfig returns an AppConfig populated with sensible defaults.
func DefaultConfig() *AppConfig {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "~"
	}

	historyDir := filepath.Join(home, ".codechat", "history")

	return &AppConfig{
		OllamaURL:      "http://localhost:11434",
		HistoryDir:     historyDir,
		DefaultProfile: "default",
		Profiles: map[string]ModelProfile{
			"default": {
				Name:                 "default",
				ModelName:            "llama3.2",
				Temperature:          0.7,
				MaxTokens:            2048,
				ContextWindow:        4096,
				TopP:                 0.9,
				RepeatPenalty:        1.1,
				SystemPromptTemplate: "code-assistant",
			},
			"precise": {
				Name:                 "precise",
				ModelName:            "llama3.2",
				Temperature:          0.1,
				MaxTokens:            2048,
				ContextWindow:        8192,
				TopP:                 0.9,
				RepeatPenalty:        1.1,
				SystemPromptTemplate: "code-assistant",
			},
			"creative": {
				Name:                 "creative",
				ModelName:            "llama3.2",
				Temperature:          0.9,
				MaxTokens:            4096,
				ContextWindow:        4096,
				TopP:                 0.95,
				RepeatPenalty:        1.0,
				SystemPromptTemplate: "code-assistant",
			},
		},
	}
}

// LoadConfig reads a JSON configuration file from path and returns the parsed AppConfig.
func LoadConfig(path string) (*AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	return &cfg, nil
}

// SaveConfig writes the given AppConfig as indented JSON to the specified path.
func SaveConfig(cfg *AppConfig, path string) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}

	return nil
}

// ExpandHomePath replaces a leading ~ in path with the current user's home directory.
func ExpandHomePath(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}

	if path == "~" {
		return home
	}

	// Handle ~/... or ~\...
	if len(path) > 1 && (path[1] == '/' || path[1] == filepath.Separator) {
		return filepath.Join(home, path[2:])
	}

	return path
}

// GetProfile returns the ModelProfile with the given name, or an error if not found.
func GetProfile(cfg *AppConfig, name string) (*ModelProfile, error) {
	profile, ok := cfg.Profiles[name]
	if !ok {
		return nil, fmt.Errorf("profile %q not found", name)
	}
	return &profile, nil
}

// ActiveProfile returns the ModelProfile designated as the default in cfg.
func ActiveProfile(cfg *AppConfig) (*ModelProfile, error) {
	return GetProfile(cfg, cfg.DefaultProfile)
}
