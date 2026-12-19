//go:build conformance

package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

type finding struct {
	Condition    string         `json:"condition"`
	Result       string         `json:"result"`
	Message      string         `json:"message"`
	Requirements []string       `json:"requirements,omitempty"`
	Details      map[string]any `json:"details,omitempty"`
}

type moduleResult struct {
	Module       string            `json:"module"`
	Variant      map[string]string `json:"variant,omitempty"`
	TestID       string            `json:"test_id,omitempty"`
	LogURL       string            `json:"log_url,omitempty"`
	Status       string            `json:"status"`
	Result       string            `json:"result"`
	Seconds      float64           `json:"seconds"`
	NotRun       string            `json:"not_run,omitempty"`
	HarnessError string            `json:"harness_error,omitempty"`
	Notes        []string          `json:"notes,omitempty"`
	Findings     []finding         `json:"findings,omitempty"`
	Browser      []navigation      `json:"browser,omitempty"`
}

type planResult struct {
	Plan    string         `json:"plan"`
	PlanID  string         `json:"plan_id,omitempty"`
	PlanURL string         `json:"plan_url,omitempty"`
	Started time.Time      `json:"started"`
	Seconds float64        `json:"seconds"`
	Error   string         `json:"error,omitempty"`
	Modules []moduleResult `json:"modules"`
}

func (m moduleResult) passed() bool {
	return m.Result == "PASSED" && m.HarnessError == "" && m.NotRun == ""
}

func (m moduleResult) brief() string {
	switch {
	case m.HarnessError != "":
		return "harness: " + truncate(m.HarnessError, 160)
	case m.NotRun != "":
		return "not run: " + m.NotRun
	}
	var failures, others []string
	for _, f := range m.Findings {
		switch {
		case f.Condition == m.Module && f.Result == "SKIPPED":
			return truncate(strings.TrimPrefix(f.Message, "The test was skipped: "), 160)
		case f.Condition == m.Module:
		case f.Result == "FAILURE":
			failures = append(failures, f.Condition)
		default:
			others = append(others, f.Condition)
		}
	}
	if len(failures) > 0 {
		return strings.Join(dedupe(failures), ", ")
	}
	return strings.Join(dedupe(others), ", ")
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func table(plans []planResult) string {
	var b strings.Builder
	for _, p := range plans {
		counts := map[string]int{}
		for _, m := range p.Modules {
			key := m.Result
			if m.NotRun != "" || m.Status == "NOT_RUN" {
				key = "NOT RUN"
			}
			counts[key]++
		}
		fmt.Fprintf(&b, "%s (%s, %.0fs): ", p.Plan, p.PlanURL, p.Seconds)
		var summary []string
		for _, k := range []string{"PASSED", "FAILED", "WARNING", "REVIEW", "SKIPPED", "INTERRUPTED", "UNKNOWN", "NOT RUN"} {
			if counts[k] > 0 {
				summary = append(summary, fmt.Sprintf("%d %s", counts[k], k))
			}
		}
		b.WriteString(strings.Join(summary, ", ") + "\n")
		if p.Error != "" {
			fmt.Fprintf(&b, "  plan error: %s\n", p.Error)
		}
		w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "  MODULE\tSTATUS\tRESULT\tSECONDS")
		for _, m := range p.Modules {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%.1f\n", m.Module+variantSuffix(m.Variant), m.Status, m.Result, m.Seconds)
		}
		_ = w.Flush()
		for _, m := range p.Modules {
			if m.passed() {
				continue
			}
			fmt.Fprintf(&b, "\n  %s%s: %s %s\n", m.Module, variantSuffix(m.Variant), m.Status, m.Result)
			if m.LogURL != "" {
				fmt.Fprintf(&b, "    log: %s\n", m.LogURL)
			}
			if m.NotRun != "" {
				fmt.Fprintf(&b, "    not run: %s\n", m.NotRun)
			}
			if m.HarnessError != "" {
				fmt.Fprintf(&b, "    harness error: %s\n", m.HarnessError)
			}
			for _, f := range m.Findings {
				fmt.Fprintf(&b, "    %s %s: %s\n", f.Result, f.Condition, truncate(f.Message, 400))
			}
			for _, n := range m.Notes {
				fmt.Fprintf(&b, "    note: %s\n", n)
			}
			for _, nav := range m.Browser {
				if nav.Kind != navCallback || nav.Error != "" {
					fmt.Fprintf(&b, "    browser: %s %s %s\n", nav.Method, stripQuery(nav.Start), nav.summary())
				}
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

func variantSuffix(v map[string]string) string {
	if v == nil {
		return ""
	}
	var parts []string
	for _, k := range []string{"client_auth_type", "response_mode"} {
		if v[k] != "" && v[k] != "client_secret_basic" && v[k] != "default" {
			parts = append(parts, v[k])
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
