package setup

import (
	"crypto/ed25519"
	"time"

	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
	"github.com/MicahParks/emailauthn/selfhost"
)

type Mode string

const (
	ModeLocal      Mode = "local"
	ModeProduction Mode = "production"
)

type Path string

const (
	PathManual Path = "manual"
	PathIaC    Path = "iac"
)

type Runtime string

const (
	RuntimeCompose Runtime = "compose"
	RuntimeSystemd Runtime = "systemd"
)

type TLS string

const (
	TLSProxy TLS = "proxy"
	TLSCaddy TLS = "caddy"
)

type Database string

const (
	DatabaseCompose  Database = "compose"
	DatabaseExternal Database = "external"
)

type TargetKind string

const (
	TargetCompose   TargetKind = "compose"
	TargetSystemd   TargetKind = "systemd"
	TargetHelm      TargetKind = "helm"
	TargetKustomize TargetKind = "kustomize"
	TargetRender    TargetKind = "render"
	TargetFly       TargetKind = "fly"
	TargetCloudRun  TargetKind = "cloud_run"
)

type Draft struct {
	Mode             Mode              `json:"mode" jsonschema:"local (local mode on this machine: every email is logged, none is sent) or production (an instance that sends email: production or staging)"`
	Path             Path              `json:"path,omitempty" jsonschema:"production only. manual: a complete .env with generated secrets and the files that run it. iac: the variables with each secret marked, and only the deployment files named in targets"`
	Runtime          Runtime           `json:"runtime,omitempty" jsonschema:"the manual path only. compose (Docker Compose, the default) or systemd (the Linux binary under systemd)"`
	TLS              TLS               `json:"tls,omitempty" jsonschema:"production only. proxy (a reverse proxy or load balancer the user already runs, the default) or caddy (Caddy with Let's Encrypt certificates: in the Compose file, or a Caddyfile)"`
	Database         Database          `json:"database,omitempty" jsonschema:"production only. compose (PostgreSQL 18 in the Compose file) or external (a PostgreSQL the user runs, named by EMAILAUTHN_DATABASE_URL)"`
	Targets          []TargetKind      `json:"targets,omitempty" jsonschema:"the iac path only: the deployment files to build, any of compose, systemd, helm, kustomize, render, fly, cloud_run. Ask the user; never add one unasked. Empty builds the variables alone"`
	Variables        map[string]string `json:"variables,omitempty" jsonschema:"settings by name, such as EMAILAUTHN_PUBLIC_URL, from get_setup; an empty value is unset. The license is its three variables, as choose_license returns them"`
	PostgresPassword string            `json:"postgres_password,omitempty" jsonschema:"the password of the Compose file's PostgreSQL; empty generates one"`
	BootstrapToken   bool              `json:"bootstrap_token,omitempty" jsonschema:"generate a bootstrap token, set its SHA-256, and build the starter Terraform file that creates the first project"`
}

type Problem struct {
	Field string `json:"field"`
	Text  string `json:"text"`
}

type File struct {
	Path        string `json:"path"`
	Content     string `json:"content"`
	Secret      bool   `json:"secret,omitempty"`
	Description string `json:"description"`
}

type Value struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Secret    bool   `json:"secret,omitempty"`
	Generated bool   `json:"generated,omitempty"`
	Pending   bool   `json:"pending,omitempty"`
	Generate  string `json:"generate,omitempty"`
	File      string `json:"file,omitempty"`
}

type Step struct {
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Commands []string `json:"commands,omitempty"`
}

type Build struct {
	Problems       []Problem `json:"problems,omitempty"`
	Files          []File    `json:"files,omitempty"`
	Variables      []Value   `json:"variables,omitempty"`
	Steps          []Step    `json:"steps,omitempty"`
	Archive        []byte    `json:"-"`
	ArchiveName    string    `json:"-"`
	BootstrapToken string    `json:"bootstrap_token,omitempty"`
}

type Target struct {
	Kind    TargetKind `json:"kind"`
	Title   string     `json:"title"`
	Summary string     `json:"summary"`
	Paths   []string   `json:"paths"`
}

type Description struct {
	Version      string          `json:"version"`
	Image        string          `json:"image"`
	Settings     []Setting       `json:"settings"`
	Licenses     []LicenseOption `json:"licenses"`
	Targets      []Target        `json:"targets"`
	Draft        Draft           `json:"draft"`
	LoadedFrom   string          `json:"loaded_from,omitempty"`
	Ignored      []string        `json:"ignored,omitempty"`
	Today        string          `json:"today"`
	TrialLastDay string          `json:"trial_last_day,omitempty"`
}

type Loaded struct {
	From    string
	Draft   Draft
	Ignored []string
}

type Options struct {
	Version          string
	Loaded           *Loaded
	LicensePublicKey ed25519.PublicKey
	Released         time.Time
	Revoked          []string
	Now              func() time.Time
}

type Service struct {
	version   string
	image     string
	loaded    *Loaded
	publicKey ed25519.PublicKey
	released  time.Time
	revoked   []string
	now       func() time.Time
	secrets   generator
}

func New(o Options) *Service {
	if o.Version == "" {
		o.Version = selfhost.Version()
	}
	s := &Service{
		version:   o.Version,
		image:     imageName + ":" + o.Version,
		loaded:    o.Loaded,
		publicKey: o.LicensePublicKey,
		released:  o.Released,
		revoked:   o.Revoked,
		now:       o.Now,
		secrets:   random{},
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.released.IsZero() {
		s.released = license.Released()
	}
	return s
}

func (s *Service) Today() string {
	return s.now().UTC().Format(time.DateOnly)
}

func (s *Service) Describe() Description {
	d := Description{
		Version:  s.version,
		Image:    s.image,
		Settings: Settings(),
		Licenses: LicenseOptions(),
		Targets:  Targets(),
		Draft:    Draft{Variables: map[string]string{}},
		Today:    s.Today(),
	}
	if s.loaded != nil {
		d.Draft = s.loaded.Draft
		d.LoadedFrom = s.loaded.From
		d.Ignored = s.loaded.Ignored
	}
	start := d.Today
	if v := d.Draft.Variables; v[licenseFree] == string(license.FreeTrial) && v[licenseKey] == "" && v[licenseKey+config.FileSuffix] == "" && v[licenseTrialStart] != "" {
		start = v[licenseTrialStart]
	}
	if t, ok := s.trial(start); ok {
		d.TrialLastDay = t.lastDay
	}
	return d
}
