package admin

import (
	"context"

	"google.golang.org/protobuf/proto"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/createrequest"
)

func stored[Resp proto.Message](ctx context.Context, d *Deps, c Caller, req createrequest.Request) (Resp, bool, error) {
	return createrequest.Stored[Resp](ctx, d.Identities, c.key(), req)
}

func create[Resp proto.Message](ctx context.Context, d *Deps, c Caller, req createrequest.Request, build func(q *sqlc.Queries) (Resp, error)) (Resp, bool, error) {
	return createrequest.Create(ctx, d.Identities, c.key(), req, build)
}

func createOutside[Resp proto.Message](ctx context.Context, d *Deps, c Caller, req createrequest.Request, build func() (Resp, error)) (Resp, bool, error) {
	return createrequest.CreateOutside(ctx, d.Identities, c.key(), req, build)
}
