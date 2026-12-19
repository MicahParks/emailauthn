package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type api struct {
	base    string
	origin  string
	http    *http.Client
	mu      sync.Mutex
	cookies map[string]string
	saved   func(map[string]string) error
}

type rpcError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []struct {
		Debug struct {
			Reason string `json:"reason"`
		} `json:"debug"`
	} `json:"details"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("%d %s: %s (%s)", e.Status, e.Code, e.Message, e.reason())
}

func (e *rpcError) reason() string {
	if len(e.Details) == 0 {
		return ""
	}
	return e.Details[0].Debug.Reason
}

func newAPI(base, origin string, cookies map[string]string, saved func(map[string]string) error) *api {
	if cookies == nil {
		cookies = map[string]string{}
	}
	return &api{
		base:    strings.TrimSuffix(base, "/"),
		origin:  origin,
		http:    &http.Client{Timeout: 30 * time.Second},
		cookies: cookies,
		saved:   saved,
	}
}

func (a *api) dashboard(ctx context.Context, method string, request, response any) error {
	return a.withCookies(ctx, "emailauthn.dashboard.v1."+method, request, response)
}

func (a *api) admin(ctx context.Context, method string, request, response any) error {
	return a.withCookies(ctx, "emailauthn.admin.v1."+method, request, response)
}

func (a *api) withCookies(ctx context.Context, procedure string, request, response any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	var cookies []string
	for name, value := range a.cookies {
		cookies = append(cookies, name+"="+value)
	}
	headers := map[string]string{"Origin": a.origin}
	if len(cookies) > 0 {
		headers["Cookie"] = strings.Join(cookies, "; ")
	}
	resp, err := a.call(ctx, procedure, headers, request, response)
	if resp == nil || len(resp.Cookies()) == 0 {
		return err
	}
	for _, cookie := range resp.Cookies() {
		if cookie.MaxAge < 0 || cookie.Value == "" {
			delete(a.cookies, cookie.Name)
			continue
		}
		a.cookies[cookie.Name] = cookie.Value
	}
	if saveErr := a.saved(a.cookies); saveErr != nil && err == nil {
		err = saveErr
	}
	return err
}

func (a *api) product(ctx context.Context, key, method string, request, response any) error {
	_, err := a.call(ctx, "emailauthn.v1."+method, map[string]string{"Authorization": "Bearer " + key}, request, response)
	return err
}

func (a *api) call(ctx context.Context, procedure string, headers map[string]string, request, response any) (*http.Response, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/"+procedure, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", procedure, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp, fmt.Errorf("%s: %w", procedure, err)
	}
	if resp.StatusCode != http.StatusOK {
		failure := &rpcError{Status: resp.StatusCode}
		if json.Unmarshal(raw, failure) != nil {
			failure.Message = strings.TrimSpace(string(raw))
		}
		return resp, fmt.Errorf("%s: %w", procedure, failure)
	}
	if response == nil {
		return resp, nil
	}
	if err := json.Unmarshal(raw, response); err != nil {
		return resp, fmt.Errorf("%s: decode the response: %w", procedure, err)
	}
	return resp, nil
}
