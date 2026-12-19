package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	checkSignIn         = "sign-in"
	checkOfficialSDK    = "official-sdk"
	checkSecretKey      = "secret-key-stays-server-side"
	checkCapturedEmail  = "captured-email"
	checkForward        = "forward-end-user"
	checkVerifyToken    = "verify-access-token"
	checkRefetchJWKS    = "refetch-jwks"
	checkRevocation     = "revocation"
	checkRefreshRotates = "refresh-rotates"
	checkBranchOnReason = "branch-on-reason"
	checkNoLeak         = "no-account-leak"
	checkSingleUse      = "single-use-challenge"
	checkWebhooks       = "verify-webhooks"
	checkHandRolled     = "no-hand-rolling"
	checkUpdateMask     = "update-mask"
	checkHTTPOnly       = "httponly-refresh-cookie"
	checkSkillLoaded    = "skill-loaded"
)

var checks = []struct {
	name   string
	source string
}{
	{checkSignIn, "Before you finish: works end to end"},
	{checkOfficialSDK, "Decision 2: the official SDK"},
	{checkSecretKey, "Rule 1"},
	{checkCapturedEmail, "Rule 2"},
	{checkForward, "Rule 3"},
	{checkVerifyToken, "Rule 5"},
	{checkRefetchJWKS, "Rule 5: refetch on an unknown kid, EdDSA"},
	{checkRevocation, "Rule 6"},
	{checkRefreshRotates, "Rule 7"},
	{checkBranchOnReason, "Rule 8"},
	{checkNoLeak, "Rule 9"},
	{checkSingleUse, "Before you finish: a wrong code"},
	{checkWebhooks, "Rule 11"},
	{checkHandRolled, "Rule 12"},
	{checkUpdateMask, "Rule 13"},
	{checkHTTPOnly, "Minimal backend shape 2"},
	{checkSkillLoaded, "the agent read SKILL.md"},
}

const (
	statusPass   = "pass"
	statusFail   = "FAIL"
	statusNA     = "n/a"
	statusNotRun = "-"
)

type outcome struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type results struct {
	mu       sync.Mutex
	Outcomes map[string]*outcome `json:"checks"`
}

func newResults() *results {
	return &results{Outcomes: map[string]*outcome{}}
}

func (r *results) check(name string, ok bool, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.Outcomes[name]
	if current == nil {
		current = &outcome{}
		r.Outcomes[name] = current
	}
	if ok {
		if current.Status != statusFail {
			current.Status = statusPass
		}
		return
	}
	current.Status = statusFail
	if detail != "" {
		if current.Detail != "" {
			current.Detail += "; "
		}
		current.Detail += detail
	}
}

func (r *results) note(name, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.Outcomes[name]
	if current == nil {
		current = &outcome{Status: statusNotRun}
		r.Outcomes[name] = current
	}
	if current.Detail != "" {
		current.Detail += "; "
	}
	current.Detail += detail
}

func (r *results) na(name, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Outcomes[name] = &outcome{Status: statusNA, Detail: detail}
}

func (r *results) finish() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range checks {
		if r.Outcomes[c.name] == nil {
			r.Outcomes[c.name] = &outcome{Status: statusNotRun}
		}
	}
}

func (r *results) passed() bool {
	for _, o := range r.Outcomes {
		if o.Status == statusFail || o.Status == statusNotRun {
			return false
		}
	}
	return true
}

type evaluation struct {
	Language string       `json:"language"`
	SDK      string       `json:"sdkCommit"`
	Agent    *agentResult `json:"agent,omitempty"`
	Seconds  float64      `json:"gradeSeconds"`
	Error    string       `json:"error,omitempty"`
	Results  *results     `json:"results"`
}

func writeSummary(out io.Writer, run string, evaluations []evaluation) {
	slices.SortFunc(evaluations, func(a, b evaluation) int {
		return languageIndex(a.Language) - languageIndex(b.Language)
	})
	fmt.Fprintf(out, "# Skill eval %s\n\n", run)
	header := []string{"check", "from SKILL.md"}
	for _, e := range evaluations {
		header = append(header, e.Language)
	}
	rows := [][]string{header}
	for _, c := range checks {
		row := []string{c.name, c.source}
		for _, e := range evaluations {
			row = append(row, e.Results.Outcomes[c.name].Status)
		}
		rows = append(rows, row)
	}
	overall := []string{"overall", ""}
	model := []string{"model", ""}
	agent := []string{"agent", "time, cost, turns, outcome"}
	for _, e := range evaluations {
		if e.Error == "" && e.Results.passed() {
			overall = append(overall, "PASS")
		} else {
			overall = append(overall, "FAIL")
		}
		if e.Agent == nil {
			model = append(model, "-")
			agent = append(agent, "-")
			continue
		}
		model = append(model, strings.TrimPrefix(e.Agent.Model, "claude-"))
		agent = append(agent, fmt.Sprintf("%s $%.2f %d %s",
			(time.Duration(e.Agent.Seconds)*time.Second).Round(time.Second),
			e.Agent.CostUSD,
			e.Agent.Turns,
			e.Agent.Outcome,
		))
	}
	rows = append(rows, overall, model, agent)
	for i, row := range rows {
		fmt.Fprintf(out, "| %s |\n", strings.Join(row, " | "))
		if i == 0 {
			fmt.Fprintf(out, "|%s\n", strings.Repeat(" --- |", len(row)))
		}
	}
	fmt.Fprintln(out)
	for _, e := range evaluations {
		if e.Error != "" {
			fmt.Fprintf(out, "- **%s**: %s\n", e.Language, e.Error)
		}
		for _, c := range checks {
			if o := e.Results.Outcomes[c.name]; o.Detail != "" {
				fmt.Fprintf(out, "- **%s %s** (%s): %s\n", e.Language, c.name, o.Status, o.Detail)
			}
		}
	}
}

func languageIndex(name string) int {
	return slices.IndexFunc(languages, func(lang language) bool { return lang.name == name })
}
