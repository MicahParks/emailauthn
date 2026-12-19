package totp

import (
	"context"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
)

type Notices interface {
	QueueTOTPEnrolledNotice(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string) (*identity.Outbound, error)
	QueueTOTPRemovedNotice(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string) (*identity.Outbound, error)
	QueueRecoveryCodeUsedNotice(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string, remaining int) (*identity.Outbound, error)
	QueueRecoveryCodesRegeneratedNotice(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string) (*identity.Outbound, error)
	SendNotices(ctx context.Context, notices ...*identity.Outbound)
}

type Notice int

const (
	NoticeTOTPEnrolled Notice = iota + 1
	NoticeTOTPRemoved
	NoticeRecoveryCodeUsed
	NoticeRecoveryCodesRegenerated
)

func (s *Service) QueueNotice(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string, n Notice, remaining int) (*identity.Outbound, error) {
	switch n {
	case NoticeTOTPEnrolled:
		return s.notices.QueueTOTPEnrolledNotice(ctx, q, c, user, locale)
	case NoticeTOTPRemoved:
		return s.notices.QueueTOTPRemovedNotice(ctx, q, c, user, locale)
	case NoticeRecoveryCodeUsed:
		return s.notices.QueueRecoveryCodeUsedNotice(ctx, q, c, user, locale, remaining)
	case NoticeRecoveryCodesRegenerated:
		return s.notices.QueueRecoveryCodesRegeneratedNotice(ctx, q, c, user, locale)
	}
	return nil, nil
}

func (s *Service) sendNotice(ctx context.Context, notice *identity.Outbound) {
	if notice != nil {
		s.notices.SendNotices(ctx, notice)
	}
}
