package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type clientAuth int

const (
	authPost clientAuth = iota
	authBasic
)

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	IDToken          string `json:"id_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type tokenRequest struct {
	client   *http.Client
	endpoint string
	auth     clientAuth
	clientID string
	secret   string
	callback string
	code     string
	verifier string
}

func (s *Service) token(ctx context.Context, r tokenRequest) (tokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", r.code)
	form.Set("redirect_uri", r.callback)
	if r.verifier != "" {
		form.Set("code_verifier", r.verifier)
	}
	if r.auth == authPost {
		form.Set("client_id", r.clientID)
		form.Set("client_secret", r.secret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("build the token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if r.auth == authBasic {
		req.SetBasicAuth(url.QueryEscape(r.clientID), url.QueryEscape(r.secret))
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return tokenResponse{}, unavailable(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return tokenResponse{}, unavailable(err)
	}
	var out tokenResponse
	if err := json.Unmarshal(body, &out); err != nil {
		if resp.StatusCode >= 500 {
			return tokenResponse{}, unavailable(fmt.Errorf("the token endpoint answered %d", resp.StatusCode))
		}
		return tokenResponse{}, invalid("the token endpoint answered %d with no JSON", resp.StatusCode)
	}
	if out.Error != "" {
		return tokenResponse{}, &Error{Code: out.Error, Description: out.ErrorDescription}
	}
	if resp.StatusCode != http.StatusOK {
		return tokenResponse{}, invalid("the token endpoint answered %d", resp.StatusCode)
	}
	return out, nil
}

func (s *Service) getJSON(ctx context.Context, client *http.Client, target, bearer string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("build the request to %s: %w", target, err)
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return s.do(client, req, out)
}

func (s *Service) do(client *http.Client, req *http.Request, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		return unavailable(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return unavailable(err)
	}
	switch {
	case resp.StatusCode >= 500:
		return unavailable(fmt.Errorf("%s answered %d", req.URL.Redacted(), resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return invalid("%s answered %d", req.URL.Redacted(), resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return invalid("%s answered with no JSON: %v", req.URL.Redacted(), err)
	}
	return nil
}
