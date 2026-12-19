package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/branding"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const webhookTokenBytes = 24

var sendFaultCodes = map[mail.Fault]connect.Code{
	mail.Refused:     connect.CodeFailedPrecondition,
	mail.Throttled:   connect.CodeResourceExhausted,
	mail.Unavailable: connect.CodeUnavailable,
}

type EmailProviderServer struct {
	adminv1connect.UnimplementedEmailProviderServiceHandler
	Deps *Deps
}

var _ adminv1connect.EmailProviderServiceHandler = (*EmailProviderServer)(nil)

func (s *EmailProviderServer) wire(scope Scope, row sqlc.EmailProvider, cfg mail.Config) *adminv1.EmailProvider {
	uri := ""
	if rank(scope.Role) >= rank(Admin) {
		uri = s.Deps.Config.APIURL() + "/webhooks/email/" + row.WebhookToken
	}
	return wire.AdminEmailProvider(row, cfg, uri)
}

func noProvider() error {
	return apierr.NewWithMetadata(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND,
		map[string]string{"etag": wire.AbsentEtag}, "this project has no email provider yet")
}

func (s *EmailProviderServer) open(row sqlc.EmailProvider) (mail.Config, error) {
	cfg, err := s.Deps.Identities.OpenProvider(row.ConfigEncrypted)
	if errors.Is(err, secret.ErrUnknownKey) {
		return mail.Config{}, apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_PROVIDER_NOT_CONFIGURED,
			map[string]string{"etag": wire.Etag(row.UpdatedAt)}, "this provider's credentials were sealed with an encryption key this instance no longer holds; enter them again")
	}
	return cfg, err
}

func (s *EmailProviderServer) load(ctx context.Context, projectID resource.ID) (sqlc.EmailProvider, mail.Config, error) {
	row, err := s.Deps.DB.GetEmailProvider(ctx, projectID.UUID)
	if postgres.IsNotFound(err) {
		return sqlc.EmailProvider{}, mail.Config{}, noProvider()
	}
	if err != nil {
		return sqlc.EmailProvider{}, mail.Config{}, fmt.Errorf("load email provider: %w", err)
	}
	cfg, err := s.open(row)
	if err != nil {
		return sqlc.EmailProvider{}, mail.Config{}, err
	}
	return row, cfg, nil
}

func (s *EmailProviderServer) GetEmailProvider(ctx context.Context, req *adminv1.GetEmailProviderRequest) (*adminv1.GetEmailProviderResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.EmailProvider, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	row, cfg, err := s.load(ctx, ids[0])
	if err != nil {
		return nil, err
	}
	return adminv1.GetEmailProviderResponse_builder{EmailProvider: s.wire(scope, row, cfg)}.Build(), nil
}

