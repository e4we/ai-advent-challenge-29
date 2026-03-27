package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Message represents a single message in a chat conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ModelOptions holds optional model parameters for a chat request.
type ModelOptions struct {
	Temperature   *float64 `json:"temperature,omitempty"`
	NumPredict    *int     `json:"num_predict,omitempty"`
	NumCtx        *int     `json:"num_ctx,omitempty"`
	TopP          *float64 `json:"top_p,omitempty"`
	RepeatPenalty *float64 `json:"repeat_penalty,omitempty"`
}

// ChatRequest is the payload sent to POST /api/chat.
type ChatRequest struct {
	Model    string       `json:"model"`
	Messages []Message    `json:"messages"`
	Stream   bool         `json:"stream"`
	Options  *ModelOptions `json:"options,omitempty"`
}

// ChatResponse is the response returned from POST /api/chat.
type ChatResponse struct {
	Model              string  `json:"model"`
	Message            Message `json:"message"`
	Done               bool    `json:"done"`
	TotalDuration      int64   `json:"total_duration"`
	LoadDuration       int64   `json:"load_duration"`
	PromptEvalCount    int     `json:"prompt_eval_count"`
	PromptEvalDuration int64   `json:"prompt_eval_duration"`
	EvalCount          int     `json:"eval_count"`
	EvalDuration       int64   `json:"eval_duration"`
}

// TokensPerSecond calculates the generation speed in tokens per second.
// EvalDuration is in nanoseconds.
func (r ChatResponse) TokensPerSecond() float64 {
	if r.EvalDuration == 0 {
		return 0
	}
	seconds := float64(r.EvalDuration) / float64(time.Second)
	return float64(r.EvalCount) / seconds
}

// ModelInfo represents a model entry from the /api/tags endpoint.
type ModelInfo struct {
	Name    string       `json:"name"`
	Size    int64        `json:"size"`
	Details ModelDetails `json:"details"`
}

// ModelDetails holds detailed information about a model.
type ModelDetails struct {
	Family            string `json:"family"`
	ParameterSize     string `json:"parameter_size"`
	QuantizationLevel string `json:"quantization_level"`
}

// listModelsResponse is used internally to deserialize /api/tags.
type listModelsResponse struct {
	Models []ModelInfo `json:"models"`
}

// showModelRequest is the payload sent to POST /api/show.
type showModelRequest struct {
	Name string `json:"name"`
}

// showModelResponse is used internally to deserialize POST /api/show.
type showModelResponse struct {
	Details ModelDetails `json:"details"`
}

// createModelRequest is the payload sent to POST /api/create.
type createModelRequest struct {
	Name      string `json:"name"`
	Modelfile string `json:"modelfile"`
	Stream    bool   `json:"stream"`
}

// OllamaError represents an error response from the Ollama API.
type OllamaError struct {
	StatusCode int
	Message    string
}

func (e *OllamaError) Error() string {
	return fmt.Sprintf("ollama: HTTP %d: %s", e.StatusCode, e.Message)
}

// ClientOption is a functional option for configuring Client.
type ClientOption func(*Client)

// WithTimeout sets the HTTP client timeout.
func WithTimeout(d time.Duration) ClientOption {
	return func(c *Client) {
		c.httpClient.Timeout = d
	}
}

// WithHTTPClient replaces the default HTTP client entirely.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = hc
	}
}

// Client is an HTTP client for the Ollama REST API.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new Ollama API client.
// The baseURL should be the root URL of the Ollama server (e.g. "http://localhost:11434").
func NewClient(baseURL string, opts ...ClientOption) *Client {
	c := &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// doRequest is an internal helper that sends a JSON request and returns the raw response.
func (c *Client) doRequest(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("ollama: marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	url := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("ollama: create request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama: do request: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)

		msg := string(respBody)
		// Try to extract the "error" field from JSON response.
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Error != "" {
			msg = errResp.Error
		}

		return nil, &OllamaError{
			StatusCode: resp.StatusCode,
			Message:    msg,
		}
	}

	return resp, nil
}

// Ping checks connectivity to the Ollama server.
func (c *Client) Ping(ctx context.Context) error {
	resp, err := c.doRequest(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Chat sends a non-streaming chat request and returns the complete response.
func (c *Client) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	req.Stream = false

	resp, err := c.doRequest(ctx, http.MethodPost, "/api/chat", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var chatResp ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResp); err != nil {
		return nil, fmt.Errorf("ollama: decode chat response: %w", err)
	}
	return &chatResp, nil
}

// ChatStream sends a streaming chat request and calls handler for each chunk.
// The response body is NDJSON — one JSON object per line.
func (c *Client) ChatStream(ctx context.Context, req ChatRequest, handler func(ChatResponse)) error {
	req.Stream = true

	resp, err := c.doRequest(ctx, http.MethodPost, "/api/chat", req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	for {
		var chunk ChatResponse
		if err := dec.Decode(&chunk); err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("ollama: decode stream chunk: %w", err)
		}
		handler(chunk)
		if chunk.Done {
			return nil
		}
	}
}

// ListModels returns all locally available models.
func (c *Client) ListModels(ctx context.Context) ([]ModelInfo, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var listResp listModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		return nil, fmt.Errorf("ollama: decode list models response: %w", err)
	}
	return listResp.Models, nil
}

// ShowModel returns details about a specific model.
func (c *Client) ShowModel(ctx context.Context, name string) (*ModelDetails, error) {
	resp, err := c.doRequest(ctx, http.MethodPost, "/api/show", showModelRequest{Name: name})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var showResp showModelResponse
	if err := json.NewDecoder(resp.Body).Decode(&showResp); err != nil {
		return nil, fmt.Errorf("ollama: decode show model response: %w", err)
	}
	return &showResp.Details, nil
}

// CreateModel creates a new model from a Modelfile.
func (c *Client) CreateModel(ctx context.Context, name string, modelfile string) error {
	resp, err := c.doRequest(ctx, http.MethodPost, "/api/create", createModelRequest{
		Name:      name,
		Modelfile: modelfile,
		Stream:    false,
	})
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
