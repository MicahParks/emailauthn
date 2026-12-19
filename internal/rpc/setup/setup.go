package setup

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	setupv1 "github.com/MicahParks/emailauthn/gen/emailauthn/setup/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/setup/v1/setupv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/httpapi"
	builder "github.com/MicahParks/emailauthn/internal/setup"
	"github.com/MicahParks/emailauthn/internal/setupmcp"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type Server struct {
	Setup *builder.Service
}

var _ setupv1connect.SetupServiceHandler = (*Server)(nil)

type Options struct {
	Version string
	Commit  string
	Web     fs.FS
	Hosts   []string
	Token   string
}

func Handler(l *slog.Logger, service *builder.Service, o Options) (http.Handler, error) {
	tools, err := setupmcp.New(l, service)
	if err != nil {
		return nil, err
	}
	return httpapi.Setup(httpapi.SetupOptions{
		Logger:  l,
		Version: o.Version,
		Commit:  o.Commit,
		Web:     o.Web,
		Hosts:   o.Hosts,
		Token:   o.Token,
		Register: func(server *connect.Server) {
			setupv1connect.RegisterSetupServiceHandler(server, &Server{Setup: service})
		},
		MCP: tools.Handler(),
	})
}

func (s *Server) GetSetup(_ context.Context, _ *setupv1.GetSetupRequest) (*setupv1.GetSetupResponse, error) {
	d := s.Setup.Describe()
	settings := make([]*setupv1.Setting, len(d.Settings))
	for i, setting := range d.Settings {
		settings[i] = settingTo(setting)
	}
	licenses := make([]*setupv1.LicenseOption, len(d.Licenses))
	for i, option := range d.Licenses {
		licenses[i] = setupv1.LicenseOption_builder{
			License:     licenseTo(option.License),
			Title:       optional(option.Title),
			TextTitle:   optional(option.TextTitle),
			TextId:      optional(option.TextID),
			Summary:     optional(option.Summary),
			Points:      option.Points,
			KeyRequired: proto.Bool(option.KeyRequired),
			BuyUri:      optional(option.BuyURI),
		}.Build()
	}
	targets := make([]*setupv1.Target, len(d.Targets))
	for i, target := range d.Targets {
		targets[i] = setupv1.Target_builder{
			Kind:    wire.EnumOf[setupv1.TargetKind](string(target.Kind)).Enum(),
			Title:   optional(target.Title),
			Summary: optional(target.Summary),
			Paths:   target.Paths,
		}.Build()
	}
	return setupv1.GetSetupResponse_builder{
		Version:      optional(d.Version),
		Image:        optional(d.Image),
		Settings:     settings,
		Licenses:     licenses,
		Targets:      targets,
		Draft:        draftTo(d.Draft),
		LoadedFrom:   optional(d.LoadedFrom),
		Ignored:      d.Ignored,
		Today:        optional(d.Today),
		TrialLastDay: optional(d.TrialLastDay),
	}.Build(), nil
}

func (s *Server) ValidateDraft(_ context.Context, req *setupv1.ValidateDraftRequest) (*setupv1.ValidateDraftResponse, error) {
	return setupv1.ValidateDraftResponse_builder{Problems: problemsTo(s.Setup.Validate(draftFrom(req.GetDraft())))}.Build(), nil
}

func (s *Server) VerifyLicenseKey(_ context.Context, req *setupv1.VerifyLicenseKeyRequest) (*setupv1.VerifyLicenseKeyResponse, error) {
	key := strings.TrimSpace(req.GetLicenseKey())
	if key == "" {
		return nil, apierr.InvalidArgument("license_key is required: the whole key, from EMAILAUTHN-1. to its end")
	}
	report, err := s.Setup.VerifyKey(key)
	if err != nil {
		return nil, err
	}
	return setupv1.VerifyLicenseKeyResponse_builder{
		State:   wire.EnumOf[setupv1.LicenseKeyState](string(report.State)).Enum(),
		License: report.License,
		Problem: optional(report.Problem()),
	}.Build(), nil
}

