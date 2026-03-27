package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"codechat/internal/config"
	"codechat/internal/ollama"
	"codechat/internal/prompt"
)

// Runner executes benchmark suites against configured model profiles.
type Runner struct {
	client  *ollama.Client
	configs map[string]*config.ModelProfile
}

// NewRunner creates a Runner with the given Ollama client and profile configs.
func NewRunner(client *ollama.Client, configs map[string]*config.ModelProfile) *Runner {
	return &Runner{
		client:  client,
		configs: configs,
	}
}

// RunSuite runs all test cases in the suite for each profile specified in benchCfg.
// progressFn is called with status updates (may be nil).
func (r *Runner) RunSuite(ctx context.Context, suite *TestSuite, benchCfg BenchConfig, progressFn func(string)) ([]BenchReport, error) {
	if progressFn == nil {
		progressFn = func(string) {}
	}

	var reports []BenchReport

	for _, profileName := range benchCfg.Profiles {
		profile, ok := r.configs[profileName]
		if !ok {
			return nil, fmt.Errorf("profile %q not found in configs", profileName)
		}

		var systemPrompt string
		if profile.SystemPromptTemplate != "" {
			var err error
			systemPrompt, err = prompt.BuildSystemPrompt(profile.SystemPromptTemplate, "go")
			if err != nil {
				return nil, fmt.Errorf("building system prompt for profile %q: %w", profileName, err)
			}
		}

		report := BenchReport{
			Timestamp:   time.Now(),
			ProfileName: profileName,
			SuiteName:   suite.Name,
		}

		for _, tc := range suite.Cases {
			var sumResponseTime int64
			var sumTokensGenerated int
			var sumTokensPerSecond float64
			var sumPromptTokens int
			var sumQuality float64

			for run := 1; run <= benchCfg.Runs; run++ {
				progressFn(fmt.Sprintf("Profile: %s, Test: %s, Run: %d/%d", profileName, tc.ID, run, benchCfg.Runs))

				var messages []ollama.Message
				if systemPrompt != "" {
					messages = append(messages, ollama.Message{Role: "system", Content: systemPrompt})
				}
				messages = append(messages, ollama.Message{Role: "user", Content: tc.Prompt})

				req := ollama.ChatRequest{
					Model:    profile.ModelName,
					Messages: messages,
					Options: &ollama.ModelOptions{
						Temperature:   ptrFloat64(profile.Temperature),
						NumPredict:    ptrInt(profile.MaxTokens),
						NumCtx:        ptrInt(profile.ContextWindow),
						TopP:          ptrFloat64(profile.TopP),
						RepeatPenalty: ptrFloat64(profile.RepeatPenalty),
					},
				}

				start := time.Now()
				resp, err := r.client.Chat(ctx, req)
				elapsed := time.Since(start)

				if err != nil {
					return nil, fmt.Errorf("chat request for profile %q, test %q, run %d: %w", profileName, tc.ID, run, err)
				}

				quality := CheckQuality(resp.Message.Content, tc)

				sumResponseTime += elapsed.Milliseconds()
				sumTokensGenerated += resp.EvalCount
				sumTokensPerSecond += resp.TokensPerSecond()
				sumPromptTokens += resp.PromptEvalCount
				sumQuality += quality.Score
			}

			runs := float64(benchCfg.Runs)
			m := Metrics{
				ProfileName:     profileName,
				TestCaseID:      tc.ID,
				Category:        tc.Category,
				ResponseTimeMs:  int64(float64(sumResponseTime) / runs),
				TokensGenerated: int(float64(sumTokensGenerated) / runs),
				TokensPerSecond: sumTokensPerSecond / runs,
				PromptTokens:    int(float64(sumPromptTokens) / runs),
				QualityScore:    sumQuality / runs,
			}

			report.Results = append(report.Results, m)
		}

		reports = append(reports, report)
	}

	return reports, nil
}

// LoadTestSuite reads a JSON file and returns a parsed TestSuite.
func LoadTestSuite(path string) (*TestSuite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading test suite: %w", err)
	}

	var suite TestSuite
	if err := json.Unmarshal(data, &suite); err != nil {
		return nil, fmt.Errorf("parsing test suite: %w", err)
	}

	return &suite, nil
}

func ptrFloat64(v float64) *float64 {
	return &v
}

func ptrInt(v int) *int {
	return &v
}
