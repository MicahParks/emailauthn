//go:build conformance

package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type suite struct {
	baseURL string
	client  *http.Client
}

func (s *suite) do(ctx context.Context, method, path string, query url.Values, contentType string, body []byte, want int, out any) error {
	target := s.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("suite %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("suite %s %s: read response: %w", method, path, err)
	}
	if resp.StatusCode != want {
		return fmt.Errorf("suite %s %s: HTTP %d: %s", method, path, resp.StatusCode, truncate(string(raw), 500))
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("suite %s %s: decode response: %w", method, path, err)
	}
	return nil
}

type planModule struct {
	TestModule string            `json:"testModule"`
	Variant    map[string]string `json:"variant"`
}

type createdPlan struct {
	ID      string       `json:"id"`
	Modules []planModule `json:"modules"`
}

func (s *suite) createPlan(ctx context.Context, name string, variant map[string]string, config any) (createdPlan, error) {
	body, err := json.Marshal(config)
	if err != nil {
		return createdPlan{}, err
	}
	query := url.Values{"planName": {name}}
	if len(variant) > 0 {
		v, err := json.Marshal(variant)
		if err != nil {
			return createdPlan{}, err
		}
		query.Set("variant", string(v))
	}
	var plan createdPlan
	err = s.do(ctx, http.MethodPost, "/api/plan", query, "application/json", body, http.StatusCreated, &plan)
	return plan, err
}

func (s *suite) createModule(ctx context.Context, planID string, m planModule) (string, error) {
	query := url.Values{"test": {m.TestModule}, "plan": {planID}}
	if len(m.Variant) > 0 {
		v, err := json.Marshal(m.Variant)
		if err != nil {
			return "", err
		}
		query.Set("variant", string(v))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := s.do(ctx, http.MethodPost, "/api/runner", query, "", nil, http.StatusCreated, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (s *suite) waitState(ctx context.Context, id string, states []string, timeout time.Duration) (string, error) {
	var out struct {
		State   string `json:"state"`
		Timeout bool   `json:"timeout"`
	}
	query := url.Values{"states": {strings.Join(states, ",")}, "timeoutMs": {fmt.Sprint(timeout.Milliseconds())}}
	if err := s.do(ctx, http.MethodGet, "/api/runner/"+id+"/wait-state", query, "", nil, http.StatusOK, &out); err != nil {
		return "", err
	}
	return out.State, nil
}

type pendingURL struct {
	URL    string `json:"url"`
	Method string `json:"method"`
}

type runnerStatus struct {
	Browser struct {
		URLsWithMethod  []pendingURL `json:"urlsWithMethod"`
		UploadsRequired int          `json:"uploadsRequired"`
	} `json:"browser"`
}

func (s *suite) runnerStatus(ctx context.Context, id string) (runnerStatus, error) {
	var out runnerStatus
	err := s.do(ctx, http.MethodGet, "/api/runner/"+id, nil, "", nil, http.StatusOK, &out)
	return out, err
}

func (s *suite) markVisited(ctx context.Context, id, visited string) error {
	return s.do(ctx, http.MethodPost, "/api/runner/browser/"+id+"/visit", url.Values{"url": {visited}}, "", nil, http.StatusNoContent, nil)
}

func (s *suite) cancel(ctx context.Context, id string) error {
	return s.do(ctx, http.MethodDelete, "/api/runner/"+id, nil, "", nil, http.StatusOK, nil)
}

type testInfo struct {
	Status string `json:"status"`
	Result string `json:"result"`
}

func (s *suite) info(ctx context.Context, id string) (testInfo, error) {
	var out testInfo
	err := s.do(ctx, http.MethodGet, "/api/info/"+id, nil, "", nil, http.StatusOK, &out)
	return out, err
}

func (s *suite) log(ctx context.Context, id string) ([]map[string]any, error) {
	var out []map[string]any
	err := s.do(ctx, http.MethodGet, "/api/log/"+id, nil, "", nil, http.StatusOK, &out)
	return out, err
}

func (s *suite) openPlaceholders(ctx context.Context, id string) ([]string, error) {
	var images []map[string]any
	if err := s.do(ctx, http.MethodGet, "/api/log/"+id+"/images", nil, "", nil, http.StatusOK, &images); err != nil {
		return nil, err
	}
	var open []string
	for _, image := range images {
		if placeholder, ok := image["upload"].(string); ok && placeholder != "" {
			open = append(open, placeholder)
		}
	}
	return open, nil
}

func (s *suite) fillPlaceholder(ctx context.Context, id, placeholder string, dataURI string) error {
	return s.do(ctx, http.MethodPost, "/api/log/"+id+"/images/"+url.PathEscape(placeholder), nil, "text/plain", []byte(dataURI), http.StatusOK, nil)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
