package setup

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/MicahParks/emailauthn/selfhost"
)

//go:embed terraform/main.tf
var starterTerraform string

const (
	exampleHost      = "auth.example.com"
	exampleTLSSecret = "auth-example-com-tls"
	latestImage      = imageName + ":latest"
	credentialsDir   = "/etc/emailauthn/credentials"
	kubernetesMount  = "/run/secrets/emailauthn"
	cloudRunMount    = "/secrets"
	listenName       = "EMAILAUTHN_LISTEN"
	loopbackListen   = "127.0.0.1:8080"
	goMemoryLimit    = "GOMEMLIMIT"
	overlayDir       = "kubernetes/overlays/production"

	composePath   = "compose.yaml"
	dotenvPath    = ".env"
	caddyfilePath = "Caddyfile"
	variablesPath = "variables.env"
	secretsPath   = "secrets.env"
	readmePath    = "README.md"
	terraformPath = "terraform/main.tf"
	providerPath  = "terraform/provider.env"
)

func Targets() []Target {
	return []Target{
		{Kind: TargetCompose, Title: "Docker Compose", Summary: "One server: the image beside PostgreSQL 18, or beside a PostgreSQL you run.", Paths: []string{"compose/compose.yaml"}},
		{Kind: TargetSystemd, Title: "systemd", Summary: "The Linux binary as a hardened service, with each secret a systemd credential.", Paths: []string{"systemd/emailauthn.service", "systemd/emailauthn.env", "systemd/credentials.conf"}},
		{Kind: TargetHelm, Title: "Helm", Summary: "The chart at this version and your values; secrets come from a Secret you create.", Paths: []string{"helm/values.yaml", "helm/emailauthn/"}},
		{Kind: TargetKustomize, Title: "Kustomize", Summary: "A base and a production overlay; secrets come from a Secret you create.", Paths: []string{"kubernetes/base/", overlayDir + "/"}},
		{Kind: TargetRender, Title: "Render", Summary: "A Blueprint: the image as a web service, and a Render Postgres unless you name a database.", Paths: []string{"render/render.yaml"}},
		{Kind: TargetFly, Title: "Fly.io", Summary: "A fly.toml for the image on Fly Machines; secrets are set with flyctl.", Paths: []string{"fly/fly.toml"}},
		{Kind: TargetCloudRun, Title: "Google Cloud Run", Summary: "A service file that mounts each secret from Secret Manager.", Paths: []string{"cloudrun/service.yaml"}},
	}
}

type builder struct {
	*plan
	files []File
	err   error
}

func (b *builder) fail(err error) {
	if b.err == nil && err != nil {
		b.err = err
	}
}

func (b *builder) template(name string) string {
	text, err := fs.ReadFile(selfhost.Files, name)
	b.fail(err)
	return string(text)
}

func (b *builder) add(name, content string, secret bool, description string) {
	b.files = append(b.files, File{Path: name, Content: content, Secret: secret, Description: description})
}

func (b *builder) doc(name string) *doc {
	return parseDoc(name, b.template(name))
}

func (b *builder) nonSecret(target TargetKind) []entry {
	var entries []entry
	for _, value := range b.values {
		if value.Secret {
			continue
		}
		e := entry{name: value.Name, value: value.Value}
		if value.Name == clientIPHeader {
			switch target {
			case TargetFly:
				e.value = "Fly-Client-IP"
			case TargetRender:
				e.value = "CF-Connecting-IP"
			}
		}
		entries = append(entries, e)
	}
	return entries
}

func (p *plan) secretValues() []Value {
	var secrets []Value
	for _, value := range p.values {
		if value.Secret {
			secrets = append(secrets, value)
		}
	}
	return secrets
}

func (b *builder) holdsSecret() bool {
	return b.postgres != nil || len(b.secretValues()) > 0
}

func builtIn(name string) bool {
	return name == databaseURL || name == encryptionKeys
}

func (p *plan) extraSecrets() []Value {
	return slices.DeleteFunc(p.secretValues(), func(v Value) bool {
		return builtIn(v.Name)
	})
}

