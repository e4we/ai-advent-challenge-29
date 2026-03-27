package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPing(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}
			if r.Method != http.MethodGet {
				t.Errorf("unexpected method: %s", r.Method)
			}
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "Ollama is running")
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		if err := c.Ping(context.Background()); err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
	})

	t.Run("failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, "internal error")
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		err := c.Ping(context.Background())
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		var ollamaErr *OllamaError
		if !errors.As(err, &ollamaErr) {
			t.Fatalf("expected OllamaError, got: %T", err)
		}
		if ollamaErr.StatusCode != http.StatusInternalServerError {
			t.Errorf("expected status 500, got %d", ollamaErr.StatusCode)
		}
	})
}

func TestChat(t *testing.T) {
	want := ChatResponse{
		Model: "llama3",
		Message: Message{
			Role:    "assistant",
			Content: "Hello! How can I help you?",
		},
		Done:               true,
		TotalDuration:      5000000000,
		LoadDuration:       1000000000,
		PromptEvalCount:    10,
		PromptEvalDuration: 500000000,
		EvalCount:          20,
		EvalDuration:       2000000000, // 2 seconds in nanoseconds
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method: %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("unexpected content-type: %s", ct)
		}

		var req ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Stream {
			t.Error("expected stream=false for Chat()")
		}
		if req.Model != "llama3" {
			t.Errorf("unexpected model: %s", req.Model)
		}
		if len(req.Messages) != 1 || req.Messages[0].Content != "Hi" {
			t.Errorf("unexpected messages: %+v", req.Messages)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(want)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	got, err := c.Chat(context.Background(), ChatRequest{
		Model:    "llama3",
		Messages: []Message{{Role: "user", Content: "Hi"}},
		Stream:   true, // should be forced to false
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Model != want.Model {
		t.Errorf("model: got %q, want %q", got.Model, want.Model)
	}
	if got.Message.Content != want.Message.Content {
		t.Errorf("content: got %q, want %q", got.Message.Content, want.Message.Content)
	}
	if got.EvalCount != want.EvalCount {
		t.Errorf("eval_count: got %d, want %d", got.EvalCount, want.EvalCount)
	}

	// TokensPerSecond: 20 tokens / 2 seconds = 10 tokens/sec
	tps := got.TokensPerSecond()
	if tps != 10.0 {
		t.Errorf("TokensPerSecond: got %f, want 10.0", tps)
	}
}

func TestTokensPerSecondZeroDuration(t *testing.T) {
	r := ChatResponse{EvalCount: 10, EvalDuration: 0}
	if tps := r.TokensPerSecond(); tps != 0 {
		t.Errorf("expected 0 for zero duration, got %f", tps)
	}
}

func TestChatStream(t *testing.T) {
	chunks := []ChatResponse{
		{Model: "llama3", Message: Message{Role: "assistant", Content: "Hello"}, Done: false},
		{Model: "llama3", Message: Message{Role: "assistant", Content: " world"}, Done: false},
		{Model: "llama3", Message: Message{Role: "assistant", Content: "!"}, Done: true, EvalCount: 3, EvalDuration: 1000000000},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}

		var req ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if !req.Stream {
			t.Error("expected stream=true for ChatStream()")
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("expected ResponseWriter to be a Flusher")
		}

		enc := json.NewEncoder(w)
		for _, chunk := range chunks {
			if err := enc.Encode(chunk); err != nil {
				t.Fatalf("encode chunk: %v", err)
			}
			flusher.Flush()
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)

	var received []ChatResponse
	err := c.ChatStream(context.Background(), ChatRequest{
		Model:    "llama3",
		Messages: []Message{{Role: "user", Content: "Hi"}},
		Stream:   false, // should be forced to true
	}, func(resp ChatResponse) {
		received = append(received, resp)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(received) != len(chunks) {
		t.Fatalf("received %d chunks, want %d", len(received), len(chunks))
	}
	for i, got := range received {
		if got.Message.Content != chunks[i].Message.Content {
			t.Errorf("chunk %d content: got %q, want %q", i, got.Message.Content, chunks[i].Message.Content)
		}
		if got.Done != chunks[i].Done {
			t.Errorf("chunk %d done: got %v, want %v", i, got.Done, chunks[i].Done)
		}
	}
}

func TestListModels(t *testing.T) {
	want := []ModelInfo{
		{
			Name: "llama3:latest",
			Size: 4700000000,
			Details: ModelDetails{
				Family:            "llama",
				ParameterSize:     "8B",
				QuantizationLevel: "Q4_0",
			},
		},
		{
			Name: "mistral:latest",
			Size: 4100000000,
			Details: ModelDetails{
				Family:            "mistral",
				ParameterSize:     "7B",
				QuantizationLevel: "Q4_0",
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: %s", r.Method)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(listModelsResponse{Models: want})
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	got, err := c.ListModels(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != len(want) {
		t.Fatalf("got %d models, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Name != want[i].Name {
			t.Errorf("model %d name: got %q, want %q", i, got[i].Name, want[i].Name)
		}
		if got[i].Size != want[i].Size {
			t.Errorf("model %d size: got %d, want %d", i, got[i].Size, want[i].Size)
		}
		if got[i].Details.Family != want[i].Details.Family {
			t.Errorf("model %d family: got %q, want %q", i, got[i].Details.Family, want[i].Details.Family)
		}
	}
}

func TestOllamaError(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
	}{
		{"bad request", http.StatusBadRequest, `{"error": "model not found"}`},
		{"not found", http.StatusNotFound, `{"error": "not found"}`},
		{"server error", http.StatusInternalServerError, "unexpected failure"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()

			c := NewClient(srv.URL)
			_, err := c.Chat(context.Background(), ChatRequest{
				Model:    "nonexistent",
				Messages: []Message{{Role: "user", Content: "hi"}},
			})
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			var ollamaErr *OllamaError
			if !errors.As(err, &ollamaErr) {
				t.Fatalf("expected OllamaError, got: %T: %v", err, err)
			}
			if ollamaErr.StatusCode != tt.statusCode {
				t.Errorf("status: got %d, want %d", ollamaErr.StatusCode, tt.statusCode)
			}
			if ollamaErr.Message == "" {
				t.Error("expected non-empty error message")
			}
		})
	}
}

func TestWithTimeout(t *testing.T) {
	c := NewClient("http://localhost:11434", WithTimeout(5*time.Second))
	if c.httpClient.Timeout != 5*time.Second {
		t.Errorf("timeout: got %v, want 5s", c.httpClient.Timeout)
	}
}

func TestWithHTTPClient(t *testing.T) {
	custom := &http.Client{Timeout: 99 * time.Second}
	c := NewClient("http://localhost:11434", WithHTTPClient(custom))
	if c.httpClient != custom {
		t.Error("expected custom HTTP client to be used")
	}
}