func inputConfig(in *adminv1.EmailProvider) mail.Config {
	cfg := mail.Config{
		FromAddress: strings.TrimSpace(in.GetFromAddress()),
		FromName:    strings.TrimSpace(in.GetFromName()),
		ReplyTo:     strings.TrimSpace(in.GetReplyTo()),
	}
	switch {
	case in.HasResend():
		cfg.Kind = mail.Resend
		cfg.Resend = mail.ResendConfig{APIKey: in.GetResend().GetApiKey(), WebhookSecret: in.GetResend().GetWebhookSecret()}
	case in.HasSes():
		cfg.Kind = mail.SES
		cfg.SES = mail.SESConfig{
			Region:           strings.TrimSpace(in.GetSes().GetRegion()),
			AccessKeyID:      strings.TrimSpace(in.GetSes().GetAccessKeyId()),
			SecretAccessKey:  in.GetSes().GetSecretAccessKey(),
			ConfigurationSet: strings.TrimSpace(in.GetSes().GetConfigurationSet()),
			SNSTopicARN:      strings.TrimSpace(in.GetSes().GetSnsTopicArn()),
		}
	case in.HasMailgun():
		cfg.Kind = mail.Mailgun
		cfg.Mailgun = mail.MailgunConfig{
			APIKey:            in.GetMailgun().GetApiKey(),
			Domain:            strings.TrimSpace(in.GetMailgun().GetDomain()),
			Region:            wire.EnumText(in.GetMailgun().GetRegion()),
			WebhookSigningKey: in.GetMailgun().GetWebhookSigningKey(),
		}
	case in.HasSendgrid():
		cfg.Kind = mail.SendGrid
		cfg.SendGrid = mail.SendGridConfig{APIKey: in.GetSendgrid().GetApiKey(), WebhookPublicKey: in.GetSendgrid().GetWebhookPublicKey()}
	case in.HasPostmark():
		cfg.Kind = mail.Postmark
		cfg.Postmark = mail.PostmarkConfig{
			ServerToken:     in.GetPostmark().GetServerToken(),
			MessageStream:   strings.TrimSpace(in.GetPostmark().GetMessageStream()),
			WebhookUsername: in.GetPostmark().GetWebhookUsername(),
			WebhookPassword: in.GetPostmark().GetWebhookPassword(),
		}
	case in.HasSmtp():
		cfg.Kind = mail.SMTP
		cfg.SMTP = mail.SMTPConfig{
			Host:     strings.TrimSpace(in.GetSmtp().GetHost()),
			Port:     int(in.GetSmtp().GetPort()),
			Username: in.GetSmtp().GetUsername(),
			Password: in.GetSmtp().GetPassword(),
			Security: wire.EnumText(in.GetSmtp().GetSecurity()),
		}
	}
	return cfg
}

func smtpPasswordRequired() error {
	return apierr.InvalidArgument("smtp.password is required when smtp.host, smtp.port, or smtp.security changes: " +
		"a stored password is never sent to a server it was not entered for")
}

func smtpPasswordMoves(cfg, stored mail.Config) bool {
	security := func(c mail.Config) string { return cmp.Or(c.SMTP.Security, mail.SMTPStartTLS) }
	return cfg.Kind == mail.SMTP && stored.Kind == mail.SMTP && stored.SMTP.Password != "" && cfg.SMTP.Username != "" &&
		(!strings.EqualFold(cfg.SMTP.Host, stored.SMTP.Host) || cfg.SMTP.Port != stored.SMTP.Port || security(cfg) != security(stored))
}

func keepSecrets(cfg *mail.Config, stored mail.Config) error {
	if cfg.SMTP.Password == "" && smtpPasswordMoves(*cfg, stored) {
		return smtpPasswordRequired()
	}
	keep := func(incoming *string, stored string) {
		if *incoming == "" {
			*incoming = stored
		}
	}
	switch cfg.Kind {
	case mail.Resend:
		keep(&cfg.Resend.APIKey, stored.Resend.APIKey)
		keep(&cfg.Resend.WebhookSecret, stored.Resend.WebhookSecret)
	case mail.SES:
		keep(&cfg.SES.SecretAccessKey, stored.SES.SecretAccessKey)
	case mail.Mailgun:
		keep(&cfg.Mailgun.APIKey, stored.Mailgun.APIKey)
		keep(&cfg.Mailgun.WebhookSigningKey, stored.Mailgun.WebhookSigningKey)
	case mail.SendGrid:
		keep(&cfg.SendGrid.APIKey, stored.SendGrid.APIKey)
		keep(&cfg.SendGrid.WebhookPublicKey, stored.SendGrid.WebhookPublicKey)
	case mail.Postmark:
		keep(&cfg.Postmark.ServerToken, stored.Postmark.ServerToken)
		keep(&cfg.Postmark.WebhookPassword, stored.Postmark.WebhookPassword)
	case mail.SMTP:
		keep(&cfg.SMTP.Password, stored.SMTP.Password)
	}
	return nil
}