func (b *builder) all() []entry {
	entries := make([]entry, 0, len(b.values)+1)
	for _, value := range b.values {
		entries = append(entries, entry{name: value.Name, value: value.Value})
	}
	if b.postgres != nil {
		entries = append(entries, entry{name: b.postgres.Name, value: b.postgres.Value})
	}
	return entries
}

func (b *builder) build() ([]File, error) {
	switch {
	case b.local():
		b.compose("")
		b.add(dotenvPath, renderEnv("", append([]entry{{name: modeName, value: "local"}}, b.all()...), envStyle{
			header: fmt.Sprintf("EmailAuthn %s in local mode, built by `emailauthn setup`. Every email is written to the log and none is sent. After a change, run `docker compose up -d`.", b.s.version),
		}), b.holdsSecret(), "Local mode's settings. Compose reads it from the directory compose.yaml is in.")
	case b.manual() && b.has(TargetCompose):
		b.compose("")
		b.add(dotenvPath, renderEnv(b.template(".env.example"), b.all(), envStyle{
			header: fmt.Sprintf("The configuration of EmailAuthn %s at %s, built by `emailauthn setup`. It holds secrets: keep it mode 0600 and out of git. After a change, run `docker compose up -d`. To see every problem at once: `docker compose run --rm emailauthn check`.", b.s.version, b.get(publicURL)),
		}), true, "Every setting, secrets included. Compose reads it from the directory compose.yaml is in: mode 0600, never in git.")
	case b.manual():
		b.systemd("")
		for _, value := range b.secretValues() {
			b.add("credentials/"+value.File, value.Value, true, fmt.Sprintf("%s, for %s/%s: mode 0600.", value.Name, credentialsDir, value.File))
		}
	case b.iac():
		b.variables()
		for _, kind := range b.outputs {
			switch kind {
			case TargetCompose:
				b.compose("compose/")
			case TargetSystemd:
				b.systemd("systemd/")
			case TargetHelm:
				b.helm()
			case TargetKustomize:
				b.kustomize()
			case TargetRender:
				b.render()
			case TargetFly:
				b.fly()
			case TargetCloudRun:
				b.cloudRun()
			}
		}
	}
	if b.token != "" {
		b.add(terraformPath, starterTerraform, false, "A starter Terraform file: one project with its sign-in policy, email provider, secret key, OpenID Connect client, and webhook.")
		b.add(providerPath, renderEnv("", []entry{
			{name: "EMAILAUTHN_ENDPOINT", value: strings.TrimSuffix(b.get(publicURL), "/") + "/api"},
			{name: "EMAILAUTHN_TOKEN", value: b.token},
		}, envStyle{header: "What the Terraform provider reads from its environment. EMAILAUTHN_TOKEN is the bootstrap token, which acts as an instance admin: keep this file mode 0600 and out of git, and delete it once Terraform has run."}), true, "The Terraform provider's endpoint and the bootstrap token: mode 0600, never in git.")
	}
	return b.files, b.err
}

func (b *builder) compose(dir string) {
	d := b.doc(composePath)
	b.fail(d.replace(latestImage, b.s.image))
	if !b.local() {
		b.fail(d.remove("services", "emailauthn", "environment", "EMAILAUTHN_MODE"))
		b.fail(d.remove("services", "emailauthn", "environment", publicURL))
	}
	description := "The image at this version beside PostgreSQL 18, which publishes no port."
	if !b.composeDatabase() {
		description = "The image at this version, for the PostgreSQL that EMAILAUTHN_DATABASE_URL names."
		b.fail(d.remove("services", "postgres"))
		b.fail(d.remove("services", "emailauthn", "depends_on"))
		b.fail(d.remove("services", "emailauthn", "environment"))
		b.fail(d.remove("volumes"))
	}
	if b.caddy() {
		description += " Caddy terminates TLS on ports 80 and 443."
		overlay := b.doc("proxy/compose.caddy.yaml")
		service, serviceEnd, err := overlay.find("services", "caddy")
		b.fail(err)
		volumes, err := overlay.body("volumes")
		b.fail(err)
		b.fail(d.remove("services", "emailauthn", "ports"))
		_, end, err := d.find("services")
		b.fail(err)
		if b.err != nil {
			return
		}
		d.splice(end, end, overlay.lines[service:serviceEnd])
		if _, end, err := d.find("volumes"); err == nil {
			d.splice(end, end, volumes)
		} else {
			d.lines = append(d.lines, append([]string{"volumes:"}, volumes...)...)
		}
	}
	b.add(dir+composePath, d.String(), false, description)
	if b.caddy() {
		b.caddyfile(dir, "emailauthn:8080")
	}
}

