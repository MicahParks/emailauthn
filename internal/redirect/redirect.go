package redirect

import (
	"fmt"
	"net/url"
	"strings"
)

const MaxLength = 2000

func IsLoopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "[::1]" || host == "::1" || strings.HasSuffix(host, ".localhost")
}

func Validate(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || len(raw) > MaxLength {
		return fmt.Errorf("%q is not an absolute URI", raw)
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return fmt.Errorf("%q has a fragment; a redirect URI cannot", raw)
	}
	if u.User != nil {
		return fmt.Errorf("%q carries credentials; a redirect URI cannot", raw)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !IsLoopback(u.Hostname())) {
		return fmt.Errorf("%q must use https; http is accepted for localhost only", raw)
	}
	return nil
}

func WithQuery(target string, add url.Values) (string, error) {
	u, err := url.Parse(target)
	if err != nil {
		return "", fmt.Errorf("parse redirect URI: %w", err)
	}
	q := u.Query()
	for key, values := range add {
		if values[0] != "" {
			q.Set(key, values[0])
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
