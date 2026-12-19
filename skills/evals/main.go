package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type config struct {
	root         string
	sdks         string
	evals        string
	results      string
	scratch      string
	backendLog   string
	connectSwift string
	apiBase      string
	origin       string
	model        string
	timeout      time.Duration
	budget       float64
	maxTurns     int
	parallel     int
	keep         bool
	regrade      string
	baseline     bool
}

func main() {
	l := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	passed, err := run(ctx, l)
	if err != nil {
		l.ErrorContext(ctx, "skill eval failed",
			"error", err,
		)
		os.Exit(2)
	}
	if !passed {
		os.Exit(1)
	}
}

func run(ctx context.Context, l *slog.Logger) (bool, error) {
	var cfg config
	flag.StringVar(&cfg.model, "model", "sonnet", "the model the agent runs on: an alias or a full name")
	flag.DurationVar(&cfg.timeout, "timeout", 45*time.Minute, "the agent's time budget per language")
	flag.Float64Var(&cfg.budget, "budget", 20, "the agent's budget per language, in US dollars")
	flag.IntVar(&cfg.maxTurns, "max-turns", 200, "the agent's turn budget per language")
	flag.IntVar(&cfg.parallel, "parallel", len(languages), "languages evaluated at once")
	flag.BoolVar(&cfg.keep, "keep", false, "keep each scratch directory")
	flag.StringVar(&cfg.regrade, "regrade", "", "grade the apps a past run produced again, by run ID, without an agent")
	flag.BoolVar(&cfg.baseline, "baseline", false, "grade the unchanged sample apps, without an agent")
	flag.StringVar(&cfg.apiBase, "api", "http://localhost:8083/api", "the dev backend's API")
	flag.StringVar(&cfg.origin, "origin", "http://localhost:5176", "the dev stack's public URL, which the token issuer is under")
	ports := flag.Int("ports", 18000, "the apps listen on this plus 1 to 7 while graded, plus 101 to 107 while the agent works")
	flag.Parse()
	langs, err := selectLanguages(flag.Args(), *ports)
	if err != nil {
		return false, err
	}

	if cfg.root, err = repositoryRoot(); err != nil {
		return false, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	if cfg.sdks, err = sdksDir(ctx, cfg.root); err != nil {
		return false, err
	}
	cfg.evals = filepath.Join(cfg.root, "skills/evals")
	cfg.results = filepath.Join(cfg.evals, "results")
	cfg.scratch = filepath.Join(os.TempDir(), "emailauthn-skill-evals")
	cfg.backendLog = filepath.Join(cfg.root, ".dev/backend.log")
	cfg.connectSwift = filepath.Join(home, ".cache/emailauthn-clients/swift-linux-check/connect-swift")
	if err := preflight(ctx, cfg); err != nil {
		return false, err
	}

	admin, err := instanceAdmin(cfg.root)
	if err != nil {
		return false, err
	}
	w, err := loadWorld(filepath.Join(cfg.evals, ".world/world.json"))
	if err != nil {
		return false, err
	}
	a := newAPI(cfg.apiBase, cfg.origin, w.Cookies, w.save)
	if err := liftSystemLimits(ctx, cfg.root); err != nil {
		return false, err
	}
	if err := ensureWorld(ctx, l, a, w, admin, cfg.backendLog, languages); err != nil {
		return false, err
	}

	runID := cfg.regrade
	if runID == "" {
		runID = time.Now().Format("20060102-150405")
		if cfg.baseline {
			runID += "-baseline"
		}
	}
	var (
		mu          sync.Mutex
		evaluations []evaluation
		wg          sync.WaitGroup
		slots       = make(chan struct{}, max(cfg.parallel, 1))
	)
	for _, lang := range langs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			e := evaluate(ctx, l, cfg, lang, w, a, runID)
			mu.Lock()
			evaluations = append(evaluations, e)
			mu.Unlock()
		})
	}
	wg.Wait()
	if !cfg.keep {
		_ = os.Remove(filepath.Join(cfg.scratch, runID))
	}

	summary, err := os.Create(filepath.Join(cfg.results, runID, "summary.md"))
	if err != nil {
		return false, err
	}
	defer summary.Close()
	writeSummary(summary, runID, evaluations)
	writeSummary(os.Stdout, runID, evaluations)
	for _, e := range evaluations {
		if e.Error != "" || !e.Results.passed() {
			return false, nil
		}
	}
	return true, nil
}

