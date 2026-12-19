package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	ProviderPurpose = secret.PurposeEmailProvider
	PurposeSignIn   = "sign_in"
)

type cachedSender struct {
	sender  mail.Sender
	kind    mail.Kind
	updated time.Time
}

func (s *Service) SealProvider(cfg mail.Config) ([]byte, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode email provider: %w", err)
	}
	return s.keys.Seal(ProviderPurpose, raw)
}

func (s *Service) OpenProvider(sealed []byte) (mail.Config, error) {
	raw, err := s.keys.Open(ProviderPurpose, sealed)
	if err != nil {
		return mail.Config{}, err
	}
	var cfg mail.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return mail.Config{}, fmt.Errorf("decode email provider: %w", err)
	}
	return cfg, nil
}

func (s *Service) sender(ctx context.Context, q *sqlc.Queries, project sqlc.Project) (mail.Sender, mail.Kind, error) {
	if s.local {
		return nil, "", nil
	}
	if project.System {
		return s.systemSender, "", nil
	}
	row, err := q.GetEmailProvider(ctx, project.ID)
	if postgres.IsNotFound(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("load email provider: %w", err)
	}
	s.senderMu.Lock()
	cached, ok := s.senderCache[project.ID]
	s.senderMu.Unlock()
	if ok && cached.updated.Equal(row.UpdatedAt) {
		return cached.sender, cached.kind, nil
	}
	cfg, err := s.OpenProvider(row.ConfigEncrypted)
	if err != nil {
		return nil, "", err
	}
	sender, err := mail.New(ctx, cfg, s.client)
	if err != nil {
		return nil, "", fmt.Errorf("build %s sender: %w", cfg.Kind, err)
	}
	s.senderMu.Lock()
	s.senderCache[project.ID] = cachedSender{sender: sender, kind: cfg.Kind, updated: row.UpdatedAt}
	s.senderMu.Unlock()
	return sender, cfg.Kind, nil
}

func (s *Service) LogoURL(projectID uuid.UUID, variant string, version uuid.UUID) string {
	return fmt.Sprintf("%s/assets/logo/%s/%s?v=%s", s.apiURL, projectID, variant, version)
}

func (s *Service) Branding(ctx context.Context, projectID uuid.UUID) (emailtmpl.Branding, sqlc.Branding, error) {
	return s.branding(ctx, s.db.Queries, projectID)
}

func (s *Service) branding(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID) (emailtmpl.Branding, sqlc.Branding, error) {
	row, err := q.GetBranding(ctx, projectID)
	if err != nil {
		return emailtmpl.Branding{}, sqlc.Branding{}, fmt.Errorf("load branding: %w", err)
	}
	out := emailtmpl.Branding{
		ProductName: row.ProductName,
		BrandColor:  row.BrandColor,
		LogoLinkURL: row.LogoLinkUri,
		FooterText:  row.FooterText,
	}
	for _, variant := range []string{"light", "dark"} {
		logo, err := q.GetLogo(ctx, sqlc.GetLogoParams{ProjectID: projectID, Variant: variant})
		if postgres.IsNotFound(err) {
			continue
		}
		if err != nil {
			return emailtmpl.Branding{}, sqlc.Branding{}, fmt.Errorf("load %s logo: %w", variant, err)
		}
		url := s.LogoURL(projectID, variant, logo.Version)
		if variant == "light" {
			out.Logo = emailtmpl.Logo{URL: url, Width: int(logo.Width), Height: int(logo.Height)}
		} else {
			out.LogoDarkURL = url
		}
	}
	if out.Logo.URL == "" && out.LogoDarkURL != "" {
		dark, err := q.GetLogo(ctx, sqlc.GetLogoParams{ProjectID: projectID, Variant: "dark"})
		if err != nil {
			return emailtmpl.Branding{}, sqlc.Branding{}, fmt.Errorf("load dark logo: %w", err)
		}
		out.Logo = emailtmpl.Logo{URL: out.LogoDarkURL, Width: int(dark.Width), Height: int(dark.Height)}
	}
	return out, row, nil
}

func (s *Service) Copy(ctx context.Context, projectID uuid.UUID, locale, purpose string) (emailtmpl.Copy, error) {
	return s.templateCopy(ctx, s.db.Queries, projectID, locale, purpose)
}