var providerFieldPaths = map[string]func(cfg *mail.Config, in mail.Config){
	"from_address":                func(c *mail.Config, in mail.Config) { c.FromAddress = in.FromAddress },
	"from_name":                   func(c *mail.Config, in mail.Config) { c.FromName = in.FromName },
	"reply_to":                    func(c *mail.Config, in mail.Config) { c.ReplyTo = in.ReplyTo },
	"resend.api_key":              func(c *mail.Config, in mail.Config) { c.Resend.APIKey = in.Resend.APIKey },
	"resend.webhook_secret":       func(c *mail.Config, in mail.Config) { c.Resend.WebhookSecret = in.Resend.WebhookSecret },
	"ses.region":                  func(c *mail.Config, in mail.Config) { c.SES.Region = in.SES.Region },
	"ses.access_key_id":           func(c *mail.Config, in mail.Config) { c.SES.AccessKeyID = in.SES.AccessKeyID },
	"ses.secret_access_key":       func(c *mail.Config, in mail.Config) { c.SES.SecretAccessKey = in.SES.SecretAccessKey },
	"ses.configuration_set":       func(c *mail.Config, in mail.Config) { c.SES.ConfigurationSet = in.SES.ConfigurationSet },
	"ses.sns_topic_arn":           func(c *mail.Config, in mail.Config) { c.SES.SNSTopicARN = in.SES.SNSTopicARN },
	"mailgun.api_key":             func(c *mail.Config, in mail.Config) { c.Mailgun.APIKey = in.Mailgun.APIKey },
	"mailgun.domain":              func(c *mail.Config, in mail.Config) { c.Mailgun.Domain = in.Mailgun.Domain },
	"mailgun.region":              func(c *mail.Config, in mail.Config) { c.Mailgun.Region = in.Mailgun.Region },
	"mailgun.webhook_signing_key": func(c *mail.Config, in mail.Config) { c.Mailgun.WebhookSigningKey = in.Mailgun.WebhookSigningKey },
	"sendgrid.api_key":            func(c *mail.Config, in mail.Config) { c.SendGrid.APIKey = in.SendGrid.APIKey },
	"sendgrid.webhook_public_key": func(c *mail.Config, in mail.Config) { c.SendGrid.WebhookPublicKey = in.SendGrid.WebhookPublicKey },
	"postmark.server_token":       func(c *mail.Config, in mail.Config) { c.Postmark.ServerToken = in.Postmark.ServerToken },
	"postmark.message_stream":     func(c *mail.Config, in mail.Config) { c.Postmark.MessageStream = in.Postmark.MessageStream },
	"postmark.webhook_username":   func(c *mail.Config, in mail.Config) { c.Postmark.WebhookUsername = in.Postmark.WebhookUsername },
	"postmark.webhook_password":   func(c *mail.Config, in mail.Config) { c.Postmark.WebhookPassword = in.Postmark.WebhookPassword },
	"smtp.host":                   func(c *mail.Config, in mail.Config) { c.SMTP.Host = in.SMTP.Host },
	"smtp.port":                   func(c *mail.Config, in mail.Config) { c.SMTP.Port = in.SMTP.Port },
	"smtp.username":               func(c *mail.Config, in mail.Config) { c.SMTP.Username = in.SMTP.Username },
	"smtp.password":               func(c *mail.Config, in mail.Config) { c.SMTP.Password = in.SMTP.Password },
	"smtp.security":               func(c *mail.Config, in mail.Config) { c.SMTP.Security = in.SMTP.Security },
}

var providerKinds = []mail.Kind{mail.Resend, mail.SES, mail.Mailgun, mail.SendGrid, mail.Postmark, mail.SMTP}

