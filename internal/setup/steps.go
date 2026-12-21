package setup

import (
	"fmt"
	"strings"
)

const (
	checkCommand = "docker compose run --rm emailauthn check"
	appName      = "emailauthn-example"
)

func (p *plan) imagesStep() Step {
	return Step{
		Title: "No internet access on that machine?",
		Text:  "Docker pulls both images at the first start. Without internet access, save them on a machine that has it, copy the file over, and load it before you start.",
		Commands: []string{
			fmt.Sprintf("docker save %s %s -o emailauthn-images.tar", p.s.image, postgresImage),
			"docker load -i emailauthn-images.tar",
		},
	}
}

func (p *plan) signInStep() Step {
	text := fmt.Sprintf("Open %s and sign in as %s: the sign-in code arrives by email. Create your first project in the dashboard", p.get(publicURL), p.admin())
	if p.token != "" {
		text += ", or with Terraform, below"
	}
	return Step{Title: "Sign in", Text: text + "."}
}

func (p *plan) keyStep() Step {
	return Step{
		Title: "Keep the encryption key",
		Text:  "EMAILAUTHN_ENCRYPTION_KEYS encrypts the secrets in the database, and a backup of the database is useless without it. Keep a copy off the server, in a password manager or a secrets manager.",
	}
}

func (p *plan) proxyStep() Step {
	if p.caddy() {
		return Step{
			Title: "Point the domain at the server",
			Text:  fmt.Sprintf("Create a DNS record for %s that points at the server, and open ports 80 and 443. Caddy gets a certificate from Let's Encrypt at the first request and renews it.", p.host()),
		}
	}
	return Step{
		Title: "Put your reverse proxy in front",
		Text:  fmt.Sprintf("The server listens on 127.0.0.1:8080 and speaks plain HTTP. Have your reverse proxy terminate TLS for %s, forward to that port, and write the client's address into %s.", p.host(), p.get(clientIPHeader)),
	}
}

func (p *plan) terraformStep() []Step {
	if p.token == "" {
		return nil
	}
	return []Step{{
		Title: "Create the first project with Terraform",
		Text:  "Install the provider first: it is in no registry, and https://emailauthn.com/docs/manage/terraform#install builds it where terraform init finds it. Projects, their keys, and their settings live in the database, not in these files. terraform/main.tf creates one project from nothing, and terraform/provider.env holds the bootstrap token it authenticates with, which acts as an instance admin through the management API alone. Once Terraform has run, delete provider.env; once an instance admin has signed in, unset EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256 and restart.",
		Commands: []string{
			"cd terraform",
			"set -a && . ./provider.env && set +a",
			"terraform init",
			"terraform apply -var app_url=https://app.example.com -var resend_api_key=re_...",
		},
	}}
}

func (p *plan) secretNames() string {
	var names []string
	for _, value := range p.secretValues() {
		names = append(names, value.File)
	}
	return strings.Join(names, ", ")
}

func (p *plan) unitCommands(dir string) []string {
	commands := []string{
		"sudo install -m 0755 emailauthn /usr/local/bin/emailauthn",
		"sudo install -m 0644 " + dir + "emailauthn.service /etc/systemd/system/emailauthn.service",
		"sudo install -d -m 0750 /etc/emailauthn " + credentialsDir,
		"sudo install -m 0640 " + dir + "emailauthn.env /etc/emailauthn/emailauthn.env",
	}
	if len(p.extraSecrets()) > 0 {
		commands = append(commands, "sudo install -D -m 0644 "+dir+"credentials.conf /etc/systemd/system/emailauthn.service.d/credentials.conf")
	}
	return commands
}

func (p *plan) linuxBinary() string {
	return fmt.Sprintf("the EmailAuthn binary of version %[1]s, from its Linux archive at https://github.com/MicahParks/emailauthn/releases/tag/v%[1]s", p.s.version)
}

func (p *plan) hostProxyStep(dir string) Step {
	step := p.proxyStep()
	if p.caddy() {
		step.Text += " Install Caddy from your distribution, and use " + dir + "Caddyfile as /etc/caddy/Caddyfile."
		step.Commands = []string{"sudo install -m 0644 " + dir + "Caddyfile /etc/caddy/Caddyfile", "sudo systemctl reload caddy"}
	}
	return step
}

