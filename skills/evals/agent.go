package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/template"
	"time"
)

//go:embed prompt.md
var promptTemplate string

var referenceRead = regexp.MustCompile(`skills/emailauthn/references/([a-z-]+)\.md`)

type agentResult struct {
	Model       string   `json:"model"`
	Seconds     float64  `json:"seconds"`
	CostUSD     float64  `json:"costUsd"`
	Turns       int      `json:"turns"`
	Outcome     string   `json:"outcome"`
	SkillLoaded bool     `json:"skillLoaded"`
	References  []string `json:"referencesRead"`
}

func prepareScratch(ctx context.Context, cfg config, lang language, runDir, appSource string) (string, error) {
	app := filepath.Join(runDir, "app")
	if err := copySource(ctx, appSource, app); err != nil {
		return "", err
	}
	if err := gitInit(ctx, app); err != nil {
		return "", err
	}
	sdk := filepath.Join(runDir, lang.sdk)
	if err := os.MkdirAll(sdk, 0o755); err != nil {
		return "", err
	}
	sibling := filepath.Join(cfg.sdks, lang.sdk)
	if err := copySource(ctx, sibling, sdk); err != nil {
		return "", fmt.Errorf("snapshot %s: %w", sibling, err)
	}
	commit, err := output(ctx, "", "git", "-C", sibling, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	if changed, err := output(ctx, "", "git", "-C", sibling, "status", "--porcelain"); err == nil && changed != "" {
		commit += " with uncommitted changes"
	}
	switch lang.name {
	case "typescript":
		for _, args := range [][]string{{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}, {"run", "build"}, {"prune", "--omit=dev", "--ignore-scripts", "--no-audit", "--no-fund"}} {
			if out, err := command(ctx, sdk, "npm", args...).CombinedOutput(); err != nil {
				return "", fmt.Errorf("npm %s in the TypeScript SDK snapshot: %w: %s", args[0], err, out)
			}
		}
	case "swift":
		if err := ensurePatchedConnectSwift(ctx, cfg); err != nil {
			return "", err
		}
	}
	return commit, nil
}

func ensurePatchedConnectSwift(ctx context.Context, cfg config) error {
	if _, err := os.Stat(filepath.Join(cfg.connectSwift, "Package.swift")); err == nil {
		return nil
	}
	patch := filepath.Join(cfg.root, "clients/swift-linux-check/connect-swift-1.2.3-linux.patch")
	script := `git clone -q --depth 1 --branch 1.2.3 https://github.com/connectrpc/connect-swift.git "$1" && rm -rf "$1/.git" && patch -s -d "$1" -p1 <"$2"`
	if out, err := exec.CommandContext(ctx, "sh", "-c", script, "sh", cfg.connectSwift, patch).CombinedOutput(); err != nil {
		return fmt.Errorf("patch connect-swift: %w: %s", err, out)
	}
	return nil
}

func gitInit(ctx context.Context, app string) error {
	steps := [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=skill eval", "-c", "user.email=skill-eval@example.com", "commit", "-q", "-m", "The sample app"},
		{"tag", "sample"},
	}
	for _, args := range steps {
		if out, err := exec.CommandContext(ctx, "git", append([]string{"-C", app}, args...)...).CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, out)
		}
	}
	return os.WriteFile(filepath.Join(app, ".git/info/exclude"), []byte(".claude/\n"), 0o644)
}

func installSkill(cfg config, app string) error {
	return copyTree(filepath.Join(cfg.root, "skills/emailauthn"), filepath.Join(app, ".claude/skills/emailauthn"))
}

func renderPrompt(lang language) (string, error) {
	t, err := template.New("prompt").Parse(promptTemplate)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	err = t.Execute(&b, map[string]string{
		"Title":     lang.title,
		"SDK":       lang.sdk,
		"TODO":      lang.todo,
		"Toolchain": lang.toolchain,
	})
	return b.String(), err
}

