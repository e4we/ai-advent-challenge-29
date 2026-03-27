package bench

import "time"

// TestCase defines a single benchmark test case.
type TestCase struct {
	ID             string   `json:"id"`
	Category       string   `json:"category"`
	Prompt         string   `json:"prompt"`
	ExpectedTraits []string `json:"expected_traits"`
	Language       string   `json:"language"`
}

// TestSuite is a named collection of test cases.
type TestSuite struct {
	Name  string     `json:"name"`
	Cases []TestCase `json:"cases"`
}

// BenchConfig holds parameters for a benchmark run.
type BenchConfig struct {
	Profiles  []string
	SuitePath string
	Runs      int
}

// Metrics captures performance and quality data for a single test case.
type Metrics struct {
	ProfileName    string
	TestCaseID     string
	Category       string
	ResponseTimeMs int64
	TokensGenerated int
	TokensPerSecond float64
	PromptTokens    int
	QualityScore    float64
}

// BenchReport aggregates results from running a test suite against one profile.
type BenchReport struct {
	Timestamp   time.Time
	ProfileName string
	SuiteName   string
	Results     []Metrics
}

// AverageTokensPerSecond returns the mean tokens/sec across all results.
func (r *BenchReport) AverageTokensPerSecond() float64 {
	if len(r.Results) == 0 {
		return 0
	}
	var sum float64
	for _, m := range r.Results {
		sum += m.TokensPerSecond
	}
	return sum / float64(len(r.Results))
}

// AverageQualityScore returns the mean quality score across all results.
func (r *BenchReport) AverageQualityScore() float64 {
	if len(r.Results) == 0 {
		return 0
	}
	var sum float64
	for _, m := range r.Results {
		sum += m.QualityScore
	}
	return sum / float64(len(r.Results))
}

// AverageResponseTimeMs returns the mean response time in milliseconds across all results.
func (r *BenchReport) AverageResponseTimeMs() float64 {
	if len(r.Results) == 0 {
		return 0
	}
	var sum int64
	for _, m := range r.Results {
		sum += m.ResponseTimeMs
	}
	return float64(sum) / float64(len(r.Results))
}