func (p *plan) steps() []Step {
	switch {
	case p.local():
		return append([]Step{
			{
				Title:    "Start it",
				Text:     "Put compose.yaml and .env in an empty directory, and run this there. It needs Docker with Compose, and nothing else.",
				Commands: []string{"docker compose up -d"},
			},
			p.imagesStep(),
			{
				Title:    "Sign in",
				Text:     fmt.Sprintf("Open %s and sign in as %s. Local mode sends no email: the sign-in code is in the log, and every email is kept in the dashboard's email log.", p.get(publicURL), p.admin()),
				Commands: []string{"docker compose logs emailauthn | grep 'email logged'"},
			},
			{
				Title:    "If something is wrong",
				Text:     "check reports every problem with the configuration, the database, and the license at once.",
				Commands: []string{checkCommand},
			},
		}, p.terraformStep()...)
	case p.manual() && p.has(TargetCompose):
		files := "compose.yaml and .env"
		if p.caddy() {
			files = "compose.yaml, .env, and Caddyfile"
		}
		return append([]Step{
			{
				Title:    "Put the files on the server",
				Text:     fmt.Sprintf("Copy %s into one directory on the server, such as /opt/emailauthn. It needs Docker with Compose. .env holds secrets.", files),
				Commands: []string{"chmod 600 .env"},
			},
			p.proxyStep(),
			{
				Title:    "Start it",
				Text:     "Run this in that directory.",
				Commands: []string{"docker compose up -d"},
			},
			p.imagesStep(),
			{
				Title:    "Check it",
				Text:     "check reports every problem with the configuration, the database, and the license at once, and --send-test sends one email with the system email settings.",
				Commands: []string{checkCommand + " --send-test " + p.admin()},
			},
			p.signInStep(),
			p.keyStep(),
		}, p.terraformStep()...)
	case p.manual():
		return append([]Step{
			{
				Title:    "Install the binary and the files",
				Text:     "Copy these files to the server beside " + p.linuxBinary() + ", and run this there. The files under credentials/ hold secrets.",
				Commands: append(p.unitCommands(""), "sudo install -m 0600 credentials/* "+credentialsDir+"/"),
			},
			p.hostProxyStep(""),
			{
				Title:    "Start it",
				Text:     "A server without a valid configuration exits, and the journal names every problem.",
				Commands: []string{"sudo systemctl daemon-reload", "sudo systemctl enable --now emailauthn", "journalctl -u emailauthn -n 50", "curl http://127.0.0.1:8080/api/readyz"},
			},
			p.signInStep(),
			p.keyStep(),
		}, p.terraformStep()...)
	}
	steps := []Step{{
		Title: "Store the secrets",
		Text:  "secrets.env lists every secret. The generated ones are in this download alone, and the empty ones are yours to supply. Put each in your secrets manager, then delete the file. variables.env holds every other setting, and the deployment files name the secrets without holding them.",
	}}
	if p.has(TargetHelm) || p.has(TargetKustomize) {
		steps = append(steps, Step{
			Title:    "Create the Kubernetes Secret",
			Text:     fmt.Sprintf("Create the namespace emailauthn, then in it the Secret emailauthn from your secrets manager, with one key per secret: %s. Do this before you deploy.", p.secretNames()),
			Commands: []string{"kubectl create namespace emailauthn"},
		})
	}
	for _, kind := range p.outputs {
		steps = append(steps, p.targetStep(kind))
	}
	steps = append(steps, Step{
		Title:    "Check it",
		Text:     "The server answers ready once it reaches the database. One without a valid configuration exits, and its log names every problem.",
		Commands: []string{"curl " + strings.TrimSuffix(p.get(publicURL), "/") + "/api/readyz"},
	}, p.signInStep())
	return append(steps, p.terraformStep()...)
}

