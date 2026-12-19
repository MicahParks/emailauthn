package project

import (
	"context"
	"fmt"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
)

func Provision(ctx context.Context, q *sqlc.Queries, identities *identity.Service, displayName string, system bool) (sqlc.Project, error) {
	project, err := q.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: displayName, System: system})
	if err != nil {
		return sqlc.Project{}, fmt.Errorf("create project: %w", err)
	}
	if _, err := identities.CreateSigningKey(ctx, q, project.ID, identity.DefaultAlgorithm); err != nil {
		return sqlc.Project{}, err
	}
	if _, err := q.CreateBranding(ctx, sqlc.CreateBrandingParams{ProjectID: project.ID, ProductName: displayName}); err != nil {
		return sqlc.Project{}, fmt.Errorf("create branding: %w", err)
	}
	if _, err := q.CreateAbuseRules(ctx, project.ID); err != nil {
		return sqlc.Project{}, fmt.Errorf("create abuse rules: %w", err)
	}
	if _, err := q.CreateSignInPolicy(ctx, sqlc.CreateSignInPolicyParams{ProjectID: project.ID, PasskeyRpID: identities.PasskeyRPID(system)}); err != nil {
		return sqlc.Project{}, fmt.Errorf("create sign-in policy: %w", err)
	}
	return project, nil
}
