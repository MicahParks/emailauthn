package mcpserver

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/rpc/admin"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	readOnlyConnection = `this connection may only read. To let it make changes, connect this server again and tick "Make changes" on the consent page`
	providerSetKeys    = "this project sends real email, so its API keys are created in the dashboard: a key returned here would stay in this conversation"
)

type tool struct {
	name        string
	title       string
	description string
	write       bool
	idempotent  bool
	openWorld   bool
}

type pageInput struct {
	PageSize  int32  `json:"page_size,omitempty" jsonschema:"rows per page; 0 takes the default"`
	PageToken string `json:"page_token,omitempty" jsonschema:"next_page_token from the previous page"`
}

type projectInput struct {
	Project string `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
}

type userInput struct {
	User string `json:"user" jsonschema:"the user's name, projects/{project}/users/{user}, from list_users"`
}

type listUsersInput struct {
	Project        string `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	EmailContains  string `json:"email_contains,omitempty" jsonschema:"only users whose address contains this text"`
	MultipleEmails bool   `json:"multiple_emails,omitempty" jsonschema:"only users with more than one address"`
	PageSize       int32  `json:"page_size,omitempty" jsonschema:"rows per page; 0 takes the default"`
	PageToken      string `json:"page_token,omitempty" jsonschema:"next_page_token from the previous page"`
}

type listUserSessionsInput struct {
	User         string `json:"user" jsonschema:"the user's name, projects/{project}/users/{user}, from list_users"`
	ShowInactive bool   `json:"show_inactive,omitempty" jsonschema:"include expired and revoked sessions"`
}

type listEventsInput struct {
	Project   string   `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	Email     string   `json:"email,omitempty" jsonschema:"only events for this exact address"`
	Types     []string `json:"types,omitempty" jsonschema:"only these event types, as dotted names such as sign_in.failed or session.created; empty is every type"`
	User      string   `json:"user,omitempty" jsonschema:"only this user's events, by the user's name"`
	StartTime string   `json:"start_time,omitempty" jsonschema:"only events at or after this RFC 3339 time"`
	EndTime   string   `json:"end_time,omitempty" jsonschema:"only events before this RFC 3339 time"`
	PageSize  int32    `json:"page_size,omitempty" jsonschema:"rows per page; 0 takes the default"`
	PageToken string   `json:"page_token,omitempty" jsonschema:"next_page_token from the previous page"`
}

type listEmailsInput struct {
	Project    string   `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	ToContains string   `json:"to_contains,omitempty" jsonschema:"only emails whose recipient contains this text"`
	Statuses   []string `json:"statuses,omitempty" jsonschema:"only these statuses: captured, pending, sent, delivered, bounced, complained, failed; empty is every status"`
	PageSize   int32    `json:"page_size,omitempty" jsonschema:"rows per page; 0 takes the default"`
	PageToken  string   `json:"page_token,omitempty" jsonschema:"next_page_token from the previous page"`
}

type emailInput struct {
	Email string `json:"email" jsonschema:"the email's name, projects/{project}/emailMessages/{email_message}, from list_emails"`
}

type listDeliveriesInput struct {
	Endpoint  string `json:"endpoint" jsonschema:"the webhook endpoint's name, from list_webhook_endpoints"`
	PageSize  int32  `json:"page_size,omitempty" jsonschema:"rows per page; 0 takes the default"`
	PageToken string `json:"page_token,omitempty" jsonschema:"next_page_token from the previous page"`
}

type createAPIKeyInput struct {
	Project     string `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	Kind        string `json:"kind" jsonschema:"secret for a server (ea_sk_…) or publishable for a browser or app (ea_pk_…)"`
	DisplayName string `json:"display_name" jsonschema:"what the key is for, shown in the dashboard's key list"`
}

type runDomainCheckInput struct {
	Project       string   `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	DKIMSelectors []string `json:"dkim_selectors,omitempty" jsonschema:"DKIM selectors to look up beside the provider's usual ones"`
}

type sendTestEmailInput struct {
	Project string `json:"project" jsonschema:"the project's name, projects/{project}, from list_projects"`
	To      string `json:"to,omitempty" jsonschema:"the recipient; defaults to the connected account's own address"`
}