func maskedConfig(in *adminv1.EmailProvider, stored mail.Config, paths []string) (mail.Config, error) {
	given := inputConfig(in)
	cfg := stored
	for _, path := range paths {
		if !slices.Contains(providerKinds, mail.Kind(path)) {
			continue
		}
		if given.Kind != mail.Kind(path) {
			return mail.Config{}, apierr.InvalidArgument("update_mask names %s, so email_provider.%s is required", path, path)
		}
		cfg = mail.Config{FromAddress: cfg.FromAddress, FromName: cfg.FromName, ReplyTo: cfg.ReplyTo, Kind: given.Kind}
		switch given.Kind {
		case mail.Resend:
			cfg.Resend = given.Resend
		case mail.SES:
			cfg.SES = given.SES
		case mail.Mailgun:
			cfg.Mailgun = given.Mailgun
		case mail.SendGrid:
			cfg.SendGrid = given.SendGrid
		case mail.Postmark:
			cfg.Postmark = given.Postmark
		case mail.SMTP:
			cfg.SMTP = given.SMTP
		}
	}
	if cfg.Kind == "" {
		return mail.Config{}, apierr.NotFound("this project has no email provider yet: name its kind in update_mask, such as postmark, to create one")
	}
	for _, path := range paths {
		if slices.Contains(providerKinds, mail.Kind(path)) {
			continue
		}
		set, ok := providerFieldPaths[path]
		if !ok {
			return mail.Config{}, apierr.InvalidArgument("update_mask path %q cannot be written", path)
		}
		if kind, _, found := strings.Cut(path, "."); found {
			if mail.Kind(kind) != cfg.Kind {
				return mail.Config{}, apierr.InvalidArgument("update_mask path %q does not fit a %s provider; name a kind to switch", path, cfg.Kind)
			}
			if given.Kind != cfg.Kind {
				return mail.Config{}, apierr.InvalidArgument("update_mask path %q needs email_provider.%s", path, kind)
			}
		}
		set(&cfg, given)
	}
	if !slices.Contains(paths, string(mail.SMTP)) && !slices.Contains(paths, "smtp.password") && smtpPasswordMoves(cfg, stored) {
		return mail.Config{}, smtpPasswordRequired()
	}
	return cfg, nil
}

func providerConfig(in *adminv1.EmailProvider, stored mail.Config, paths []string) (mail.Config, error) {
	var cfg mail.Config
	if len(paths) == 0 {
		cfg = inputConfig(in)
		if cfg.Kind == "" {
			return mail.Config{}, apierr.InvalidArgument("config is required: one of resend, ses, mailgun, sendgrid, postmark, smtp")
		}
		if err := keepSecrets(&cfg, stored); err != nil {
			return mail.Config{}, err
		}
	} else {
		var err error
		if cfg, err = maskedConfig(in, stored, paths); err != nil {
			return mail.Config{}, err
		}
	}
	given := inputConfig(in)
	sent := func(path, password string) bool {
		return password != "" && (len(paths) == 0 || slices.Contains(paths, string(cfg.Kind)) || slices.Contains(paths, path))
	}
	if cfg.Kind == mail.SMTP && cfg.SMTP.Username == "" {
		if sent("smtp.password", given.SMTP.Password) {
			return mail.Config{}, apierr.InvalidArgument("smtp.username is required with smtp.password")
		}
		cfg.SMTP.Password = ""
	}
	if cfg.Kind == mail.Postmark && cfg.Postmark.WebhookUsername == "" {
		if sent("postmark.webhook_password", given.Postmark.WebhookPassword) {
			return mail.Config{}, apierr.InvalidArgument("postmark.webhook_username is required with postmark.webhook_password")
		}
		cfg.Postmark.WebhookPassword = ""
	}
	if err := cfg.Validate(); err != nil {
		return mail.Config{}, apierr.InvalidArgument("%v", err)
	}
	return cfg, nil
}

func lockEmailProvider(ctx context.Context, q *sqlc.Queries, scope Scope, etag string) (sqlc.EmailProvider, error) {
	current, err := q.GetEmailProviderForUpdate(ctx, scope.Project.ID)
	switch {
	case postgres.IsNotFound(err) && etag != "" && etag != wire.AbsentEtag:
		return sqlc.EmailProvider{}, staleEtag("email provider", etag)
	case postgres.IsNotFound(err):
		return sqlc.EmailProvider{}, nil
	case err != nil:
		return sqlc.EmailProvider{}, fmt.Errorf("lock email provider: %w", err)
	}
	return current, checkEtag("email provider", etag, current.UpdatedAt)
}