func runAgent(ctx context.Context, l *slog.Logger, cfg config, lang language, p *project, runDir, resultDir string) (agentResult, error) {
	result := agentResult{}
	app := filepath.Join(runDir, "app")
	if err := installSkill(cfg, app); err != nil {
		return result, err
	}
	prompt, err := renderPrompt(lang)
	if err != nil {
		return result, err
	}
	if err := os.WriteFile(filepath.Join(resultDir, "prompt.md"), []byte(prompt), 0o644); err != nil {
		return result, err
	}
	transcript, err := os.Create(filepath.Join(resultDir, "transcript.jsonl"))
	if err != nil {
		return result, err
	}
	defer transcript.Close()
	stderr, err := os.Create(filepath.Join(resultDir, "agent.stderr"))
	if err != nil {
		return result, err
	}
	defer stderr.Close()

	claude, err := exec.LookPath("claude")
	if err != nil {
		return result, err
	}
	args := append(sandbox(runDir, app),
		claude, "-p", prompt,
		"--model", cfg.model,
		"--max-turns", strconv.Itoa(cfg.maxTurns),
		"--max-budget-usd", strconv.FormatFloat(cfg.budget, 'f', 2, 64),
		"--setting-sources", "project,local",
		"--strict-mcp-config",
		"--permission-mode", "bypassPermissions",
		"--output-format", "stream-json",
		"--verbose",
		"--no-session-persistence",
	)
	runCtx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()
	cmd := exec.Command("bwrap", args...)
	cmd.Dir = app
	cmd.Env = appEnv(cfg, p, lang.port+100)
	cmd.Stdout = transcript
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	start := time.Now()
	l.InfoContext(ctx, "agent started",
		"language", lang.name,
		"model", cfg.model,
		"scratch", app,
	)
	if err := cmd.Start(); err != nil {
		return result, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-runCtx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		err = <-done
		result.Outcome = "timed out after " + cfg.timeout.String()
	}
	removeContainers(context.WithoutCancel(ctx), lang)
	result.Seconds = time.Since(start).Seconds()
	summarizeTranscript(transcript.Name(), &result)
	if result.Outcome == "" && err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return result, err
		}
		result.Outcome = "exited " + strconv.Itoa(exit.ExitCode())
	}
	return result, nil
}

func sandbox(runDir, app string) []string {
	home, _ := os.UserHomeDir()
	args := []string{
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--bind", runDir, runDir,
	}
	for _, path := range []string{".claude", ".claude.json", ".cache", "go", ".npm", ".cargo", ".local/share/uv"} {
		args = append(args, "--bind-try", filepath.Join(home, path), filepath.Join(home, path))
	}
	return append(args,
		"--share-net",
		"--unshare-pid",
		"--die-with-parent",
		"--new-session",
		"--chdir", app,
		"--",
	)
}

func appEnv(cfg config, p *project, port int) []string {
	path := os.Getenv("PATH")
	if info, err := os.Stat("/snap/node/current/bin"); err == nil && info.IsDir() {
		path = "/snap/node/current/bin:" + path
	}
	return append(cleanEnviron(),
		"PATH="+path,
		"PORT="+strconv.Itoa(port),
		"EMAILAUTHN_API_KEY="+p.SecretKey,
		"EMAILAUTHN_BASE_URL="+cfg.apiBase,
		"EMAILAUTHN_ISSUER="+p.Issuer,
	)
}

func cleanEnviron() []string {
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "CLAUDE") || name == "AI_AGENT" {
			continue
		}
		env = append(env, pair)
	}
	return env
}

func summarizeTranscript(path string, result *agentResult) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 64<<20)
	for scanner.Scan() {
		var event struct {
			Type    string  `json:"type"`
			Subtype string  `json:"subtype"`
			Model   string  `json:"model"`
			Cost    float64 `json:"total_cost_usd"`
			Turns   int     `json:"num_turns"`
			IsError bool    `json:"is_error"`
			Message struct {
				Content []struct {
					Type  string          `json:"type"`
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		switch event.Type {
		case "system":
			if event.Subtype == "init" {
				result.Model = event.Model
			}
		case "assistant":
			for _, block := range event.Message.Content {
				if block.Type != "tool_use" {
					continue
				}
				input := string(block.Input)
				if (block.Name == "Skill" && strings.Contains(input, "emailauthn")) || strings.Contains(input, "skills/emailauthn/SKILL.md") {
					result.SkillLoaded = true
				}
				for _, match := range referenceRead.FindAllStringSubmatch(input, -1) {
					if !slices.Contains(result.References, match[1]) {
						result.References = append(result.References, match[1])
					}
				}
			}
		case "result":
			result.CostUSD = event.Cost
			result.Turns = event.Turns
			result.Outcome = event.Subtype
			if event.IsError && event.Subtype == "success" {
				result.Outcome = "error"
			}
		}
	}
}

func removeContainers(ctx context.Context, lang language) {
	ids, err := output(ctx, "", "docker", "ps", "-aq", "--filter", "name=skill-eval-"+lang.name+"-")
	if err != nil || ids == "" {
		return
	}
	_ = exec.CommandContext(ctx, "docker", append([]string{"rm", "-f"}, strings.Fields(ids)...)...).Run()
}

func copySource(ctx context.Context, src, dst string) error {
	listed, err := output(ctx, src, "git", "ls-files", "--cached", "--others", "--exclude-standard", ".")
	if err != nil || listed == "" {
		return copyTree(src, dst)
	}
	for _, name := range strings.Split(listed, "\n") {
		info, err := os.Stat(filepath.Join(src, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dst, filepath.Dir(name)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), raw, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, info.Mode().Perm())
	})
}

func command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd
}

func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	out, err := command(ctx, dir, name, args...).Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}
