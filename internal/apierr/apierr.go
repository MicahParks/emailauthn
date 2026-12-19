package apierr

import (
	"errors"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/durationpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

const Domain = "emailauthn.com"

type Reason = emailauthnv1.ErrorReason

func New(code connect.Code, reason Reason, format string, args ...any) *connect.Error {
	return NewWithMetadata(code, reason, nil, format, args...)
}

func NewWithMetadata(code connect.Code, reason Reason, metadata map[string]string, format string, args ...any) *connect.Error {
	err := connect.Errorf(code, format, args...)
	detail, detailErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{
		Reason:   ReasonString(reason),
		Domain:   Domain,
		Metadata: metadata,
	})
	if detailErr != nil {
		return err
	}
	return err.WithDetail(detail)
}

func WithRetryDelay(err *connect.Error, delay time.Duration) *connect.Error {
	detail, detailErr := connectproto.NewErrorDetail(&errdetails.RetryInfo{RetryDelay: durationpb.New(max(delay, 0))})
	if detailErr != nil {
		return err
	}
	return err.WithDetail(detail)
}

func ReasonString(reason Reason) string {
	return strings.TrimPrefix(reason.String(), "ERROR_REASON_")
}

func ReasonOf(err error) Reason {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED
	}
	for _, d := range connectErr.Details() {
		msg, valueErr := connectproto.UnmarshalErrorDetail(d)
		if valueErr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			return Reason(emailauthnv1.ErrorReason_value["ERROR_REASON_"+info.GetReason()])
		}
	}
	return emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED
}

func InvalidArgument(format string, args ...any) *connect.Error {
	return New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, format, args...)
}

func NotFound(format string, args ...any) *connect.Error {
	return New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND, format, args...)
}

func AlreadyExists(format string, args ...any) *connect.Error {
	return New(connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS, format, args...)
}

func PermissionDenied(format string, args ...any) *connect.Error {
	return New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED, format, args...)
}

func Unauthenticated(format string, args ...any) *connect.Error {
	return New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED, format, args...)
}