func (s *EmailProviderServer) UpdateEmailProvider(ctx context.Context, req *adminv1.UpdateEmailProviderRequest) (*adminv1.UpdateEmailProviderResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.EmailProvider, "email_provider.name", req.GetEmailProvider().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	etag := req.GetEmailProvider().GetEtag()
	paths := req.GetUpdateMask().GetPaths()
	var stored mail.Config
	existing, existingCfg, err := s.load(ctx, ids[0])
	token := secret.Token(webhookTokenBytes)
	switch {
	case err == nil:
		stored, token = existingCfg, existing.WebhookToken
		if err := checkEtag("email provider", etag, existing.UpdatedAt); err != nil {
			return nil, err
		}
	case connect.CodeOf(err) == connect.CodeNotFound || connect.CodeOf(err) == connect.CodeFailedPrecondition:
	default:
		return nil, err
	}
	cfg, err := providerConfig(req.GetEmailProvider(), stored, paths)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("encode email provider: %w", err)
	}
	sealed := existing.ConfigEncrypted
	if previous, _ := json.Marshal(stored); string(previous) != string(raw) || len(sealed) == 0 {
		sealed, err = s.Deps.Identities.SealProvider(cfg)
		if err != nil {
			return nil, err
		}
	}
	detail := map[string]any{"kind": string(cfg.Kind), "from_address": cfg.FromAddress}
	if len(paths) > 0 {
		detail["fields"] = paths
	}
	var row sqlc.EmailProvider
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockEmailProvider(ctx, q, scope, etag); err != nil {
			return err
		}
		var err error
		if etag == wire.AbsentEtag {
			row, err = q.CreateEmailProvider(ctx, sqlc.CreateEmailProviderParams{
				ProjectID:       scope.Project.ID,
				Kind:            string(cfg.Kind),
				FromAddress:     cfg.FromAddress,
				FromName:        cfg.FromName,
				ReplyTo:         cfg.ReplyTo,
				ConfigEncrypted: sealed,
				WebhookToken:    token,
			})
			if postgres.IsNotFound(err) {
				return staleEtag("email provider", etag)
			}
		} else {
			row, err = q.UpsertEmailProvider(ctx, sqlc.UpsertEmailProviderParams{
				ProjectID:       scope.Project.ID,
				Kind:            string(cfg.Kind),
				FromAddress:     cfg.FromAddress,
				FromName:        cfg.FromName,
				ReplyTo:         cfg.ReplyTo,
				ConfigEncrypted: sealed,
				WebhookToken:    token,
				KeepVerified:    cfg.Sending() == stored.Sending(),
			})
		}
		if err != nil {
			return fmt.Errorf("store email provider: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_PROVIDER_UPDATED,
			Target: providerTarget(scope, string(cfg.Kind)),
			Detail: detail,
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateEmailProviderResponse_builder{EmailProvider: s.wire(scope, row, cfg)}.Build(), nil
}

func (s *EmailProviderServer) RotateEmailProviderWebhookToken(ctx context.Context, req *adminv1.RotateEmailProviderWebhookTokenRequest) (*adminv1.RotateEmailProviderWebhookTokenResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.EmailProvider, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.RotateEmailProviderWebhookTokenResponse, error) {
		current, err := lockEmailProvider(ctx, q, scope, req.GetEtag())
		if err != nil {
			return nil, err
		}
		if current.WebhookToken == "" {
			return nil, noProvider()
		}
		cfg, err := s.open(current)
		if err != nil {
			return nil, err
		}
		row, err := q.RotateEmailProviderWebhookToken(ctx, sqlc.RotateEmailProviderWebhookTokenParams{ProjectID: scope.Project.ID, WebhookToken: secret.Token(webhookTokenBytes)})
		if err != nil {
			return nil, fmt.Errorf("rotate webhook token: %w", err)
		}
		if err := s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_PROVIDER_UPDATED,
			Target: providerTarget(scope, string(cfg.Kind)),
			Detail: map[string]any{"kind": string(cfg.Kind), "from_address": cfg.FromAddress, "change": "webhook_token_rotated"},
		}); err != nil {
			return nil, err
		}
		return adminv1.RotateEmailProviderWebhookTokenResponse_builder{EmailProvider: s.wire(scope, row, cfg)}.Build(), nil
	})
	return resp, err
}

func providerTarget(scope Scope, kind string) securitylog.Target {
	return securitylog.Target{Type: "email_provider", Label: kind, Resource: resource.Format(resource.EmailProvider, scope.Project.ID)}
}

