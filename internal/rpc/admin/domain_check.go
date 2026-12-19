package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/dnscheck"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxDkimSelectors = 10
	maxDNSLabel      = 63
)

type DomainCheckServer struct {
	adminv1connect.UnimplementedDomainCheckServiceHandler
	Deps *Deps
}

var _ adminv1connect.DomainCheckServiceHandler = (*DomainCheckServer)(nil)

func (s *DomainCheckServer) GetDomainCheck(ctx context.Context, req *adminv1.GetDomainCheckRequest) (*adminv1.GetDomainCheckResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.DomainCheck, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	row, err := s.Deps.DB.GetDomainCheck(ctx, scope.Project.ID)
	if postgres.IsNotFound(err) {
		return nil, apierr.NotFound("this project's sending domain has not been checked yet")
	}
	if err != nil {
		return nil, fmt.Errorf("load domain check: %w", err)
	}
	out, err := wire.AdminDomainCheck(row)
	if err != nil {
		return nil, err
	}
	return adminv1.GetDomainCheckResponse_builder{DomainCheck: out}.Build(), nil
}

func (s *DomainCheckServer) RunDomainCheck(ctx context.Context, req *adminv1.RunDomainCheckRequest) (*adminv1.RunDomainCheckResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.DomainCheck, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	provider, err := s.Deps.DB.GetEmailProvider(ctx, scope.Project.ID)
	if postgres.IsNotFound(err) {
		return nil, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_PROVIDER_NOT_CONFIGURED,
			"add an email provider first; its from address names the domain to check")
	}
	if err != nil {
		return nil, fmt.Errorf("load email provider: %w", err)
	}
	selectors := []string{}
	for _, selector := range req.GetDkimSelectors() {
		selector = strings.ToLower(strings.TrimSpace(selector))
		if selector == "" {
			continue
		}
		if len(selectors) == maxDkimSelectors || len(selector) > maxDNSLabel || strings.ContainsAny(selector, " /@") {
			return nil, apierr.InvalidArgument("DKIM selectors are at most %d DNS labels, such as s1 or google", maxDkimSelectors)
		}
		selectors = append(selectors, selector)
	}
	_, domain, _ := strings.Cut(provider.FromAddress, "@")
	var resolver dnscheck.Resolver = net.DefaultResolver
	if s.Deps.Resolver != nil {
		resolver = s.Deps.Resolver
	}
	findings := dnscheck.Check(ctx, resolver, domain, mail.Kind(provider.Kind), selectors)
	raw, err := json.Marshal(findings)
	if err != nil {
		return nil, fmt.Errorf("encode domain check: %w", err)
	}
	var row sqlc.DomainCheck
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		row, err = q.UpsertDomainCheck(ctx, sqlc.UpsertDomainCheckParams{ProjectID: scope.Project.ID, Domain: domain, ProviderKind: provider.Kind, Findings: raw, DkimSelectors: selectors})
		if err != nil {
			return fmt.Errorf("store domain check: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_PROVIDER_TESTED,
			Target: providerTarget(scope, provider.Kind),
			Detail: map[string]any{"test": "domain", "kind": provider.Kind, "domain": domain},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := wire.AdminDomainCheck(row)
	if err != nil {
		return nil, err
	}
	return adminv1.RunDomainCheckResponse_builder{DomainCheck: out}.Build(), nil
}
