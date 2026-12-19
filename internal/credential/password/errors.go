package password

import (
	"errors"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
)

const (
	RuleMinLength  = "min_length"
	RuleMaxLength  = "max_length"
	RuleCharacter  = "character"
	RuleCommon     = "common"
	RuleRepetitive = "repetitive"
	RuleContext    = "context"
)

func tooWeak(rule, format string, args ...any) *connect.Error {
	return apierr.NewWithMetadata(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK, map[string]string{"rule": rule}, format, args...)
}

func RuleOf(err error) string {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return ""
	}
	for _, d := range connectErr.Details() {
		msg, valueErr := connectproto.UnmarshalErrorDetail(d)
		if valueErr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			return info.GetMetadata()["rule"]
		}
	}
	return ""
}

func hashUnsupported(algorithm Algorithm, cause error) *connect.Error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_HASH_UNSUPPORTED,
		"this %s hash cannot be imported: %v", algorithm, cause)
}

func Incorrect() *connect.Error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT, "that password is not right")
}

func Recorded(err error) bool {
	return apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED
}

func breachedError() *connect.Error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED,
		"this password appears in a known data breach; choose another")
}

func NotSet() *connect.Error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_NOT_SET, "this user has no password")
}