func (s *EmailProviderServer) DeleteEmailProvider(ctx context.Context, req *adminv1.DeleteEmailProviderRequest) (*adminv1.DeleteEmailProviderResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.EmailProvider, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := lockEmailProvider(ctx, q, scope, req.GetEtag())
		if err != nil {
			return err
		}
		if err := q.DeleteEmailProvider(ctx, scope.Project.ID); err != nil {
			return fmt.Errorf("delete email provider: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_PROVIDER_DELETED,
			Target: providerTarget(scope, current.Kind),
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteEmailProviderResponse{}, nil
}

func (s *EmailProviderServer) SendTestEmail(ctx context.Context, req *adminv1.SendTestEmailRequest) (*adminv1.SendTestEmailResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.EmailProvider, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	to := scope.Caller.Email
	if req.GetTo() != "" {
		to, err = identity.NormalizeEmail(req.GetTo())
		if err != nil {
			return nil, err
		}
	}
	if to == "" {
		return nil, apierr.InvalidArgument("to is required: this caller has no address of its own")
	}
	_, cfg, err := s.load(ctx, ids[0])
	if err != nil {
		return nil, err
	}
	sender, err := mail.New(ctx, cfg, s.Deps.HTTPClient)
	if err != nil {
		return nil, apierr.InvalidArgument("%v", err)
	}
	sample, err := s.sample(ctx, scope, to)
	if err != nil {
		return nil, err
	}
	id := ""
	if s.Deps.Config.Local {
		if err := s.Deps.Identities.SendEmail(ctx, scope.Project, sample); err != nil {
			return nil, err
		}
	} else {
		id, err = sender.Send(ctx, mail.Message{
			ID:      "test-" + secret.Token(8),
			To:      to,
			Subject: sample.Rendered.Subject,
			HTML:    sample.Rendered.HTML,
			Text:    sample.Rendered.Text,
		})
		if err != nil {
			code := connect.CodeUnavailable
			var refused *mail.SendError
			if errors.As(err, &refused) {
				code = sendFaultCodes[refused.Fault]
			}
			return nil, apierr.New(code, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SEND_FAILED, "%v", err)
		}
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if !s.Deps.Config.Local {
			if _, err := q.MarkEmailProviderVerified(ctx, scope.Project.ID); err != nil {
				return fmt.Errorf("mark provider verified: %w", err)
			}
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_PROVIDER_TESTED,
			Email:  to,
			Target: providerTarget(scope, string(cfg.Kind)),
			Detail: map[string]any{"test": "email", "kind": string(cfg.Kind)},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.SendTestEmailResponse_builder{ProviderMessageId: proto.String(id)}.Build(), nil
}

func (s *EmailProviderServer) sample(ctx context.Context, scope Scope, to string) (identity.Email, error) {
	rendered, _, err := s.Deps.Identities.Branding(ctx, scope.Project.ID)
	if err != nil {
		return identity.Email{}, err
	}
	policy, err := s.Deps.Identities.Policy(ctx, s.Deps.DB.Queries, scope.Project.ID)
	if err != nil {
		return identity.Email{}, err
	}
	templateCopy, err := s.Deps.Identities.Copy(ctx, scope.Project.ID, emailtmpl.DefaultLocale, identity.PurposeSignIn)
	if err != nil {
		return identity.Email{}, err
	}
	sample := identity.Email{
		To:      to,
		Purpose: identity.PurposeSignIn,
		Preset:  policy.EmailPreset,
		Locale:  emailtmpl.DefaultLocale,
		Code:    branding.SampleCode(scope.Project),
		Link:    s.Deps.Config.PublicURL + branding.SampleLink,
	}
	sample.Rendered, err = s.Deps.Renderer.Render(emailtmpl.Message{
		Preset:   emailtmpl.Preset(sample.Preset),
		Locale:   sample.Locale,
		Copy:     templateCopy,
		Branding: rendered,
		Code:     sample.Code,
		Link:     sample.Link,
		Minutes:  int(scope.Project.ChallengeLifetime.Minutes()),
	})
	if err != nil {
		return identity.Email{}, err
	}
	sample.Rendered.Subject = "[Test] " + sample.Rendered.Subject
	return sample, nil
}
