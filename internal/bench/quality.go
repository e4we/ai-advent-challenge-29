package bench

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// QualityResult holds the outcome of quality checks against a response.
type QualityResult struct {
	Score  float64
	Checks map[string]bool
}

// CheckQuality evaluates a response against the expected traits in a test case.
func CheckQuality(response string, tc TestCase) QualityResult {
	result := QualityResult{
		Checks: make(map[string]bool),
	}

	checked := 0
	passed := 0

	for _, trait := range tc.ExpectedTraits {
		ok, known := checkTrait(trait, response)
		if !known {
			continue
		}
		checked++
		result.Checks[trait] = ok
		if ok {
			passed++
		}
	}

	if checked > 0 {
		result.Score = float64(passed) / float64(checked)
	}

	return result
}

func checkTrait(trait, response string) (passed, known bool) {
	switch trait {
	case "contains_code_block":
		return strings.Contains(response, "```"), true
	case "contains_function":
		return strings.Contains(response, "func "), true
	case "compiles_go":
		return compilesGo(response), true
	case "not_empty":
		return strings.TrimSpace(response) != "", true
	case "mentions_error":
		return strings.Contains(response, "error") ||
			strings.Contains(response, "Error") ||
			strings.Contains(response, "err"), true
	default:
		return false, false
	}
}

func compilesGo(response string) bool {
	code := extractGoCode(response)
	if code == "" {
		return false
	}

	tmpDir, err := os.MkdirTemp("", "bench-compile-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(tmpDir)

	srcPath := filepath.Join(tmpDir, "main.go")
	if err := os.WriteFile(srcPath, []byte(code), 0o644); err != nil {
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(tmpDir, "out"), srcPath)
	cmd.Dir = tmpDir
	return cmd.Run() == nil
}

func extractGoCode(response string) string {
	// Try ```go ... ``` first.
	if idx := strings.Index(response, "```go"); idx != -1 {
		start := idx + len("```go")
		// Skip optional newline after opening fence.
		if start < len(response) && response[start] == '\n' {
			start++
		}
		end := strings.Index(response[start:], "```")
		if end != -1 {
			return response[start : start+end]
		}
	}

	// Fallback: ``` ... ```
	if idx := strings.Index(response, "```"); idx != -1 {
		start := idx + len("```")
		if start < len(response) && response[start] == '\n' {
			start++
		}
		end := strings.Index(response[start:], "```")
		if end != -1 {
			return response[start : start+end]
		}
	}

	return ""
}