func (b *builder) caddyfile(dir, upstream string) {
	d := b.doc("proxy/Caddyfile")
	b.fail(d.replace(exampleHost, b.host()))
	b.fail(d.replace(loopbackListen, upstream))
	b.add(dir+caddyfilePath, d.String(), false, fmt.Sprintf("Caddy's configuration: TLS for %s with a certificate from Let's Encrypt, forwarded to the server.", b.host()))
}

func (b *builder) systemd(dir string) {
	b.add(dir+"emailauthn.service", b.template("systemd/emailauthn.service"), false, "The systemd unit, for /etc/systemd/system/emailauthn.service. It reads the database URL and the encryption keys as credentials.")
	entries := b.nonSecret(TargetSystemd)
	if !b.given(listenName) {
		entries = append(entries, entry{name: listenName, value: loopbackListen})
	}
	b.add(dir+"emailauthn.env", renderEnv(b.template("systemd/emailauthn.env"), entries, envStyle{}), false, "The settings that are not secret, for /etc/emailauthn/emailauthn.env.")
	if extra := b.extraSecrets(); len(extra) > 0 {
		template := b.template("systemd/credentials.conf")
		lines := []string{}
		for line := range strings.SplitSeq(template, "\n") {
			if !strings.HasPrefix(line, "# ") {
				break
			}
			lines = append(lines, line)
		}
		lines = append(lines, "[Service]")
		for _, value := range extra {
			lines = append(lines,
				fmt.Sprintf("LoadCredential=%s:%s/%s", value.File, credentialsDir, value.File),
				fmt.Sprintf("Environment=%s_FILE=%%d/%s", value.Name, value.File),
			)
		}
		b.add(dir+"credentials.conf", strings.Join(lines, "\n")+"\n", false, "The unit's drop-in, for /etc/systemd/system/emailauthn.service.d/credentials.conf: it names the credential file of every other secret.")
	}
	if b.caddy() {
		b.caddyfile(dir, loopbackListen)
	}
}

func (b *builder) variables() {
	settings := settingsByName()
	b.add(variablesPath, renderEnv("", b.nonSecret(""), envStyle{
		header: fmt.Sprintf("The settings of EmailAuthn %s at %s that are not secret, built by `emailauthn setup`. Every secret is in secrets.env.", b.s.version, b.get(publicURL)),
	}), false, "Every setting that is not a secret, as environment variables.")
	secrets := b.secretValues()
	if b.postgres != nil {
		secrets = append(secrets, *b.postgres)
	}
	entries := make([]entry, len(secrets))
	for i, value := range secrets {
		note := settings[value.Name].Meaning
		if value.Name == postgresPassword {
			note = "The password of the PostgreSQL in the Compose file, which keeps the one it was created with."
		}
		switch {
		case value.Pending:
			note += " Required, and not set here: supply it from your secrets manager."
		case value.Generated:
			note += fmt.Sprintf(" Generated by setup, and in this file alone: `%s` makes another.", value.Generate)
		}
		entries[i] = entry{name: value.Name, value: value.Value, note: note}
	}
	b.add(secretsPath, renderEnv("", entries, envStyle{
		header: "Every secret of this instance. Store each in your secrets manager, then delete this file: never commit it. The deployment files name these and hold none of them.",
	}), true, "Every secret, the generated ones with their values: store each in your secrets manager, then delete the file.")
}