func sdksDir(ctx context.Context, root string) (string, error) {
	common, err := output(ctx, "", "git", "-C", root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return filepath.Dir(filepath.Dir(strings.TrimSpace(common))), nil
}

func repositoryRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "skills/emailauthn/SKILL.md")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run inside the emailauthn repository")
		}
		dir = parent
	}
}

func preflight(ctx context.Context, cfg config) error {
	for _, url := range []string{cfg.apiBase + "/healthz", cfg.origin + "/api/healthz"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("the dev stack is not up (just dev): %w", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("the dev stack is not up (just dev): GET %s answered %d", url, resp.StatusCode)
		}
	}
	tools := []string{"git", "docker", "just"}
	if cfg.regrade == "" && !cfg.baseline {
		tools = append(tools, "claude", "bwrap")
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s is not on PATH", tool)
		}
	}
	return nil
}

func evaluate(ctx context.Context, l *slog.Logger, cfg config, lang language, w *world, a *api, runID string) evaluation {
	e := evaluation{Language: lang.name, Results: newResults()}
	start := time.Now()
	resultDir := filepath.Join(cfg.results, runID, lang.name)
	runDir := filepath.Join(cfg.scratch, runID, lang.name)
	fail := func(err error) evaluation {
		e.Error = err.Error()
		e.Results.finish()
		l.ErrorContext(ctx, "evaluation failed",
			"language", lang.name,
			"error", err,
		)
		writeEvaluation(resultDir, e)
		return e
	}
	if err := os.RemoveAll(runDir); err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(resultDir, 0o755); err != nil {
		return fail(err)
	}
	if !cfg.keep {
		defer os.RemoveAll(runDir)
	}
	source := filepath.Join(cfg.evals, "samples", lang.name)
	if cfg.regrade != "" {
		source = filepath.Join(resultDir, "app")
	}
	commit, err := prepareScratch(ctx, cfg, lang, runDir, source)
	if err != nil {
		return fail(err)
	}
	e.SDK = commit
	app := filepath.Join(runDir, "app")

	if cfg.regrade == "" && !cfg.baseline {
		agent, err := runAgent(ctx, l, cfg, lang, w.Projects[lang.name], runDir, resultDir)
		e.Agent = &agent
		if err != nil {
			return fail(err)
		}
		l.InfoContext(ctx, "agent finished",
			"language", lang.name,
			"model", agent.Model,
			"minutes", int(agent.Seconds/60),
			"cost", fmt.Sprintf("$%.2f", agent.CostUSD),
			"turns", agent.Turns,
			"outcome", agent.Outcome,
		)
		if err := keepApp(ctx, app, resultDir); err != nil {
			return fail(err)
		}
	}

	gradeStart := time.Now()
	e.Results = grade(ctx, l, cfg, lang, w, a, app, resultDir, e.Agent)
	e.Seconds = time.Since(gradeStart).Seconds()
	l.InfoContext(ctx, "graded",
		"language", lang.name,
		"passed", e.Results.passed(),
		"minutes", int(time.Since(start).Minutes()),
	)
	writeEvaluation(resultDir, e)
	return e
}

func keepApp(ctx context.Context, app, resultDir string) error {
	if out, err := exec.CommandContext(ctx, "git", "-C", app, "add", "-A").CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %w: %s", err, out)
	}
	diff, err := exec.CommandContext(ctx, "git", "-C", app, "diff", "--cached", "sample").Output()
	if err != nil {
		return fmt.Errorf("git diff: %w", err)
	}
	if err := os.WriteFile(filepath.Join(resultDir, "changes.patch"), diff, 0o644); err != nil {
		return err
	}
	files, err := appFiles(ctx, app)
	if err != nil {
		return err
	}
	kept := filepath.Join(resultDir, "app")
	if err := os.RemoveAll(kept); err != nil {
		return err
	}
	for name, raw := range files {
		target := filepath.Join(kept, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if info, err := os.Stat(filepath.Join(app, name)); err == nil {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(target, raw, mode); err != nil {
			return err
		}
	}
	return nil
}

func writeEvaluation(resultDir string, e evaluation) {
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(resultDir, "grade.json"), raw, 0o644)
}

func init() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: skill-eval [flags] [%s]\n", strings.Join(languageNames(), " "))
		flag.PrintDefaults()
	}
}

func languageNames() []string {
	var names []string
	for _, lang := range languages {
		names = append(names, lang.name)
	}
	return names
}
