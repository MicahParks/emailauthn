package createrequest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	maxRequestID = 128
	keep         = 24 * time.Hour
)

var errAnswered = errors.New("another call already answered this request_id")

type Request interface {
	proto.Message
	GetRequestId() string
}

type replay struct {
	key  sqlc.GetCreateRequestParams
	hash []byte
}

func newReplay(caller string, req Request) (*replay, error) {
	requestID := req.GetRequestId()
	if requestID == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(requestID) > maxRequestID {
		return nil, apierr.InvalidArgument("request_id is longer than %d characters; a UUID fits", maxRequestID)
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	hash := sha256.Sum256(raw)
	return &replay{
		key:  sqlc.GetCreateRequestParams{Caller: caller, Method: string(req.ProtoReflect().Descriptor().FullName()), RequestID: requestID},
		hash: hash[:],
	}, nil
}

func Stored[Resp proto.Message](ctx context.Context, ids *identity.Service, caller string, req Request) (Resp, bool, error) {
	var zero Resp
	r, err := newReplay(caller, req)
	if r == nil || err != nil {
		return zero, false, err
	}
	return stored[Resp](ctx, ids, r)
}

func Create[Resp proto.Message](ctx context.Context, ids *identity.Service, caller string, req Request, build func(q *sqlc.Queries) (Resp, error)) (Resp, bool, error) {
	return replayed(ctx, ids, caller, req, func(r *replay) (Resp, error) {
		var resp Resp
		err := ids.DB().Tx(ctx, func(q *sqlc.Queries) error {
			var err error
			resp, err = build(q)
			if err != nil || r == nil {
				return err
			}
			return r.store(ctx, ids, q, resp)
		})
		return resp, err
	})
}

func CreateOutside[Resp proto.Message](ctx context.Context, ids *identity.Service, caller string, req Request, build func() (Resp, error)) (Resp, bool, error) {
	return replayed(ctx, ids, caller, req, func(r *replay) (Resp, error) {
		resp, err := build()
		if err != nil || r == nil {
			return resp, err
		}
		return resp, r.store(ctx, ids, ids.DB().Queries, resp)
	})
}

func replayed[Resp proto.Message](ctx context.Context, ids *identity.Service, caller string, req Request, run func(r *replay) (Resp, error)) (Resp, bool, error) {
	var zero Resp
	r, err := newReplay(caller, req)
	if err != nil {
		return zero, false, err
	}
	if r != nil {
		if resp, found, err := stored[Resp](ctx, ids, r); found || err != nil {
			return resp, false, err
		}
	}
	resp, err := run(r)
	if r != nil && (errors.Is(err, errAnswered) || postgres.IsUniqueViolation(err)) {
		if again, found, lookupErr := stored[Resp](ctx, ids, r); found || lookupErr != nil {
			return again, false, lookupErr
		}
	}
	if err != nil {
		return zero, false, err
	}
	return resp, true, nil
}

func (r *replay) store(ctx context.Context, ids *identity.Service, q *sqlc.Queries, resp proto.Message) error {
	out, err := proto.Marshal(resp)
	if err != nil {
		return fmt.Errorf("encode the response: %w", err)
	}
	sealed, err := ids.Keys().Seal(secret.PurposeCreateResponse, out)
	if err != nil {
		return fmt.Errorf("seal the response: %w", err)
	}
	now := ids.Now()
	written, err := q.CreateCreateRequest(ctx, sqlc.CreateCreateRequestParams{
		Caller:         r.key.Caller,
		Method:         r.key.Method,
		RequestID:      r.key.RequestID,
		RequestHash:    r.hash,
		ResponseSealed: sealed,
		CreatedAt:      now,
		ExpiredBefore:  now.Add(-keep),
	})
	if err != nil {
		return fmt.Errorf("store the response: %w", err)
	}
	if written == 0 {
		return errAnswered
	}
	return nil
}

func stored[Resp proto.Message](ctx context.Context, ids *identity.Service, r *replay) (Resp, bool, error) {
	var zero Resp
	row, err := ids.DB().GetCreateRequest(ctx, r.key)
	if postgres.IsNotFound(err) || (err == nil && ids.Now().Sub(row.CreatedAt) > keep) {
		return zero, false, nil
	}
	if err != nil {
		return zero, false, fmt.Errorf("look up request_id: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return zero, true, apierr.InvalidArgument("request_id %q was already used for a different request", r.key.RequestID)
	}
	out, err := ids.Keys().Open(secret.PurposeCreateResponse, row.ResponseSealed)
	if errors.Is(err, secret.ErrUnknownKey) {
		return zero, true, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
			"the response to request_id %q was sealed by an encryption key this instance no longer holds; create again with a new request_id", r.key.RequestID)
	}
	if err != nil {
		return zero, true, fmt.Errorf("open the stored response: %w", err)
	}
	resp := zero.ProtoReflect().New().Interface().(Resp)
	if err := proto.Unmarshal(out, resp); err != nil {
		return zero, true, fmt.Errorf("decode the stored response: %w", err)
	}
	return resp, true, nil
}
