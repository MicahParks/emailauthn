package captcha

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/MicahParks/emailauthn/internal/postgres"
)

type Provider string

const (
	None      Provider = "none"
	Turnstile Provider = "turnstile"
	Recaptcha Provider = "recaptcha"
	Hcaptcha  Provider = "hcaptcha"
)

var endpoints = map[Provider]string{
	Turnstile: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
	Recaptcha: "https://www.google.com/recaptcha/api/siteverify",
	Hcaptcha:  "https://api.hcaptcha.com/siteverify",
}

func Valid(p Provider) bool {
	_, ok := endpoints[p]
	return ok || p == None
}

type Verifier struct {
	Client    *http.Client
	Endpoints map[Provider]string
}

func (v *Verifier) Verify(ctx context.Context, provider Provider, secret, token string, ip *netip.Addr) (bool, error) {
	postgres.AssertNoTransaction("verify a CAPTCHA token")
	if token == "" {
		return false, nil
	}
	endpoint, ok := v.Endpoints[provider]
	if !ok {
		endpoint, ok = endpoints[provider]
	}
	if !ok {
		return false, fmt.Errorf("CAPTCHA provider %q has no verification endpoint", provider)
	}
	form := url.Values{"secret": {secret}, "response": {token}}
	if ip != nil {
		form.Set("remoteip", ip.String())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, fmt.Errorf("build %s verification: %w", provider, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := v.Client.Do(req)
	if err != nil {
		return false, fmt.Errorf("reach %s: %w", provider, err)
	}
	defer resp.Body.Close()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, fmt.Errorf("decode %s verification: %w", provider, err)
	}
	return out.Success, nil
}