func (s *Service) templateCopy(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, locale, purpose string) (emailtmpl.Copy, error) {
	locale = s.renderer.ResolveLocale(locale)
	if !slices.Contains(emailtmpl.Purposes, purpose) {
		purpose = PurposeSignIn
	}
	defaults := s.renderer.DefaultCopy(locale, purpose)
	row, err := q.GetTemplateCopy(ctx, sqlc.GetTemplateCopyParams{ProjectID: projectID, Locale: locale, Purpose: purpose})
	if postgres.IsNotFound(err) {
		return defaults, nil
	}
	if err != nil {
		return emailtmpl.Copy{}, fmt.Errorf("load template copy: %w", err)
	}
	var stored emailtmpl.Copy
	if err := json.Unmarshal(row.Strings, &stored); err != nil {
		return emailtmpl.Copy{}, fmt.Errorf("decode template copy: %w", err)
	}
	return stored.Merge(defaults), nil
}

type ChallengeEmail struct {
	Challenge sqlc.Challenge
	User      *sqlc.EndUser
	Code      string
	Link      string
}

type Outbound struct {
	message sqlc.EmailMessage
	sender  mail.Sender
	mail    mail.Message
	user    *sqlc.EndUser
	caller  *Caller
	code    string
	link    string
}

func (s *Service) QueueChallengeEmail(ctx context.Context, q *sqlc.Queries, c Caller, e ChallengeEmail) (*Outbound, error) {
	project := c.Project
	branding, _, err := s.branding(ctx, q, project.ID)
	if err != nil {
		return nil, err
	}
	templateCopy, err := s.templateCopy(ctx, q, project.ID, e.Challenge.Locale, e.Challenge.Purpose)
	if err != nil {
		return nil, err
	}
	rendered, err := s.renderer.Render(emailtmpl.Message{
		Preset:   emailtmpl.Preset(e.Challenge.Preset),
		Locale:   e.Challenge.Locale,
		Copy:     templateCopy,
		Branding: branding,
		Code:     e.Code,
		Link:     e.Link,
		Minutes:  int(project.ChallengeLifetime.Minutes()),
	})
	if err != nil {
		return nil, err
	}
	params := sqlc.CreateEmailMessageParams{
		ID:          uuid.NewV7(),
		ProjectID:   project.ID,
		ChallengeID: &e.Challenge.ID,
		ToAddress:   e.Challenge.Email,
		Purpose:     e.Challenge.Purpose,
		Preset:      e.Challenge.Preset,
		Locale:      e.Challenge.Locale,
	}
	if e.User != nil {
		params.EndUserID = &e.User.ID
	}
	return s.queue(ctx, q, project, params, rendered, e.Code, e.Link, e.User, &c)
}

func (s *Service) queue(ctx context.Context, q *sqlc.Queries, project sqlc.Project, params sqlc.CreateEmailMessageParams, rendered emailtmpl.Rendered, code, link string, user *sqlc.EndUser, c *Caller) (*Outbound, error) {
	sender, kind, err := s.sender(ctx, q, project)
	if err != nil {
		return nil, err
	}
	params.Subject = withoutCode(rendered.Subject, code)
	params.Status = "pending"
	if sender == nil {
		params.Status = "captured"
		params.Html = &rendered.HTML
		params.TextBody = &rendered.Text
		if code != "" {
			params.Code = &code
		}
		if link != "" {
			params.Link = &link
		}
	} else {
		params.ProviderKind = string(kind)
	}
	message, err := q.CreateEmailMessage(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("record email message: %w", err)
	}
	if sender == nil && c != nil {
		if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT,
			User:   user,
			Email:  message.ToAddress,
			Target: messageTarget(message),
			Detail: map[string]any{"status": "captured"},
		})); err != nil {
			return nil, err
		}
	}
	return &Outbound{
		message: message,
		sender:  sender,
		user:    user,
		caller:  c,
		code:    code,
		link:    link,
		mail: mail.Message{
			ID:      message.ID.String(),
			To:      message.ToAddress,
			Subject: rendered.Subject,
			HTML:    rendered.HTML,
			Text:    rendered.Text,
		},
	}, nil
}

func withoutCode(subject, code string) string {
	if code == "" {
		return subject
	}
	return strings.ReplaceAll(subject, code, strings.Repeat("•", utf8.RuneCountInString(code)))
}

func messageTarget(m sqlc.EmailMessage) securitylog.Target {
	return securitylog.Target{Type: "email_message", ID: &m.ID, Label: m.ToAddress, Resource: resource.Format(resource.EmailMessage, m.ProjectID, m.ID)}
}