func (p *plan) targetStep(kind TargetKind) Step {
	switch kind {
	case TargetCompose:
		step := Step{
			Title: "Docker Compose",
			Text:  "compose/compose.yaml reads compose/.env. Write that file at deploy time from variables.env and the secrets in your secrets manager, mode 0600.",
			Commands: []string{
				"cat variables.env secrets.env > compose/.env && chmod 600 compose/.env",
				"docker compose --project-directory compose up -d",
			},
		}
		if p.caddy() {
			step.Text += " " + p.proxyStep().Text
		}
		return step
	case TargetSystemd:
		step := Step{
			Title:    "systemd",
			Text:     fmt.Sprintf("systemd/ holds the unit, its settings, and the drop-in that names each secret's credential file. Run this beside %s. Before you start the service, write one file per secret into %s from your secrets manager, mode 0600: %s.", p.linuxBinary(), credentialsDir, p.secretNames()),
			Commands: append(p.unitCommands("systemd/"), "sudo systemctl daemon-reload", "sudo systemctl enable --now emailauthn"),
		}
		if p.caddy() {
			proxy := p.hostProxyStep("systemd/")
			step.Text += " " + proxy.Text
			step.Commands = append(step.Commands, proxy.Commands...)
		}
		return step
	case TargetHelm:
		return Step{
			Title: "Helm",
			Text:  "helm/values.yaml turns on an Ingress of class nginx: change it for your cluster, or use httpRoute.",
			Commands: []string{
				"helm install emailauthn ./helm/emailauthn -n emailauthn -f helm/values.yaml --wait",
				"helm test -n emailauthn emailauthn",
			},
		}
	case TargetKustomize:
		return Step{
			Title: "Kustomize",
			Text:  "The overlay uses the Ingress; with Gateway API, list httproute.yaml in kustomization.yaml instead.",
			Commands: []string{
				"kubectl apply -k " + overlayDir,
				"kubectl -n emailauthn rollout status deployment/emailauthn",
			},
		}
	case TargetRender:
		return Step{
			Title: "Render",
			Text:  "Commit render/render.yaml as render.yaml at the root of a repository, and create a Blueprint from it. Render asks for the value of each secret, which it marks sync: false; give it the ones in your secrets manager.",
		}
	case TargetFly:
		commands := []string{"fly apps create " + appName}
		for _, value := range p.secretValues() {
			commands = append(commands, fmt.Sprintf("fly secrets set --stage --app %s %s=...", appName, value.Name))
		}
		return Step{
			Title:    "Fly.io",
			Text:     "Change app in fly/fly.toml to a name of your own, and set each secret from your secrets manager. For Fly Managed Postgres, `fly mpg attach` with --variable-name EMAILAUTHN_DATABASE_URL sets the database URL instead.",
			Commands: append(commands, "fly deploy --config fly/fly.toml"),
		}
	default:
		var commands []string
		for _, value := range p.secretValues() {
			commands = append(commands, fmt.Sprintf("gcloud secrets create emailauthn-%s --data-file=-", value.File))
		}
		return Step{
			Title: "Google Cloud Run",
			Text:  "Replace PROJECT and REGION in cloudrun/service.yaml. Create each secret in Secret Manager from your secrets manager, piping its value in, and let the service account emailauthn read them. The last command lets anyone reach the service, as a sign-in service must be.",
			Commands: append(commands,
				"gcloud run services replace cloudrun/service.yaml --region=REGION",
				"gcloud run services add-iam-policy-binding emailauthn --region=REGION --member=allUsers --role=roles/run.invoker",
			),
		}
	}
}

func (p *plan) title() string {
	switch {
	case p.local():
		return fmt.Sprintf("EmailAuthn %s in local mode", p.s.version)
	case p.iac():
		return fmt.Sprintf("EmailAuthn %s at %s: variables and deployment files", p.s.version, p.get(publicURL))
	}
	return fmt.Sprintf("EmailAuthn %s at %s", p.s.version, p.get(publicURL))
}

func readme(title string, files []File, steps []Step) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nBuilt by `emailauthn setup`, which keeps nothing: these files are the only copy of every generated secret.\n\n## Files\n\n", title)
	directories := map[string]bool{}
	for _, file := range files {
		name := file.Path
		if strings.HasPrefix(name, "helm/emailauthn/") || strings.HasPrefix(name, "kubernetes/base/") {
			name = name[:strings.LastIndex(name, "/")+1]
			if strings.HasPrefix(name, "helm/emailauthn/") {
				name = "helm/emailauthn/"
			}
			if directories[name] {
				continue
			}
			directories[name] = true
		}
		fmt.Fprintf(&b, "- `%s`: %s\n", name, file.Description)
	}
	b.WriteString("\n## Next steps\n")
	for i, step := range steps {
		fmt.Fprintf(&b, "\n### %d. %s\n\n%s\n", i+1, step.Title, step.Text)
		if len(step.Commands) > 0 {
			fmt.Fprintf(&b, "\n```sh\n%s\n```\n", strings.Join(step.Commands, "\n"))
		}
	}
	return b.String()
}

func (s *Service) Build(d Draft) (Build, error) {
	p := s.newPlan(d)
	if len(p.problems) > 0 {
		return Build{Problems: p.problems}, nil
	}
	b := &builder{plan: p}
	files, err := b.build()
	if err != nil {
		return Build{}, err
	}
	steps := p.steps()
	files = append(files, File{Path: readmePath, Content: readme(p.title(), files, steps), Description: "This list of files and the next steps."})
	archive, err := zipFiles(files)
	if err != nil {
		return Build{}, err
	}
	variables := p.values
	if p.postgres != nil {
		variables = append(variables[:len(variables):len(variables)], *p.postgres)
	}
	mode := string(p.draft.Mode)
	if p.iac() {
		mode = string(PathIaC)
	}
	return Build{
		Files:          files,
		Variables:      variables,
		Steps:          steps,
		Archive:        archive,
		ArchiveName:    fmt.Sprintf("emailauthn-%s-%s.zip", s.version, mode),
		BootstrapToken: p.token,
	}, nil
}
