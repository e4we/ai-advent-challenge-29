//go:build integration

package internal_test

import (
	"context"
	"os"
	"testing"
	"time"

	"codechat/internal/bench"
	"codechat/internal/config"
	"codechat/internal/history"
	"codechat/internal/ollama"
	"codechat/internal/prompt"
)

const testOllamaURL = "http://localhost:11434"

func ollamaClient(t *testing.T) *ollama.Client {
	t.Helper()
	client := ollama.NewClient(testOllamaURL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx); err != nil {
		t.Skipf("Ollama not available at %s: %v", testOllamaURL, err)
	}
	return client
}

func TestIntegration_ChatRoundTrip(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Send a simple chat request.
	resp, err := client.Chat(ctx, ollama.ChatRequest{
		Model: "llama3.2",
		Messages: []ollama.Message{
			{Role: "user", Content: "Reply with exactly: hello"},
		},
		Options: &ollama.ModelOptions{
			Temperature: ptrFloat64(0.0),
			NumPredict:  ptrInt(20),
		},
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if resp.Message.Content == "" {
		t.Fatal("Empty response from model")
	}
	if resp.EvalCount == 0 {
		t.Error("EvalCount should be > 0")
	}
	t.Logf("Response: %s", resp.Message.Content)
	t.Logf("Tokens/sec: %.1f", resp.TokensPerSecond())
}

func TestIntegration_ChatStream(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var chunks int
	var fullContent string
	err := client.ChatStream(ctx, ollama.ChatRequest{
		Model: "llama3.2",
		Messages: []ollama.Message{
			{Role: "user", Content: "Say 'test' and nothing else"},
		},
		Options: &ollama.ModelOptions{
			Temperature: ptrFloat64(0.0),
			NumPredict:  ptrInt(10),
		},
	}, func(resp ollama.ChatResponse) {
		chunks++
		fullContent += resp.Message.Content
	})
	if err != nil {
		t.Fatalf("ChatStream failed: %v", err)
	}
	if chunks == 0 {
		t.Error("Expected at least 1 chunk")
	}
	if fullContent == "" {
		t.Error("Expected non-empty streamed content")
	}
	t.Logf("Received %d chunks, content: %s", chunks, fullContent)
}

func TestIntegration_HistoryPersistence(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Create a temp history store.
	store, err := history.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	sessionID := store.NewSession()

	// Chat and save to history.
	resp, err := client.Chat(ctx, ollama.ChatRequest{
		Model: "llama3.2",
		Messages: []ollama.Message{
			{Role: "user", Content: "What is 2+2?"},
		},
		Options: &ollama.ModelOptions{
			Temperature: ptrFloat64(0.0),
			NumPredict:  ptrInt(20),
		},
	})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	now := time.Now()
	if err := store.Append(sessionID, history.Message{
		Role: "user", Content: "What is 2+2?", Timestamp: now,
	}); err != nil {
		t.Fatalf("Append user: %v", err)
	}
	if err := store.Append(sessionID, history.Message{
		Role: "assistant", Content: resp.Message.Content, Timestamp: now,
	}); err != nil {
		t.Fatalf("Append assistant: %v", err)
	}

	// Reload and verify.
	msgs, err := store.Load(sessionID)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("Expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[1].Role != "assistant" {
		t.Errorf("Unexpected roles: %s, %s", msgs[0].Role, msgs[1].Role)
	}
	if msgs[1].Content == "" {
		t.Error("Assistant content should not be empty")
	}
	t.Logf("Persisted conversation: user=%q, assistant=%q", msgs[0].Content, msgs[1].Content)
}

func TestIntegration_BenchSingleCase(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cfg := config.DefaultConfig()
	profile, _ := config.GetProfile(cfg, "default")

	profiles := map[string]*config.ModelProfile{
		"default": profile,
	}

	suite := &bench.TestSuite{
		Name: "integration_test",
		Cases: []bench.TestCase{
			{
				ID:             "int_01",
				Category:       "generation",
				Prompt:         "Write a Go function Add(a, b int) int that returns the sum.",
				ExpectedTraits: []string{"contains_code_block", "contains_function", "not_empty"},
				Language:       "go",
			},
		},
	}

	runner := bench.NewRunner(client, profiles)
	reports, err := runner.RunSuite(ctx, suite, bench.BenchConfig{
		Profiles: []string{"default"},
		Runs:     1,
	}, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatalf("RunSuite: %v", err)
	}

	if len(reports) != 1 {
		t.Fatalf("Expected 1 report, got %d", len(reports))
	}
	r := reports[0]
	if len(r.Results) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(r.Results))
	}
	m := r.Results[0]
	t.Logf("Tokens/sec: %.1f, Quality: %.2f, Response time: %dms", m.TokensPerSecond, m.QualityScore, m.ResponseTimeMs)

	if m.TokensPerSecond <= 0 {
		t.Error("TokensPerSecond should be > 0")
	}
	if m.QualityScore <= 0 {
		t.Error("QualityScore should be > 0")
	}

	// Verify report rendering.
	comparison := bench.Compare(reports)
	md := comparison.RenderMarkdown()
	if md == "" {
		t.Error("Empty markdown report")
	}
	t.Log("\n" + md)
}

