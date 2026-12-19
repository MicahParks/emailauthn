package mail

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"
)

const smtpTimeout = 15 * time.Second

type smtpSender struct {
	cfg Config
}

func (s *smtpSender) Send(ctx context.Context, m Message) (string, error) {
	msg := gomail.NewMsg(gomail.WithNoDefaultUserAgent())
	if err := msg.FromFormat(s.cfg.FromName, s.cfg.FromAddress); err != nil {
		return "", fmt.Errorf("set SMTP from: %w", err)
	}
	if err := msg.To(m.To); err != nil {
		return "", fmt.Errorf("set SMTP recipient: %w", err)
	}
	if s.cfg.ReplyTo != "" {
		if err := msg.ReplyTo(s.cfg.ReplyTo); err != nil {
			return "", fmt.Errorf("set SMTP reply-to: %w", err)
		}
	}
	msg.Subject(m.Subject)
	msg.SetGenHeader(RefHeader, m.ID)
	domain := s.cfg.FromAddress[strings.LastIndex(s.cfg.FromAddress, "@")+1:]
	messageID := rand.Text() + "@" + domain
	msg.SetMessageIDWithValue(messageID)
	msg.SetDate()
	msg.SetBodyString(gomail.TypeTextPlain, m.Text)
	msg.AddAlternativeString(gomail.TypeTextHTML, m.HTML)

	timeout := smtpTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}
	if timeout <= 0 {
		return "", fmt.Errorf("reach smtp: %w", context.DeadlineExceeded)
	}
	options := []gomail.Option{gomail.WithPort(s.cfg.SMTP.Port), gomail.WithTimeout(timeout), gomail.WithHELO(domain)}
	switch s.cfg.SMTP.Security {
	case SMTPTLS:
		options = append(options, gomail.WithSSL())
	case SMTPNone:
		options = append(options, gomail.WithTLSPolicy(gomail.NoTLS))
	default:
		options = append(options, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	if s.cfg.SMTP.Username != "" {
		options = append(options,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(s.cfg.SMTP.Username),
			gomail.WithPassword(s.cfg.SMTP.Password),
		)
	}
	client, err := gomail.NewClient(s.cfg.SMTP.Host, options...)
	if err != nil {
		return "", fmt.Errorf("build SMTP client: %w", err)
	}
	conn, err := client.DialToSMTPClientWithContext(ctx)
	if err != nil {
		return "", s.failure(ctx, err)
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	defer func() { _ = client.CloseWithSMTPClient(conn) }()
	if err := client.SendWithSMTPClient(conn, msg); err != nil {
		return "", s.failure(ctx, err)
	}
	return messageID, nil
}

func replyFault(code int) Fault {
	if code >= 400 && code < 500 {
		return Unavailable
	}
	return Refused
}

func (s *smtpSender) failure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("reach smtp: %w", ctxErr)
	}
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return &SendError{Kind: SMTP, Fault: replyFault(reply.Code), Detail: reply.Error()}
	}
	var sendErr *gomail.SendError
	if errors.As(err, &sendErr) && sendErr.ErrorCode() != 0 {
		detail, _, _ := strings.Cut(sendErr.Error(), ", affected ")
		return &SendError{Kind: SMTP, Fault: replyFault(sendErr.ErrorCode()), Detail: detail}
	}
	if errors.Is(err, gomail.ErrNoSupportedAuthDiscovered) && s.cfg.SMTP.Security == SMTPNone {
		return errors.New("the SMTP server offers no way to sign in that keeps the password secret on an unencrypted connection; set security to STARTTLS or TLS")
	}
	return fmt.Errorf("reach smtp: %w", err)
}
