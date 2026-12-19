package oauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/MicahParks/emailauthn/internal/egress"
	"github.com/MicahParks/emailauthn/internal/redirect"
)

const (
	fetchTimeout     = 5 * time.Second
	maxDocumentBytes = 16 << 10
	maxClientName    = 100
	maxRedirectURIs  = 50
	defaultClientTTL = 5 * time.Minute
	maxClientTTL     = 24 * time.Hour
	maxCachedClients = 1024
)

const (
	AuthNone          = "none"
	AuthPrivateKeyJWT = "private_key_jwt"
)

type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	AuthMethod   string
	JWKS         json.RawMessage
	JWKSURI      string
}

type ClientError struct {
	Message string
	Cause   error
}

func (e *ClientError) Error() string {
	return e.Message
}

func (e *ClientError) Unwrap() error {
	return e.Cause
}

func refuse(format string, args ...any) *ClientError {
	return &ClientError{Message: fmt.Sprintf(format, args...)}
}

type cachedClient struct {
	client  Client
	expires time.Time
}

type cachedKeys struct {
	keys    keySet
	fetched time.Time
	expires time.Time
}

type Clients struct {
	HTTP *http.Client
	Now  func() time.Time

	mu      sync.Mutex
	cache   map[string]cachedClient
	keySets map[string]cachedKeys
}

func MetadataClient(allowPrivate bool) *http.Client {
	return egress.NewClient(allowPrivate, fetchTimeout)
}

func NewClients(httpClient *http.Client, now func() time.Time) *Clients {
	return &Clients{HTTP: httpClient, Now: now, cache: map[string]cachedClient{}, keySets: map[string]cachedKeys{}}
}

func (c Client) Allows(redirectURI string) bool {
	return slices.ContainsFunc(c.RedirectURIs, func(listed string) bool {
		return listed == redirectURI || sameLoopback(listed, redirectURI)
	})
}

func sameLoopback(listed, requested string) bool {
	a, errA := url.Parse(listed)
	b, errB := url.Parse(requested)
	if errA != nil || errB != nil || a.Scheme != "http" || b.Scheme != "http" || !redirect.IsLoopback(a.Hostname()) {
		return false
	}
	return a.Hostname() == b.Hostname() && a.EscapedPath() == b.EscapedPath() && a.RawQuery == b.RawQuery && b.User == nil && b.Fragment == ""
}

func validateClientID(id string) error {
	u, err := url.Parse(id)
	if err != nil || len(id) > maxParamLength || u.Scheme != "https" || u.Host == "" {
		return refuse("client_id must be the https URL of the client's metadata document")
	}
	if u.Path == "" || u.User != nil || u.Fragment != "" || strings.Contains(id, "#") {
		return refuse("client_id must be a URL with a path and without credentials or a fragment")
	}
	for segment := range strings.SplitSeq(u.EscapedPath(), "/") {
		if segment == "." || segment == ".." {
			return refuse("client_id must not contain dot segments")
		}
	}
	return nil
}

func (c *Clients) Get(ctx context.Context, id string) (Client, error) {
	if err := validateClientID(id); err != nil {
		return Client{}, err
	}
	now := c.Now()
	c.mu.Lock()
	cached, ok := c.cache[id]
	c.mu.Unlock()
	if ok && cached.expires.After(now) {
		return cached.client, nil
	}
	client, ttl, err := c.fetch(ctx, id)
	if err != nil {
		return Client{}, err
	}
	if ttl > 0 {
		c.mu.Lock()
		store(c.cache, id, cachedClient{client: client, expires: now.Add(ttl)}, now, func(e cachedClient) time.Time { return e.expires })
		c.mu.Unlock()
	}
	return client, nil
}

func store[V any](cache map[string]V, key string, value V, now time.Time, expires func(V) time.Time) {
	if len(cache) >= maxCachedClients {
		for k, entry := range cache {
			if !expires(entry).After(now) {
				delete(cache, k)
			}
		}
		if len(cache) >= maxCachedClients {
			clear(cache)
		}
	}
	cache[key] = value
}

