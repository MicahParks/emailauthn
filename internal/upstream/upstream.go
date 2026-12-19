package upstream

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/MicahParks/keyfunc/v3"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/egress"
	"github.com/MicahParks/emailauthn/internal/secret"
)

type Kind string

const (
	KindGoogle    Kind = "google"
	KindApple     Kind = "apple"
	KindGitHub    Kind = "github"
	KindMicrosoft Kind = "microsoft"
	KindGitLab    Kind = "gitlab"
	KindDiscord   Kind = "discord"
	KindOIDC      Kind = "oidc"
)

const (
	stateSize    = 32
	verifierSize = 32
	nonceSize    = 24
	maxBody      = 1 << 20
	cacheFor     = time.Hour
	refetchAfter = time.Minute
)

type Settings struct {
	TeamID                string   `json:"team_id,omitempty"`
	KeyID                 string   `json:"key_id,omitempty"`
	Tenant                string   `json:"tenant,omitempty"`
	BaseURI               string   `json:"base_uri,omitempty"`
	Issuer                string   `json:"issuer,omitempty"`
	Scopes                []string `json:"scopes,omitempty"`
	TrustUnverifiedEmail  bool     `json:"trust_unverified_email,omitempty"`
	AuthorizationEndpoint string   `json:"authorization_endpoint,omitempty"`
}

func ParseSettings(raw []byte) (Settings, error) {
	var s Settings
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, fmt.Errorf("decode social provider settings: %w", err)
	}
	return s, nil
}

func (s Settings) JSON() []byte {
	b, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Errorf("encode social provider settings: %w", err))
	}
	return b
}

type Provider struct {
	Kind         Kind
	ClientID     string
	ClientSecret string
	Settings     Settings
}

func SecretDestination(p Provider) string {
	switch p.Kind {
	case KindOIDC:
		return p.Settings.Issuer
	case KindGitLab:
		return baseOf(p)
	}
	return ""
}

func CallbackURI(issuer, slug string) string {
	return issuer + "/social/" + slug + "/callback"
}

func Public(row sqlc.SocialProvider) (Provider, error) {
	settings, err := ParseSettings(row.Settings)
	if err != nil {
		return Provider{}, err
	}
	return Provider{Kind: Kind(row.Kind), ClientID: row.ClientID, Settings: settings}, nil
}

func Open(keys *secret.Keyring, row sqlc.SocialProvider) (Provider, error) {
	p, err := Public(row)
	if err != nil {
		return Provider{}, err
	}
	if len(row.SecretSealed) > 0 {
		plain, err := keys.Open(secret.PurposeSocialProviderSecret, row.SecretSealed)
		if err != nil {
			return Provider{}, fmt.Errorf("open the client secret of %s: %w", row.Slug, err)
		}
		p.ClientSecret = string(plain)
	}
	return p, nil
}

type Secrets struct {
	Verifier string `json:"verifier,omitempty"`
	Nonce    string `json:"nonce,omitempty"`
}

func ParseSecrets(raw []byte) (Secrets, error) {
	var p Secrets
	if err := json.Unmarshal(raw, &p); err != nil {
		return Secrets{}, fmt.Errorf("decode the upstream secrets: %w", err)
	}
	return p, nil
}

func (p Secrets) JSON() []byte {
	b, err := json.Marshal(p)
	if err != nil {
		panic(fmt.Errorf("encode the upstream secrets: %w", err))
	}
	return b
}

type Start struct {
	URL     string
	State   string
	Secrets Secrets
}

type Identity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Claims        map[string]any
}

type Outcome struct {
	ProviderID       uuid.UUID      `json:"provider_id"`
	Provider         string         `json:"provider"`
	Subject          string         `json:"subject,omitempty"`
	Email            string         `json:"email,omitempty"`
	EmailVerified    bool           `json:"email_verified,omitempty"`
	Error            string         `json:"error,omitempty"`
	ErrorDescription string         `json:"error_description,omitempty"`
	Claims           map[string]any `json:"claims,omitempty"`
}

func ParseOutcome(raw []byte) (Outcome, error) {
	var o Outcome
	if err := json.Unmarshal(raw, &o); err != nil {
		return Outcome{}, fmt.Errorf("decode the upstream outcome: %w", err)
	}
	return o, nil
}

