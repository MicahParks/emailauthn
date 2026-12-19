//go:build integration

package main_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/resource"
)

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

type record struct {
	Msg     string `json:"msg"`
	Address string `json:"address"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Project string `json:"project"`
	Outcome string `json:"outcome"`
	Source  string `json:"source"`
	Actor   struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"actor"`
	Target struct {
		Type     string `json:"type"`
		Resource string `json:"resource"`
	} `json:"target"`
	line string
}

type instance struct {
	t       *testing.T
	cmd     *exec.Cmd
	records chan record
	seen    []record
	once    sync.Once
	exit    error
}

func boot(t *testing.T, ctx context.Context, env []string) *instance {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "emailauthn")
	buildCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(buildCtx, "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cmd := exec.Command(binary)
	cmd.Env = env
	cmd.Stderr = t.Output()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	i := &instance{t: t, cmd: cmd, records: make(chan record, 256)}
	go func() {
		defer close(i.records)
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for scanner.Scan() {
			r := record{line: scanner.Text()}
			if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
				r.Msg = ""
			}
			i.records <- r
		}
	}()
	t.Cleanup(func() { _ = i.stop() })
	return i
}

func (i *instance) await(ctx context.Context, what string, match func(record) bool) record {
	i.t.Helper()
	for {
		select {
		case r, ok := <-i.records:
			if !ok {
				i.t.Fatalf("the server exited before %s; stdout:\n%s", what, i.stdout())
			}
			i.seen = append(i.seen, r)
			if match(r) {
				return r
			}
		case <-ctx.Done():
			i.t.Fatalf("no %s before the deadline; stdout:\n%s", what, i.stdout())
		}
	}
}

func (i *instance) stop() error {
	i.once.Do(func() {
		if err := i.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			i.t.Errorf("signal the server: %v", err)
		}
		kill := time.AfterFunc(10*time.Second, func() { _ = i.cmd.Process.Kill() })
		defer kill.Stop()
		for r := range i.records {
			i.seen = append(i.seen, r)
		}
		i.exit = i.cmd.Wait()
	})
	return i.exit
}

func (i *instance) stdout() string {
	var all []byte
	for _, r := range i.seen {
		all = append(all, r.line...)
		all = append(all, '\n')
	}
	return string(all)
}

func bootWithStdout(t *testing.T, ctx context.Context) (*instance, *postgres.DB, string, string) {
	t.Helper()
	db, databaseURL := postgrestest.EmptyAt(t)
	token, sum := apikey.GenerateBootstrapToken()
	server := boot(t, ctx, []string{
		"EMAILAUTHN_MODE=local",
		"EMAILAUTHN_PUBLIC_URL=http://localhost",
		"EMAILAUTHN_LISTEN=127.0.0.1:0",
		"EMAILAUTHN_DATABASE_URL=" + databaseURL,
		"EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=" + sum,
		"EMAILAUTHN_SECURITY_EVENTS_STDOUT=true",
	})

	listening := server.await(ctx, "server listening", func(r record) bool { return r.Msg == "server listening" && r.Address != "" })
	probe := &http.Client{Timeout: 2 * time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+listening.Address+"/api/readyz", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := probe.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return server, db, listening.Address, token
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("never ready: %v; stdout:\n%s", err, server.stdout())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestSecurityEventsStdout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	server, db, address, token := bootWithStdout(t, ctx)
	base := "http://" + address

	projects := adminv1connect.NewProjectServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: bearer(token), Timeout: 5 * time.Second}, base+"/api")))
	_, err := projects.CreateProject(ctx, adminv1.CreateProjectRequest_builder{Project: &adminv1.Project{}}.Build())
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a project without a display name got %v, want %v", err, connect.CodeInvalidArgument)
	}
	created, err := projects.CreateProject(ctx, adminv1.CreateProjectRequest_builder{
		Project: adminv1.Project_builder{DisplayName: proto.String("Stdout")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	project := created.GetProject().GetName()

	const projectCreated = "EVENT_TYPE_PROJECT_CREATED"
	got := server.await(ctx, "project.created on stdout", func(r record) bool {
		return r.Msg == "security_event" && r.Type == projectCreated
	})
	want := record{Msg: "security_event", Type: projectCreated, Project: project, Outcome: "EVENT_OUTCOME_SUCCESS", Source: "EVENT_SOURCE_ADMIN_API"}
	want.Actor.Kind, want.Actor.Label = "EVENT_ACTOR_KIND_BOOTSTRAP_TOKEN", "bootstrap"
	want.Target.Type, want.Target.Resource = "project", project
	want.Name, want.line = got.Name, got.line
	if got != want {
		t.Fatalf("the stdout line is\n%s\nwant %+v", got.line, want)
	}
	ids, err := resource.Parse(resource.Event, got.Name)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.ListSecurityEventsByID(ctx, []uuid.UUID{ids[0].UUID})
	if err != nil || len(rows) != 1 || rows[0].Type != "project.created" {
		t.Fatalf("%s names rows %v (%v), want the committed project.created", got.Name, rows, err)
	}

	if err := server.stop(); err != nil {
		t.Fatalf("the server exited with %v; stdout:\n%s", err, server.stdout())
	}
	count := 0
	for _, r := range server.seen {
		if r.Msg == "security_event" && r.Type == projectCreated {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("stdout holds %d project.created lines, want 1:\n%s", count, server.stdout())
	}
}

func TestSecurityEventsStdoutAfterShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	server, _, address, token := bootWithStdout(t, ctx)

	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	body := `{"project":{"displayName":"Draining"}}`
	head := "POST /api/emailauthn.admin.v1.ProjectService/CreateProject HTTP/1.1\r\n" +
		"Host: " + address + "\r\n" +
		"Authorization: Bearer " + token + "\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n" +
		"Expect: 100-continue\r\n\r\n"
	if _, err := io.WriteString(conn, head); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusContinue {
		t.Fatalf("the create's headers answered %d, want 100 Continue once its handler reads the body", resp.StatusCode)
	}
	if err := server.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	server.await(ctx, "shutting down", func(r record) bool { return r.Msg == "shutting down" })
	if _, err := io.WriteString(conn, body); err != nil {
		t.Fatal(err)
	}
	resp, err = http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var created struct {
		Project struct {
			Name string `json:"name"`
		} `json:"project"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || resp.StatusCode != http.StatusOK || created.Project.Name == "" {
		t.Fatalf("the in-flight create answered %d %+v (%v)", resp.StatusCode, created, err)
	}

	if err := server.stop(); err != nil {
		t.Fatalf("the server exited with %v; stdout:\n%s", err, server.stdout())
	}
	for _, r := range server.seen {
		if r.Msg == "security_event" && r.Type == "EVENT_TYPE_PROJECT_CREATED" && r.Project == created.Project.Name {
			return
		}
	}
	t.Fatalf("the project.created committed during shutdown is not on stdout:\n%s", server.stdout())
}
