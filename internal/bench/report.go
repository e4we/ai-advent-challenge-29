package bench

import (
	"fmt"
	"strings"
)

// ComparisonReport holds a side-by-side comparison of multiple profile results.
type ComparisonReport struct {
	Profiles []string
	Rows     []ComparisonRow
}

// ComparisonRow is a single metric row in the comparison table.
type ComparisonRow struct {
	Metric string
	Values map[string]string
}

// Compare builds a ComparisonReport from multiple BenchReports.
func Compare(reports []BenchReport) *ComparisonReport {
	cr := &ComparisonReport{}

	for _, r := range reports {
		cr.Profiles = append(cr.Profiles, r.ProfileName)
	}

	metricNames := []string{
		"Avg Tokens/sec",
		"Avg Response Time (ms)",
		"Avg Quality Score",
		"Total Test Cases",
	}

	for _, name := range metricNames {
		row := ComparisonRow{
			Metric: name,
			Values: make(map[string]string),
		}
		for _, r := range reports {
			switch name {
			case "Avg Tokens/sec":
				row.Values[r.ProfileName] = fmt.Sprintf("%.1f", r.AverageTokensPerSecond())
			case "Avg Response Time (ms)":
				row.Values[r.ProfileName] = fmt.Sprintf("%.0f", r.AverageResponseTimeMs())
			case "Avg Quality Score":
				row.Values[r.ProfileName] = fmt.Sprintf("%.2f", r.AverageQualityScore())
			case "Total Test Cases":
				row.Values[r.ProfileName] = fmt.Sprintf("%d", len(r.Results))
			}
		}
		cr.Rows = append(cr.Rows, row)
	}

	return cr
}

// RenderMarkdown returns the comparison table as a Markdown string.
func (cr *ComparisonReport) RenderMarkdown() string {
	var b strings.Builder

	// Header row.
	b.WriteString("| Metric |")
	for _, p := range cr.Profiles {
		b.WriteString(" ")
		b.WriteString(p)
		b.WriteString(" |")
	}
	b.WriteString("\n")

	// Separator row.
	b.WriteString("|--------|")
	for range cr.Profiles {
		b.WriteString("--------|")
	}
	b.WriteString("\n")

	// Data rows.
	for _, row := range cr.Rows {
		b.WriteString("| ")
		b.WriteString(row.Metric)
		b.WriteString(" |")
		for _, p := range cr.Profiles {
			b.WriteString(" ")
			b.WriteString(row.Values[p])
			b.WriteString(" |")
		}
		b.WriteString("\n")
	}

	return b.String()
}

// RenderCSV returns the comparison table as CSV text.
func (cr *ComparisonReport) RenderCSV() string {
	var b strings.Builder

	// Header.
	b.WriteString("Metric")
	for _, p := range cr.Profiles {
		b.WriteString(",")
		b.WriteString(p)
	}
	b.WriteString("\n")

	// Data rows.
	for _, row := range cr.Rows {
		b.WriteString(row.Metric)
		for _, p := range cr.Profiles {
			b.WriteString(",")
			b.WriteString(row.Values[p])
		}
		b.WriteString("\n")
	}

	return b.String()
}