func (s *Server) BuildFiles(_ context.Context, req *setupv1.BuildFilesRequest) (*setupv1.BuildFilesResponse, error) {
	build, err := s.Setup.Build(draftFrom(req.GetDraft()))
	if err != nil {
		return nil, err
	}
	if len(build.Problems) > 0 {
		return setupv1.BuildFilesResponse_builder{Problems: problemsTo(build.Problems)}.Build(), nil
	}
	files := make([]*setupv1.File, len(build.Files))
	for i, file := range build.Files {
		files[i] = setupv1.File_builder{
			Path:        proto.String(file.Path),
			Content:     proto.String(file.Content),
			Secret:      proto.Bool(file.Secret),
			Description: optional(file.Description),
		}.Build()
	}
	variables := make([]*setupv1.Value, len(build.Variables))
	for i, value := range build.Variables {
		variables[i] = setupv1.Value_builder{
			Name:      proto.String(value.Name),
			Value:     proto.String(value.Value),
			Secret:    proto.Bool(value.Secret),
			Generated: proto.Bool(value.Generated),
			Pending:   proto.Bool(value.Pending),
			Generate:  optional(value.Generate),
			File:      optional(value.File),
		}.Build()
	}
	steps := make([]*setupv1.Step, len(build.Steps))
	for i, step := range build.Steps {
		steps[i] = setupv1.Step_builder{
			Title:    optional(step.Title),
			Text:     optional(step.Text),
			Commands: step.Commands,
		}.Build()
	}
	return setupv1.BuildFilesResponse_builder{
		Files:          files,
		Variables:      variables,
		Steps:          steps,
		Archive:        build.Archive,
		ArchiveName:    optional(build.ArchiveName),
		BootstrapToken: optional(build.BootstrapToken),
	}.Build(), nil
}

func settingTo(s builder.Setting) *setupv1.Setting {
	return setupv1.Setting_builder{
		Name:         proto.String(s.Name),
		Section:      wire.EnumOf[setupv1.Section](string(s.Section)).Enum(),
		Title:        optional(s.Title),
		Meaning:      optional(s.Meaning),
		Secret:       proto.Bool(s.Secret),
		Need:         wire.EnumOf[setupv1.Need](string(s.Need)).Enum(),
		DefaultValue: optional(s.Default),
		Options:      s.Options,
		Example:      optional(s.Example),
		Generate:     optional(s.Generate),
		Provider:     optional(s.Provider),
	}.Build()
}

func problemsTo(problems []builder.Problem) []*setupv1.Problem {
	out := make([]*setupv1.Problem, len(problems))
	for i, problem := range problems {
		out[i] = setupv1.Problem_builder{Field: optional(problem.Field), Text: proto.String(problem.Text)}.Build()
	}
	return out
}

func licenseTo(l builder.License) *setupv1.License {
	return wire.EnumOf[setupv1.License](strings.ReplaceAll(string(l), "-", "_")).Enum()
}

func draftFrom(d *setupv1.Draft) builder.Draft {
	targets := make([]builder.TargetKind, len(d.GetTargets()))
	for i, kind := range d.GetTargets() {
		targets[i] = builder.TargetKind(text(kind))
	}
	variables := make(map[string]string, len(d.GetVariables()))
	for name, value := range d.GetVariables() {
		variables[name] = value
	}
	return builder.Draft{
		Mode:             builder.Mode(text(d.GetMode())),
		Path:             builder.Path(text(d.GetPath())),
		Runtime:          builder.Runtime(text(d.GetRuntime())),
		TLS:              builder.TLS(text(d.GetTls())),
		Database:         builder.Database(text(d.GetDatabase())),
		Targets:          targets,
		Variables:        variables,
		PostgresPassword: d.GetPostgresPassword(),
		BootstrapToken:   d.GetBootstrapToken(),
	}
}

func draftTo(d builder.Draft) *setupv1.Draft {
	targets := make([]setupv1.TargetKind, len(d.Targets))
	for i, kind := range d.Targets {
		targets[i] = wire.EnumOf[setupv1.TargetKind](string(kind))
	}
	return setupv1.Draft_builder{
		Mode:             enum[setupv1.Mode](string(d.Mode)),
		Path:             enum[setupv1.Path](string(d.Path)),
		Runtime:          enum[setupv1.Runtime](string(d.Runtime)),
		Tls:              enum[setupv1.Tls](string(d.TLS)),
		Database:         enum[setupv1.DatabaseChoice](string(d.Database)),
		Targets:          targets,
		Variables:        d.Variables,
		PostgresPassword: optional(d.PostgresPassword),
		BootstrapToken:   proto.Bool(d.BootstrapToken),
	}.Build()
}

type protoEnum interface {
	~int32
	Descriptor() protoreflect.EnumDescriptor
	Number() protoreflect.EnumNumber
}

func text[E protoEnum](e E) string {
	if t := wire.EnumText(e); t != "" || e == 0 {
		return t
	}
	return strconv.Itoa(int(e))
}

func enum[E protoEnum](t string) *E {
	if t == "" {
		return nil
	}
	e := wire.EnumOf[E](t)
	return &e
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
