package admin

import (
	"time"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func staleEtag(what, etag string) error {
	return apierr.New(connect.CodeAborted, emailauthnv1.ErrorReason_ERROR_REASON_ETAG_MISMATCH,
		"the %s changed since etag %s was read: get it again and retry", what, etag)
}

func checkEtag(what, etag string, updated time.Time) error {
	if etag == "" || etag == wire.Etag(updated) {
		return nil
	}
	return staleEtag(what, etag)
}

func etagCheck(what, etag string) func(time.Time) error {
	if etag == "" {
		return nil
	}
	return func(updated time.Time) error { return checkEtag(what, etag, updated) }
}