func TestIntegration_ListModels(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	models, err := client.ListModels(ctx)
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) == 0 {
		t.Skip("No models installed")
	}
	for _, m := range models {
		t.Logf("Model: %s (size: %d, family: %s, params: %s, quant: %s)",
			m.Name, m.Size, m.Details.Family, m.Details.ParameterSize, m.Details.QuantizationLevel)
	}
}

func TestIntegration_SystemPromptEffect(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	sysPrompt, err := prompt.BuildSystemPrompt("code-assistant", "go")
	if err != nil {
		t.Fatalf("BuildSystemPrompt: %v", err)
	}

	// With system prompt.
	respWith, err := client.Chat(ctx, ollama.ChatRequest{
		Model: "llama3.2",
		Messages: []ollama.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: "Write a function to check if a number is prime"},
		},
		Options: &ollama.ModelOptions{
			Temperature: ptrFloat64(0.1),
			NumPredict:  ptrInt(500),
		},
	})
	if err != nil {
		t.Fatalf("Chat with system prompt: %v", err)
	}

	// Without system prompt.
	respWithout, err := client.Chat(ctx, ollama.ChatRequest{
		Model: "llama3.2",
		Messages: []ollama.Message{
			{Role: "user", Content: "Write a function to check if a number is prime"},
		},
		Options: &ollama.ModelOptions{
			Temperature: ptrFloat64(0.1),
			NumPredict:  ptrInt(500),
		},
	})
	if err != nil {
		t.Fatalf("Chat without system prompt: %v", err)
	}

	t.Logf("With system prompt (%d tokens): %.100s...", respWith.EvalCount, respWith.Message.Content)
	t.Logf("Without system prompt (%d tokens): %.100s...", respWithout.EvalCount, respWithout.Message.Content)
}

func ptrFloat64(v float64) *float64 { return &v }
func ptrInt(v int) *int             { return &v }

// TestIntegration_BenchReport verifies that a full benchmark produces a valid report file.
func TestIntegration_BenchReport(t *testing.T) {
	client := ollamaClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cfg := config.DefaultConfig()
	defaultProfile, _ := config.GetProfile(cfg, "default")
	preciseProfile, _ := config.GetProfile(cfg, "precise")

	profiles := map[string]*config.ModelProfile{
		"default": defaultProfile,
		"precise": preciseProfile,
	}

	suite := &bench.TestSuite{
		Name: "report_test",
		Cases: []bench.TestCase{
			{
				ID:             "rpt_01",
				Category:       "generation",
				Prompt:         "Write a Go function that reverses a string.",
				ExpectedTraits: []string{"contains_code_block", "not_empty"},
				Language:       "go",
			},
		},
	}

	runner := bench.NewRunner(client, profiles)
	reports, err := runner.RunSuite(ctx, suite, bench.BenchConfig{
		Profiles: []string{"default", "precise"},
		Runs:     1,
	}, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatalf("RunSuite: %v", err)
	}

	comparison := bench.Compare(reports)

	// Write to temp file.
	outDir := t.TempDir()
	mdPath := outDir + "/comparison.md"
	csvPath := outDir + "/comparison.csv"
	if err := os.WriteFile(mdPath, []byte(comparison.RenderMarkdown()), 0o644); err != nil {
		t.Fatalf("Write markdown: %v", err)
	}
	if err := os.WriteFile(csvPath, []byte(comparison.RenderCSV()), 0o644); err != nil {
		t.Fatalf("Write CSV: %v", err)
	}

	// Verify files exist and are non-empty.
	for _, path := range []string{mdPath, csvPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat %s: %v", path, err)
		}
		if info.Size() == 0 {
			t.Errorf("Report file %s is empty", path)
		}
	}
	t.Log("\n" + comparison.RenderMarkdown())
}
