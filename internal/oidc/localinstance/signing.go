//go:build conformance || realsoftware

package localinstance

import (
	"context"
	"strings"
	"time"
)

func (in *Instance) RotateSigningKey(ctx context.Context, project, algorithm string) (time.Time, error) {
	var out struct {
		SigningKey struct {
			ActivateTime time.Time `json:"activateTime"`
		} `json:"signingKey"`
	}
	err := in.RPC(ctx, "emailauthn.admin.v1.SigningKeyService/RotateSigningKey", map[string]any{
		"parent":    project,
		"algorithm": "SIGNING_KEY_ALGORITHM_" + strings.ToUpper(algorithm),
	}, &out)
	return out.SigningKey.ActivateTime, err
}