func (b *builder) helm() {
	d := b.doc("helm/production-values.yaml")
	var env, files []string
	logging := []string{}
	for _, e := range b.nonSecret(TargetHelm) {
		switch e.name {
		case publicURL:
			b.fail(d.setScalar(yamlString(e.value), "publicUrl"))
		case admins:
			var list []string
			for address := range strings.SplitSeq(e.value, ",") {
				list = append(list, "- "+yamlString(strings.TrimSpace(address)))
			}
			start, end, err := d.find("admins")
			b.fail(err)
			if err == nil {
				d.setBody(start, end, list, "[]")
			}
		case licenseFree, licenseTrialStart:
		case clientIPHeader:
			b.fail(d.setScalar(yamlString(e.value), "clientIpHeader"))
		case logLevel:
			logging = append(logging, "  level: "+yamlString(e.value))
		case logFormat:
			logging = append(logging, "  format: "+yamlString(e.value))
		default:
			env = append(env, e.name+": "+strconv.Quote(e.value))
		}
	}
	license := []string{"free: " + strconv.Quote(b.get(licenseFree))}
	if start := b.get(licenseTrialStart); start != "" {
		license = append(license, "trialStart: "+strconv.Quote(start))
	}
	for _, value := range b.extraSecrets() {
		files = append(files, value.Name+": "+value.File)
	}
	for _, block := range []struct {
		path  []string
		body  []string
		empty string
	}{
		{path: []string{"license"}, body: license},
		{path: []string{"env"}, body: env, empty: "{}"},
		{path: []string{"secret", "files"}, body: files, empty: "{}"},
	} {
		start, end, err := d.find(block.path...)
		b.fail(err)
		if err == nil {
			d.setBody(start, end, block.body, block.empty)
		}
	}
	b.fail(d.setScalar(tlsSecret(b.host()), "ingress", "tlsSecretName"))
	if len(logging) > 0 {
		if _, end, err := d.find("clientIpHeader"); err == nil {
			d.splice(end, end, append([]string{"", "log:"}, logging...))
		}
	}
	b.add("helm/values.yaml", d.String(), false, "Your values for the chart. The Secret emailauthn, which you create, holds every secret.")
	b.fail(fs.WalkDir(selfhost.Files, "helm/emailauthn", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		b.add(name, b.template(name), false, "The chart at this version.")
		return nil
	}))
}

func tlsSecret(host string) string {
	return strings.ReplaceAll(host, ".", "-") + "-tls"
}

func (b *builder) kustomize() {
	base, err := fs.ReadDir(selfhost.Files, "kubernetes/base")
	b.fail(err)
	for _, file := range base {
		name := path.Join("kubernetes/base", file.Name())
		b.add(name, b.template(name), false, "The base: the Deployment, its Service, ServiceAccount, and PodDisruptionBudget.")
	}
	kustomization := b.doc(overlayDir + "/kustomization.yaml")
	b.fail(kustomization.replace("newTag: latest", "newTag: "+strconv.Quote(b.s.version)))
	b.add(kustomization.path, kustomization.String(), false, "The production overlay: this version's image, two replicas, and the settings below.")
	entries := b.nonSecret(TargetKustomize)
	for _, value := range b.extraSecrets() {
		entries = append(entries, entry{name: value.Name + "_FILE", value: kubernetesMount + "/" + value.File})
	}
	name := overlayDir + "/emailauthn.env"
	b.add(name, renderEnv(b.template(name), entries, envStyle{raw: true}), false, "The settings that are not secret, and the file each other secret is read from in the Secret emailauthn.")
	for _, route := range []string{"ingress.yaml", "httproute.yaml"} {
		d := b.doc(overlayDir + "/" + route)
		b.fail(d.replace(exampleHost, b.host()))
		if route == "ingress.yaml" {
			b.fail(d.replace(exampleTLSSecret, tlsSecret(b.host())))
		}
		b.add(d.path, d.String(), false, "How traffic reaches the Service: the overlay uses the Ingress, or the HTTPRoute with Gateway API.")
	}
}

