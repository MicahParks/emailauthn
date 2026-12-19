package setupmcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MicahParks/emailauthn/internal/setup"
)

//go:embed instructions.md
var instructions string

type Server struct {
	l     *slog.Logger
	setup *setup.Service
	mcp   *mcp.Server
}

func New(l *slog.Logger, s *setup.Service) (*Server, error) {
	version := s.Describe().Version
	server := &Server{
		l:     l,
		setup: s,
		mcp: mcp.NewServer(&mcp.Implementation{Name: "emailauthn-setup", Title: "EmailAuthn setup", Version: version}, &mcp.ServerOptions{
			Instructions: instructions,
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		}),
	}
	draft, err := draftSchema()
	if err != nil {
		return nil, err
	}
	server.addTools(version, draft)
	return server, nil
}

func (s *Server) Handler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})
}

type tool struct {
	name        string
	title       string
	description string
	idempotent  bool
	schema      *jsonschema.Schema
}

func add[In any](s *Server, t tool, call func(In) (any, error)) {
	definition := &mcp.Tool{
		Name:        t.name,
		Title:       t.title,
		Description: t.description,
		Annotations: &mcp.ToolAnnotations{
			Title:           t.title,
			ReadOnlyHint:    true,
			DestructiveHint: new(false),
			IdempotentHint:  t.idempotent,
			OpenWorldHint:   new(false),
		},
	}
	if t.schema != nil {
		definition.InputSchema = t.schema
	}
	mcp.AddTool(s.mcp, definition, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := call(in)
		if err != nil {
			return nil, nil, s.failure(ctx, t.name, err)
		}
		text, ok := out.(string)
		if !ok {
			encoded, err := json.Marshal(out)
			if err != nil {
				return nil, nil, s.failure(ctx, t.name, err)
			}
			text = string(encoded)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	})
}

type problem string

func (p problem) Error() string {
	return string(p)
}

func (s *Server) failure(ctx context.Context, name string, err error) error {
	if p, ok := errors.AsType[problem](err); ok {
		return p
	}
	if p, ok := errors.AsType[setup.LicenseProblem](err); ok {
		return p
	}
	s.l.ErrorContext(ctx, "setup MCP tool failed",
		"tool", name,
		"error", err,
	)
	return errors.New("internal error")
}

func draftSchema() (*jsonschema.Schema, error) {
	schema, err := jsonschema.For[setup.Draft](nil)
	if err != nil {
		return nil, err
	}
	variables := &jsonschema.Schema{
		Type:                 "object",
		Description:          "Settings by name; an empty value is unset, and a setting left unset takes its default. A secret may be given as its _FILE twin instead, naming a file that holds it, where the output is a Compose .env (local, and manual with Compose). build_files generates the secrets the draft needs and leaves unset.",
		Properties:           map[string]*jsonschema.Schema{},
		AdditionalProperties: &jsonschema.Schema{Type: "string"},
	}
	for _, setting := range setup.Settings() {
		variables.Properties[setting.Name] = &jsonschema.Schema{Type: "string", Description: describe(setting)}
	}
	if _, ok := schema.Properties["variables"]; !ok {
		return nil, errors.New("the draft has no variables")
	}
	schema.Properties["variables"] = variables
	return schema, nil
}

func describe(s setup.Setting) string {
	if s.Name == "EMAILAUTHN_MODE" {
		return "Set by the draft's mode; ignored here."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s. %s", s.Title, s.Meaning)
	switch s.Need {
	case setup.NeedRequired:
		b.WriteString(" Required.")
	case setup.NeedRequiredOutsideLocalMode:
		b.WriteString(" Required in production.")
	}
	if s.Provider != "" {
		fmt.Fprintf(&b, " Only with EMAILAUTHN_SYSTEM_EMAIL_KIND=%s.", s.Provider)
	}
	if len(s.Options) > 0 {
		fmt.Fprintf(&b, " One of: %s.", strings.Join(s.Options, ", "))
	}
	if s.Default != "" {
		fmt.Fprintf(&b, " Default: `%s`.", s.Default)
	}
	if s.Example != "" {
		fmt.Fprintf(&b, " Example: `%s`.", s.Example)
	}
	if s.Generate != "" {
		fmt.Fprintf(&b, " `%s` makes one.", s.Generate)
	}
	if s.Secret {
		b.WriteString(" A secret.")
	}
	return b.String()
}