func (c *Clients) getJSON(ctx context.Context, what, uri string, limit int) ([]byte, time.Duration, error) {
	unreachable := func(cause error) error {
		return &ClientError{Message: "the client's " + what + " at " + uri + " could not be fetched", Cause: cause}
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nil, 0, unreachable(err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "emailauthn-oauth/1")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, unreachable(fmt.Errorf("status %d; a redirect is not followed", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return nil, 0, unreachable(err)
	}
	if len(body) > limit {
		return nil, 0, refuse("the client's %s is larger than %d bytes", what, limit)
	}
	return body, cacheLifetime(resp.Header.Get("Cache-Control")), nil
}

func (c *Clients) fetch(ctx context.Context, id string) (Client, time.Duration, error) {
	body, ttl, err := c.getJSON(ctx, "metadata document", id, maxDocumentBytes)
	if err != nil {
		return Client{}, 0, err
	}
	var document struct {
		ClientID                string          `json:"client_id"`
		ClientName              string          `json:"client_name"`
		RedirectURIs            []string        `json:"redirect_uris"`
		TokenEndpointAuthMethod string          `json:"token_endpoint_auth_method"`
		JWKS                    json.RawMessage `json:"jwks"`
		JWKSURI                 string          `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return Client{}, 0, &ClientError{Message: "the client's metadata document is not valid JSON", Cause: err}
	}
	name := clientName(document.ClientName)
	switch {
	case document.ClientID != id:
		return Client{}, 0, refuse("the client's metadata document names a different client_id than its own URL")
	case name == "":
		return Client{}, 0, refuse("the client's metadata document has no client_name")
	case len(document.RedirectURIs) == 0 || len(document.RedirectURIs) > maxRedirectURIs:
		return Client{}, 0, refuse("the client's metadata document must list 1 to %d redirect_uris", maxRedirectURIs)
	}
	client := Client{ID: id, Name: name, RedirectURIs: document.RedirectURIs, AuthMethod: AuthNone}
	switch document.TokenEndpointAuthMethod {
	case "", AuthNone:
	case AuthPrivateKeyJWT:
		hasJWKS := len(document.JWKS) > 0 && string(document.JWKS) != "null"
		switch {
		case hasJWKS == (document.JWKSURI != ""):
			return Client{}, 0, refuse("a private_key_jwt client's metadata document names exactly one of jwks and jwks_uri")
		case document.JWKSURI != "" && !isHTTPS(document.JWKSURI):
			return Client{}, 0, refuse("jwks_uri must be an https URL")
		}
		if hasJWKS {
			if _, err := parseKeySet(document.JWKS); err != nil {
				return Client{}, 0, &ClientError{Message: "the client's jwks is not a usable JSON Web Key Set", Cause: err}
			}
		}
		client.AuthMethod, client.JWKS, client.JWKSURI = AuthPrivateKeyJWT, document.JWKS, document.JWKSURI
	default:
		return Client{}, 0, refuse("token_endpoint_auth_method must be none or private_key_jwt, not %s", document.TokenEndpointAuthMethod)
	}
	return client, ttl, nil
}

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && len(raw) <= maxParamLength
}

func clientName(raw string) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw))
	if runes := []rune(name); len(runes) > maxClientName {
		name = string(runes[:maxClientName])
	}
	return name
}

func cacheLifetime(header string) time.Duration {
	ttl := defaultClientTTL
	for directive := range strings.SplitSeq(header, ",") {
		directive = strings.ToLower(strings.TrimSpace(directive))
		if directive == "no-store" || directive == "no-cache" {
			return 0
		}
		if value, ok := strings.CutPrefix(directive, "max-age="); ok {
			if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
				ttl = time.Duration(seconds) * time.Second
			}
		}
	}
	return min(ttl, maxClientTTL)
}
