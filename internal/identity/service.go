package identity

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	refreshGrace = 10 * time.Second
	keyCacheTTL  = 30 * time.Second

	PasswordFloor = time.Second
)

type Options struct {
	Logger       *slog.Logger
	DB           *postgres.DB
	Keys         *secret.Keyring
	Guard        *abuse.Guard
	Renderer     *emailtmpl.Renderer
	HTTPClient   *http.Client
	SystemSender mail.Sender
	Local        bool
	APIURL       string
	Now          func() time.Time

	PasswordFloor time.Duration
}

type Service struct {
	l            *slog.Logger
	db           *postgres.DB
	keys         *secret.Keyring
	guard        *abuse.Guard
	renderer     *emailtmpl.Renderer
	client       *http.Client
	systemSender mail.Sender
	local        bool
	apiURL       string
	now          func() time.Time
	floor        time.Duration
	sends        *sendQueue

	keyMu    sync.Mutex
	keyCache map[[16]byte]cachedKeys

	senderMu    sync.Mutex
	senderCache map[[16]byte]cachedSender
}

func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Service{
		l:            o.Logger,
		db:           o.DB,
		keys:         o.Keys,
		guard:        o.Guard,
		renderer:     o.Renderer,
		client:       o.HTTPClient,
		systemSender: o.SystemSender,
		local:        o.Local,
		apiURL:       o.APIURL,
		now:          o.Now,
		floor:        o.PasswordFloor,
		sends:        newSendQueue(),
		keyCache:     map[[16]byte]cachedKeys{},
		senderCache:  map[[16]byte]cachedSender{},
	}
}

func (s *Service) Now() time.Time {
	return s.now()
}

func (s *Service) DB() *postgres.DB {
	return s.db
}

func (s *Service) Keys() *secret.Keyring {
	return s.keys
}

func (s *Service) Logger() *slog.Logger {
	return s.l
}

func (s *Service) AwaitPasswordFloor(ctx context.Context, began time.Time) {
	postgres.AssertNoTransaction("wait out the failed-password floor")
	wait := s.floor - time.Since(began)
	if wait <= 0 {
		return
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (s *Service) ResolveLocale(tag string) string {
	return s.renderer.ResolveLocale(tag)
}

func (s *Service) CheckCaptcha(ctx context.Context, c Caller, rules sqlc.AbuseRule, captchaToken string) error {
	return s.guard.CheckCaptcha(ctx, rules, c.Origin.IP, captchaToken)
}

func (s *Service) CheckDomain(rules sqlc.AbuseRule, email string) error {
	return s.guard.CheckDomain(rules, email)
}

func (s *Service) CountChallenge(ctx context.Context, q *sqlc.Queries, c Caller, rules sqlc.AbuseRule, email string) error {
	return s.guard.CountChallenge(ctx, q, rules, c.Origin.IP, email, s.now())
}