func (s *Service) deliver(ctx context.Context, o *Outbound) (sendErr, err error) {
	if o == nil {
		return nil, nil
	}
	if o.sender == nil {
		if s.local {
			s.l.InfoContext(ctx, "local mode: email logged, not sent",
				"to", o.mail.To,
				"subject", o.mail.Subject,
				"code", o.code,
				"link", o.link,
				"text", o.mail.Text,
			)
		}
		return nil, nil
	}
	settled := sqlc.SettleEmailMessageParams{ID: o.message.ID, Status: "sent"}
	settled.ProviderMessageID, sendErr = o.sender.Send(ctx, o.mail)
	eventType := emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT
	if sendErr != nil {
		settled.Status, settled.StatusDetail = "failed", securitylog.DetailText(sendErr.Error())
		eventType = emailauthnv1.EventType_EVENT_TYPE_EMAIL_FAILED
	}
	settling := context.WithoutCancel(ctx)
	err = s.db.Tx(settling, func(q *sqlc.Queries) error {
		if err := q.SettleEmailMessage(settling, settled); err != nil {
			return fmt.Errorf("settle email message: %w", err)
		}
		if o.caller == nil {
			return nil
		}
		return securitylog.Write(settling, q, o.caller.Event(securitylog.Event{
			Type:    eventType,
			Failure: sendErr != nil,
			User:    o.user,
			Email:   o.message.ToAddress,
			Target:  messageTarget(o.message),
			Detail:  map[string]any{"status": settled.Status, "detail": settled.StatusDetail},
		}))
	})
	return sendErr, err
}

// SendNotices queues each notice on a context that outlives the request: no provider delays the change a
// notice reports, or fails it.
func (s *Service) SendNotices(ctx context.Context, notices ...*Outbound) {
	for _, o := range notices {
		switch {
		case o == nil:
		case o.sender == nil:
			s.sendQueued(ctx, o)
		default:
			waiting, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
			if err := s.sends.add(waiting, func() { s.sendQueued(ctx, o) }); err != nil {
				s.l.ErrorContext(ctx, "queue a security notice",
					"project", o.message.ProjectID,
					"email_message", o.message.ID,
					"error", err,
				)
			}
			cancel()
		}
	}
}

func (s *Service) Send(ctx context.Context, c Caller, o *Outbound) error {
	if o != nil && o.sender != nil && !c.Trusted {
		if err := s.sends.add(ctx, func() { s.sendQueued(ctx, o) }); err != nil {
			return fmt.Errorf("queue an email: %w", err)
		}
		return nil
	}
	sendErr, err := s.deliver(ctx, o)
	if err != nil || sendErr == nil {
		return err
	}
	s.l.WarnContext(ctx, "email provider refused an email",
		"project", c.Project.ID,
		"error", sendErr,
	)
	message := "the email provider could not be reached"
	var refused *mail.SendError
	if errors.As(sendErr, &refused) {
		message = refused.Error()
	}
	return apierr.New(connect.CodeUnavailable, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SEND_FAILED, "%s", message)
}

func (s *Service) sendQueued(ctx context.Context, o *Outbound) {
	sending, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	sendErr, err := s.deliver(sending, o)
	if err != nil {
		s.l.ErrorContext(sending, "settle a queued email",
			"project", o.message.ProjectID,
			"email_message", o.message.ID,
			"error", err,
		)
		return
	}
	if sendErr != nil {
		s.l.WarnContext(sending, "email provider refused an email",
			"project", o.message.ProjectID,
			"email_message", o.message.ID,
			"error", sendErr,
		)
	}
}

func (s *Service) DrainEmail(ctx context.Context) int {
	return s.sends.drain(ctx)
}

type Email struct {
	To       string
	Purpose  string
	Preset   string
	Locale   string
	Code     string
	Link     string
	Rendered emailtmpl.Rendered
}

func (s *Service) SendEmail(ctx context.Context, project sqlc.Project, e Email) error {
	params := sqlc.CreateEmailMessageParams{
		ID:        uuid.NewV7(),
		ProjectID: project.ID,
		ToAddress: e.To,
		Purpose:   e.Purpose,
		Preset:    e.Preset,
		Locale:    s.renderer.ResolveLocale(e.Locale),
	}
	var o *Outbound
	if err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		o, err = s.queue(ctx, q, project, params, e.Rendered, e.Code, e.Link, nil, nil)
		return err
	}); err != nil {
		return err
	}
	sendErr, err := s.deliver(ctx, o)
	if err != nil {
		return err
	}
	return sendErr
}