func (b *builder) render() {
	d := b.doc("render/render.yaml")
	b.fail(d.replace(latestImage, b.s.image))
	var env []string
	database := false
	for _, value := range b.values {
		switch {
		case value.Name == databaseURL && value.Pending:
			database = true
			env = append(env, "- key: "+value.Name, "  fromDatabase:", "    name: emailauthn-postgres", "    property: connectionString")
		case value.Secret:
			env = append(env, "- key: "+value.Name, "  sync: false")
		}
	}
	for _, e := range b.nonSecret(TargetRender) {
		env = append(env, "- key: "+e.name, "  value: "+strconv.Quote(e.value))
	}
	start, end, err := d.unique("envVars")
	b.fail(err)
	if err == nil {
		limit, err := d.entry(start, end, goMemoryLimit)
		b.fail(err)
		d.setBody(start, end, append(env, limit...), "[]")
	}
	description := "A Blueprint: the image as a web service. Render asks for each secret when you create it."
	if database {
		description = "A Blueprint: the image as a web service, and a Render Postgres 18 whose URL it wires in. Render asks for each secret when you create it."
	} else {
		b.fail(d.remove("databases"))
	}
	b.add(d.path, d.String(), false, description)
}

func (b *builder) fly() {
	d := b.doc("fly/fly.toml")
	b.fail(d.replace(latestImage, b.s.image))
	start := slices.Index(d.lines, "[env]")
	if start < 0 {
		b.fail(fmt.Errorf("%s: no [env]", d.path))
		return
	}
	end := start + 1
	for end < len(d.lines) && !blank(d.lines[end]) {
		end++
	}
	var env []string
	for _, e := range b.nonSecret(TargetFly) {
		env = append(env, e.name+" = "+strconv.Quote(e.value))
	}
	limit, err := d.entry(start, end, goMemoryLimit)
	b.fail(err)
	d.splice(start+1, end, indented(2, append(env, limit...)))
	b.add(d.path, d.String(), false, "The app's configuration for Fly Machines. Secrets are set with `fly secrets set`, and are not in it.")
}

func (b *builder) cloudRun() {
	d := b.doc("cloudrun/service.yaml")
	b.fail(d.replace(latestImage, b.s.image))
	var env, mounts, volumes []string
	for _, e := range b.nonSecret(TargetCloudRun) {
		env = append(env, "- name: "+e.name, "  value: "+strconv.Quote(e.value))
	}
	for _, value := range b.secretValues() {
		env = append(env, "- name: "+value.Name+"_FILE", "  value: "+path.Join(cloudRunMount, value.File, "value"))
		mounts = append(mounts, "- name: "+value.File, "  mountPath: "+path.Join(cloudRunMount, value.File))
		volumes = append(volumes, "- name: "+value.File, "  secret:", "    secretName: emailauthn-"+value.File, "    items:", "      - key: latest", "        path: value")
	}
	start, end, err := d.unique("env")
	b.fail(err)
	if err == nil {
		limit, err := d.entry(start, end, goMemoryLimit)
		b.fail(err)
		env = append(env, limit...)
	}
	for _, block := range []struct {
		key  string
		body []string
	}{
		{key: "env", body: env},
		{key: "volumeMounts", body: mounts},
		{key: "volumes", body: volumes},
	} {
		start, end, err := d.unique(block.key)
		b.fail(err)
		if err == nil {
			d.setBody(start, end, block.body, "[]")
		}
	}
	b.add(d.path, d.String(), false, "The Cloud Run service: it mounts each secret from Secret Manager as a file. Replace PROJECT and REGION with yours.")
}

func zipFiles(files []File) ([]byte, error) {
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	for _, file := range files {
		header := &zip.FileHeader{Name: file.Path, Method: zip.Deflate}
		header.SetMode(0o644)
		if file.Secret {
			header.SetMode(0o600)
		}
		entry, err := w.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write([]byte(file.Content)); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
