package selfhost

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MicahParks/emailauthn/internal/config"
)

var variableName = regexp.MustCompile(`EMAILAUTHN_[A-Z0-9_]*[A-Z0-9]_?\*?`)

var docsPages = []string{
	"../docs/deploy.mdx",
	"../docs/deploy",
	"../docs/self-hosting/quickstart.mdx",
	"../docs/self-hosting/reverse-proxy.mdx",
}

func byName() map[string]config.Variable {
	m := make(map[string]config.Variable, len(config.Variables))
	for _, v := range config.Variables {
		m[v.Name] = v
	}
	return m
}

func required(v config.Variable) bool {
	return v.Need != config.Optional
}

func read(t *testing.T, paths ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, root := range paths {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || strings.HasSuffix(path, ".go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[path] = string(b)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestEveryNameIsAVariable(t *testing.T) {
	known := byName()
	seen := map[string]bool{}
	files := read(t, append([]string{"."}, docsPages...)...)
	if len(files) < 20 {
		t.Fatalf("read %d files; the deployment files or docs pages moved", len(files))
	}
	for path, text := range files {
		for i, line := range strings.Split(text, "\n") {
			for _, name := range variableName.FindAllString(line, -1) {
				if prefix, ok := strings.CutSuffix(strings.TrimSuffix(name, "*"), "_"); ok || strings.HasSuffix(name, "*") {
					if !slices.ContainsFunc(config.Variables, func(v config.Variable) bool { return strings.HasPrefix(v.Name, prefix+"_") }) {
						t.Errorf("%s:%d: %s is the prefix of no variable in config.Variables", path, i+1, name)
					}
					continue
				}
				if base, isFile := strings.CutSuffix(name, config.FileSuffix); isFile {
					v, ok := known[base]
					switch {
					case !ok:
						t.Errorf("%s:%d: %s names no variable in config.Variables", path, i+1, name)
					case !v.Secret:
						t.Errorf("%s:%d: %s is the file twin of %s, which is not a secret", path, i+1, name, base)
					}
					seen[base] = true
					continue
				}
				if _, ok := known[name]; !ok {
					t.Errorf("%s:%d: %s is not a variable in config.Variables", path, i+1, name)
				}
				seen[name] = true
			}
		}
	}
	for _, v := range config.Variables {
		if required(v) && !seen[v.Name] {
			t.Errorf("no deployment file sets the required %s", v.Name)
		}
	}
}

func TestEveryTargetSetsTheRequired(t *testing.T) {
	targets := map[string][]string{
		"Docker Compose":       {"compose.yaml", ".env.example"},
		"Helm":                 {"helm/emailauthn"},
		"Kustomize production": {"kubernetes/base", "kubernetes/overlays/production"},
		"Kustomize local":      {"kubernetes/base", "kubernetes/overlays/local"},
		"systemd":              {"systemd"},
		"Render":               {"render"},
		"Fly.io":               {"fly", "../docs/deploy/fly.mdx"},
		"Cloud Run":            {"cloudrun"},
	}
	oneOf := [][]string{
		{"EMAILAUTHN_LICENSE_FREE", "EMAILAUTHN_LICENSE_KEY"},
		{"EMAILAUTHN_SYSTEM_EMAIL_KIND", "EMAILAUTHN_MODE"},
	}
	for target, paths := range targets {
		t.Run(target, func(t *testing.T) {
			set := map[string]bool{}
			for _, text := range read(t, paths...) {
				for _, name := range variableName.FindAllString(text, -1) {
					set[strings.TrimSuffix(name, config.FileSuffix)] = true
				}
			}
			for _, v := range config.Variables {
				if required(v) && !set[v.Name] {
					t.Errorf("sets no %s", v.Name)
				}
			}
			for _, names := range oneOf {
				if !slices.ContainsFunc(names, func(n string) bool { return set[n] }) {
					t.Errorf("sets none of %s", strings.Join(names, ", "))
				}
			}
		})
	}
}

func TestSecretsAreFiles(t *testing.T) {
	known := byName()
	for path, text := range read(t, "kubernetes", "systemd", "cloudrun") {
		for _, name := range variableName.FindAllString(text, -1) {
			if known[name].Secret {
				t.Errorf("%s: sets the secret %s as a value; name its file in %s%s", path, name, name, config.FileSuffix)
			}
		}
	}
	schema, err := os.ReadFile("helm/emailauthn/values.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range config.Variables {
		if v.Secret && !strings.Contains(string(schema), `"`+v.Name+`"`) {
			t.Errorf("helm/emailauthn/values.schema.json does not refuse the secret %s in env", v.Name)
		}
	}
}

func TestMemoryLimitsReachGo(t *testing.T) {
	for path, limit := range map[string]string{
		"fly/fly.toml":                    `memory = "512mb"`,
		"render/render.yaml":              "plan: 0.5c-512mb",
		"cloudrun/service.yaml":           "memory: 512Mi",
		"kubernetes/base/deployment.yaml": "memory: 512Mi",
	} {
		text := read(t, path)[path]
		if !strings.Contains(text, limit) {
			t.Errorf("%s no longer sets %q: does GOMEMLIMIT still fit?", path, limit)
		}
		if !strings.Contains(text, "GOMEMLIMIT") {
			t.Errorf("%s limits the memory and sets no GOMEMLIMIT", path)
		}
	}
}

func TestHelmAndKustomizeAgree(t *testing.T) {
	files := read(t, "helm/emailauthn/templates", "kubernetes/base/deployment.yaml", "helm/emailauthn/values.yaml")
	helm := files["helm/emailauthn/templates/deployment.yaml"]
	helpers := files["helm/emailauthn/templates/_helpers.tpl"]
	kustomize := files["kubernetes/base/deployment.yaml"]
	between := func(text, from, to string) string {
		start := strings.Index(text, from)
		if start < 0 {
			t.Fatalf("no %q", from)
		}
		end := strings.Index(text[start:], to)
		if end < 0 {
			t.Fatalf("no %q after %q", to, from)
		}
		return text[start : start+end]
	}
	indent := func(text string, spaces int) string {
		pad := strings.Repeat(" ", spaces)
		return pad + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n"+pad) + "\n"
	}
	probes := between(helm, "          startupProbe:", "          resources:")
	if got := between(kustomize, "          startupProbe:", "          resources:"); got != probes {
		t.Errorf("kubernetes/base/deployment.yaml probes differently from the chart:\n%s\nchart:\n%s", got, probes)
	}
	define := func(name string) string {
		head := "{{- define \"" + name + "\" -}}"
		return between(helpers, head, "{{- end -}}")[len(head):]
	}
	shared := []string{
		"          volumeMounts:\n            - name: secrets\n              mountPath: /run/secrets/emailauthn\n              readOnly: true\n",
		"        - name: secrets\n          secret:\n",
		"            defaultMode: 0440\n",
		"            - name: http\n              containerPort: 8080\n",
	}
	for _, want := range shared {
		if !strings.Contains(helm, want) {
			t.Errorf("helm/emailauthn/templates/deployment.yaml lacks\n%s", want)
		}
	}
	shared = append(shared,
		"      securityContext:\n"+indent(define("emailauthn.podSecurityContext"), 8),
		"          securityContext:\n"+indent(define("emailauthn.containerSecurityContext"), 12),
	)
	for _, want := range shared {
		if !strings.Contains(kustomize, want) {
			t.Errorf("kubernetes/base/deployment.yaml lacks the chart's\n%s", want)
		}
	}
	secretFiles := regexp.MustCompile(`(?m)^    (EMAILAUTHN_[A-Z0-9_]+): ([-._a-z0-9]+)$`).FindAllStringSubmatch(files["helm/emailauthn/values.yaml"], -1)
	if len(secretFiles) == 0 {
		t.Fatal("helm/emailauthn/values.yaml lists no secret.files")
	}
	for _, f := range secretFiles {
		want := "            - name: " + f[1] + config.FileSuffix + "\n              value: /run/secrets/emailauthn/" + f[2] + "\n"
		if !strings.Contains(kustomize, want) {
			t.Errorf("kubernetes/base/deployment.yaml does not read %s from /run/secrets/emailauthn/%s, as the chart does", f[1], f[2])
		}
	}
}