func (o Outcome) JSON() []byte {
	b, err := json.Marshal(o)
	if err != nil {
		panic(fmt.Errorf("encode the upstream outcome: %w", err))
	}
	return b
}

type Error struct {
	Code        string
	Description string
}

func (e *Error) Error() string {
	if e.Description == "" {
		return "the provider answered " + e.Code
	}
	return fmt.Sprintf("the provider answered %s: %s", e.Code, e.Description)
}

var (
	errInvalid     = errors.New("the provider's answer is not valid")
	errUnavailable = errors.New("the provider could not be reached")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errInvalid, fmt.Sprintf(format, args...))
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %w", errUnavailable, err)
}

func ErrorCode(err error) string {
	if pe, ok := errors.AsType[*Error](err); ok {
		return pe.Code
	}
	if errors.Is(err, errUnavailable) {
		return "temporarily_unavailable"
	}
	return "invalid_response"
}

type authorization struct {
	endpoint string
	scopes   []string
	nonce    bool
	noPKCE   bool
	extra    url.Values
}

type kind interface {
	authorization(p Provider) (authorization, error)
	exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error)
}

func kindOf(k Kind) (kind, error) {
	switch k {
	case KindGoogle:
		return google{}, nil
	case KindApple:
		return apple{}, nil
	case KindGitHub:
		return github{}, nil
	case KindMicrosoft:
		return microsoft{}, nil
	case KindGitLab:
		return gitlab{}, nil
	case KindDiscord:
		return discord{}, nil
	case KindOIDC:
		return oidc{}, nil
	}
	return nil, fmt.Errorf("unknown social provider kind %q", k)
}

func Begin(p Provider, callback string) (Start, error) {
	k, err := kindOf(p.Kind)
	if err != nil {
		return Start{}, err
	}
	a, err := k.authorization(p)
	if err != nil {
		return Start{}, err
	}
	u, err := url.Parse(a.endpoint)
	if err != nil || u.Host == "" {
		return Start{}, fmt.Errorf("the authorization endpoint %q is not an absolute URL", a.endpoint)
	}
	st := Start{State: secret.Token(stateSize)}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", callback)
	q.Set("scope", strings.Join(a.scopes, " "))
	q.Set("state", st.State)
	if !a.noPKCE {
		st.Secrets.Verifier = secret.Token(verifierSize)
		q.Set("code_challenge", challenge(st.Secrets.Verifier))
		q.Set("code_challenge_method", "S256")
	}
	if a.nonce {
		st.Secrets.Nonce = secret.Token(nonceSize)
		q.Set("nonce", st.Secrets.Nonce)
	}
	for key, values := range a.extra {
		q[key] = values
	}
	u.RawQuery = q.Encode()
	st.URL = u.String()
	return st, nil
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type Options struct {
	Client              *http.Client
	AllowPrivateIssuers bool
	Now                 func() time.Time
}

type Service struct {
	fixed        *http.Client
	issuers      *http.Client
	allowPrivate bool
	now          func() time.Time

	mu        sync.Mutex
	discovery cache[discovery]
	keySets   cache[keyfunc.Keyfunc]
}

func New(o Options) *Service {
	s := &Service{
		fixed:        o.Client,
		issuers:      egress.NewClient(o.AllowPrivateIssuers, 15*time.Second),
		allowPrivate: o.AllowPrivateIssuers,
		now:          o.Now,
	}
	if s.fixed == nil {
		s.fixed = &http.Client{Timeout: 15 * time.Second}
	}
	if s.now == nil {
		s.now = time.Now
	}
	return s
}

func (s *Service) Exchange(ctx context.Context, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	k, err := kindOf(p.Kind)
	if err != nil {
		return Identity{}, err
	}
	if code == "" {
		return Identity{}, invalid("the callback carried no code")
	}
	id, err := k.exchange(ctx, s, p, callback, code, secrets)
	if err != nil {
		return Identity{}, err
	}
	if id.Subject == "" {
		return Identity{}, invalid("the identity has no subject")
	}
	id.Email = strings.TrimSpace(id.Email)
	if id.Email == "" {
		id.EmailVerified = false
	}
	return id, nil
}