func add[In any, Req, Resp proto.Message](s *Server, t tool, call func(context.Context, Req) (Resp, error), build func(In) (Req, error)) {
	if t.write {
		s.writes = append(s.writes, t.name)
	}
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        t.name,
		Title:       t.title,
		Description: t.description,
		Annotations: &mcp.ToolAnnotations{
			Title:           t.title,
			ReadOnlyHint:    !t.write,
			DestructiveHint: new(false),
			IdempotentHint:  t.idempotent,
			OpenWorldHint:   new(t.openWorld),
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		text, err := s.run(ctx, req, t, func(ctx context.Context) (proto.Message, error) {
			request, err := build(in)
			if err != nil {
				return nil, err
			}
			return call(ctx, request)
		})
		s.metrics.ToolCall(t.name, err, time.Since(start))
		if err != nil {
			return nil, nil, s.failure(ctx, t.name, err)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}

func (s *Server) run(ctx context.Context, req *mcp.CallToolRequest, t tool, call func(context.Context) (proto.Message, error)) (string, error) {
	who, ok := req.Extra.TokenInfo.Extra[callerKey].(caller)
	if !ok {
		return "", connect.NewError(connect.CodeUnauthenticated, "unauthenticated")
	}
	if t.write && !who.write {
		return "", connect.NewError(connect.CodePermissionDenied, readOnlyConnection)
	}
	response, err := call(dashboard.WithPrincipal(ctx, who.principal))
	if err != nil {
		return "", err
	}
	text, err := protojson.Marshal(response)
	if err != nil {
		return "", err
	}
	return string(text), nil
}

func (s *Server) failure(ctx context.Context, name string, err error) error {
	if connectErr, ok := errors.AsType[*connect.Error](err); ok {
		return errors.New(connectErr.Error())
	}
	s.l.ErrorContext(ctx, "MCP tool failed",
		"tool", name,
		"error", err,
	)
	return errors.New("internal error")
}

func optionalTime(field, value string) (*timestamppb.Timestamp, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, apierr.InvalidArgument("%s must be an RFC 3339 time such as 2026-01-02T15:04:05Z", field)
	}
	return timestamppb.New(parsed), nil
}

func (s *Server) addTools(a *admin.Servers) {
	add(s, tool{
		name:        "list_projects",
		title:       "List projects",
		description: "The projects the connected account can open, with its role in each. Start here: every other name descends from a project's.",
	}, a.Projects.ListProjects, func(in pageInput) (*adminv1.ListProjectsRequest, error) {
		return adminv1.ListProjectsRequest_builder{PageSize: proto.Int32(in.PageSize), PageToken: proto.String(in.PageToken)}.Build(), nil
	})
	add(s, tool{
		name:        "get_project",
		title:       "Get a project",
		description: "One project's integration settings: the redirect URIs a magic link may point at, the origins a publishable key is accepted from, the token issuer, the JWKS URL, and whether its email is captured in the email log (it has no email provider) or sent.",
	}, a.Projects.GetProject, func(in projectInput) (*adminv1.GetProjectRequest, error) {
		return adminv1.GetProjectRequest_builder{Name: proto.String(in.Project)}.Build(), nil
	})
	add(s, tool{
		name:        "list_users",
		title:       "List users",
		description: "A project's users, newest first, with each one's addresses and their verification, block state, groups, last sign-in, and sign-in credentials.",
	}, a.ProjectUsers.ListProjectUsers, func(in listUsersInput) (*adminv1.ListProjectUsersRequest, error) {
		return adminv1.ListProjectUsersRequest_builder{
			Parent:         proto.String(in.Project),
			EmailContains:  proto.String(in.EmailContains),
			MultipleEmails: proto.Bool(in.MultipleEmails),
			PageSize:       proto.Int32(in.PageSize),
			PageToken:      proto.String(in.PageToken),
		}.Build(), nil
	})
	add(s, tool{
		name:        "get_user",
		title:       "Get a user",
		description: "One user, with metadata, custom claims, addresses, groups, and sign-in credentials.",
	}, a.ProjectUsers.GetProjectUser, func(in userInput) (*adminv1.GetProjectUserRequest, error) {
		return adminv1.GetProjectUserRequest_builder{Name: proto.String(in.User)}.Build(), nil
	})
	add(s, tool{
		name:        "list_user_sessions",
		title:       "List a user's sessions",
		description: "One user's sessions, newest first: when each was created, last refreshed, and when it ends.",
	}, a.ProjectUsers.ListProjectUserSessions, func(in listUserSessionsInput) (*adminv1.ListProjectUserSessionsRequest, error) {
		return adminv1.ListProjectUserSessionsRequest_builder{Parent: proto.String(in.User), ShowInactive: proto.Bool(in.ShowInactive)}.Build(), nil
	})
	add(s, tool{
		name:        "list_events",
		title:       "List events",
		description: "A project's security log, newest first: sign-ins that succeeded, failed, or were blocked and why, email codes and links, sessions, users, email delivery, and every change made in the dashboard or the management API, each with its actor and target. The place to look when a sign-in did not work.",
	}, a.SecurityEvents.ListSecurityEvents, func(in listEventsInput) (*adminv1.ListSecurityEventsRequest, error) {
		types := make([]emailauthnv1.EventType, len(in.Types))
		for i, text := range in.Types {
			if types[i] = wire.EventTypeOf(text); types[i] == emailauthnv1.EventType_EVENT_TYPE_UNSPECIFIED {
				return nil, apierr.InvalidArgument("%q is not an event type; they are dotted names such as sign_in.failed", text)
			}
		}
		start, err := optionalTime("start_time", in.StartTime)
		if err != nil {
			return nil, err
		}
		end, err := optionalTime("end_time", in.EndTime)
		if err != nil {
			return nil, err
		}
		return adminv1.ListSecurityEventsRequest_builder{
			Parent: proto.String(in.Project),
			Filter: adminv1.SecurityEventFilter_builder{
				Email:     proto.String(in.Email),
				Types:     types,
				EndUser:   proto.String(in.User),
				StartTime: start,
				EndTime:   end,
			}.Build(),
			PageSize:  proto.Int32(in.PageSize),
			PageToken: proto.String(in.PageToken),
		}.Build(), nil
	})
	add(s, tool{
		name:        "list_emails",
		title:       "List emails",
		description: "A project's emails, newest first, with each one's status. A project with no email provider sends nothing: each email is captured, and get_email returns its code and link.",
	}, a.EmailMessages.ListEmailMessages, func(in listEmailsInput) (*adminv1.ListEmailMessagesRequest, error) {
		statuses := make([]adminv1.EmailStatus, len(in.Statuses))
		for i, text := range in.Statuses {
			if statuses[i] = wire.EnumOf[adminv1.EmailStatus](text); statuses[i] == adminv1.EmailStatus_EMAIL_STATUS_UNSPECIFIED {
				return nil, apierr.InvalidArgument("%q is not an email status; they are captured, pending, sent, delivered, bounced, complained, failed", text)
			}
		}
		return adminv1.ListEmailMessagesRequest_builder{
			Parent:     proto.String(in.Project),
			ToContains: proto.String(in.ToContains),
			Statuses:   statuses,
			PageSize:   proto.Int32(in.PageSize),
			PageToken:  proto.String(in.PageToken),
		}.Build(), nil
	})
	add(s, tool{
		name:        "get_email",
		title:       "Get an email",
		description: "One email. A captured email carries its text body, one-time code, and magic link, for the developer role and above; the HTML body is left out.",
	}, func(ctx context.Context, req *adminv1.GetEmailMessageRequest) (*adminv1.GetEmailMessageResponse, error) {
		response, err := a.EmailMessages.GetEmailMessage(ctx, req)
		if err != nil {
			return nil, err
		}
		response.GetEmailMessage().ClearHtml()
		return response, nil
	}, func(in emailInput) (*adminv1.GetEmailMessageRequest, error) {
		return adminv1.GetEmailMessageRequest_builder{Name: proto.String(in.Email)}.Build(), nil
	})
	add(s, tool{
		name:        "list_webhook_endpoints",
		title:       "List webhook endpoints",
		description: "A project's webhook endpoints: each one's URL, the event types it subscribes to, and whether it is disabled. Signing secrets are not returned.",
	}, a.Webhooks.ListWebhookEndpoints, func(in projectInput) (*adminv1.ListWebhookEndpointsRequest, error) {
		return adminv1.ListWebhookEndpointsRequest_builder{Parent: proto.String(in.Project)}.Build(), nil
	})
	add(s, tool{
		name:        "list_webhook_deliveries",
		title:       "List webhook deliveries",
		description: "One webhook endpoint's deliveries, newest first: the event, the state, the attempts, and the receiver's last status code and response excerpt.",
	}, a.Webhooks.ListWebhookDeliveries, func(in listDeliveriesInput) (*adminv1.ListWebhookDeliveriesRequest, error) {
		return adminv1.ListWebhookDeliveriesRequest_builder{
			Parent:    proto.String(in.Endpoint),
			PageSize:  proto.Int32(in.PageSize),
			PageToken: proto.String(in.PageToken),
		}.Build(), nil
	})
	add(s, tool{
		name:        "get_domain_check",
		title:       "Get the domain check",
		description: "The last check of the project's sending domain: SPF, DKIM, and DMARC findings, and what to change. Use run_domain_check for a fresh one.",
	}, a.DomainChecks.GetDomainCheck, func(in projectInput) (*adminv1.GetDomainCheckRequest, error) {
		return adminv1.GetDomainCheckRequest_builder{Name: proto.String(in.Project + "/domainCheck")}.Build(), nil
	})
	add(s, tool{
		name:        "create_api_key",
		title:       "Create an API key",
		description: "Creates an API key and returns it, in a project that sends no real email: one with no email provider yet, or any project while the instance runs in local mode. A secret key is shown this once: put it in the server's environment, never in source control. Once a project sends real email, its keys are created in the dashboard. Needs the developer role.",
		write:       true,
	}, func(ctx context.Context, req *adminv1.CreateApiKeyRequest) (*adminv1.CreateApiKeyResponse, error) {
		if !s.local {
			_, err := a.EmailProviders.GetEmailProvider(ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(req.GetParent() + "/emailProvider")}.Build())
			if err == nil {
				return nil, connect.NewError(connect.CodeFailedPrecondition, providerSetKeys)
			}
			if connect.CodeOf(err) != connect.CodeNotFound {
				return nil, err
			}
		}
		return a.ApiKeys.CreateApiKey(ctx, req)
	}, func(in createAPIKeyInput) (*adminv1.CreateApiKeyRequest, error) {
		return adminv1.CreateApiKeyRequest_builder{
			Parent: proto.String(in.Project),
			ApiKey: adminv1.ApiKey_builder{
				Kind:        wire.EnumOf[adminv1.ApiKeyKind](in.Kind).Enum(),
				DisplayName: proto.String(in.DisplayName),
			}.Build(),
		}.Build(), nil
	})
	add(s, tool{
		name:        "run_domain_check",
		title:       "Run the domain check",
		description: "Looks up the sending domain's SPF, DKIM, and DMARC records now, stores the result in place of the last check, and returns it.",
		write:       true,
		idempotent:  true,
		openWorld:   true,
	}, a.DomainChecks.RunDomainCheck, func(in runDomainCheckInput) (*adminv1.RunDomainCheckRequest, error) {
		return adminv1.RunDomainCheckRequest_builder{Name: proto.String(in.Project + "/domainCheck"), DkimSelectors: in.DKIMSelectors}.Build(), nil
	})
	add(s, tool{
		name:        "send_test_email",
		title:       "Send a test email",
		description: "Sends one real sign-in email through the project's email provider, to prove the provider and the sending domain work. In local mode the email is captured in the email log instead, which proves neither. Needs the admin role.",
		write:       true,
		openWorld:   true,
	}, a.EmailProviders.SendTestEmail, func(in sendTestEmailInput) (*adminv1.SendTestEmailRequest, error) {
		return adminv1.SendTestEmailRequest_builder{Name: proto.String(in.Project + "/emailProvider"), To: proto.String(in.To)}.Build(), nil
	})
}
