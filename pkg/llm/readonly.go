package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/futureboard-dev/colony/pkg/config"
)

// readOnlyClaudeTools are the only claude tools a read-only run may use.
const readOnlyClaudeTools = "Read,Glob,Grep"

// deniedClaudeTools are named as well, because --disallowedTools wins over a
// project's .claude/settings.json allowing them.
const deniedClaudeTools = "Write,Edit,Bash,NotebookEdit,WebFetch,WebSearch,Task"

// crushDisabledTools hides crush's writing, shell and network tools from the
// model. crushGuard below also refuses them, and any tool not named here.
var crushDisabledTools = []string{
	"bash", "edit", "multiedit", "write", "download", "fetch", "agentic_fetch",
	"sourcegraph", "agent", "job_kill", "job_output", "todos", "web_fetch", "web_search",
}

// crushGuard is a PreToolUse hook allowing crush only its reading tools.
// Exit status 2 refuses the call; crush tells the model why.
const crushGuard = `#!/bin/sh
case "$CRUSH_TOOL_NAME" in
  view|ls|glob|grep) exit 0 ;;
esac
echo "colony ask is read-only: $CRUSH_TOOL_NAME is not allowed" >&2
exit 2
`

// RunReadOnly answers prompt with an agent that may read files under workdir
// but cannot change anything, run commands or reach the network. Nothing is
// written into workdir. Quota failures fall through to the configured
// fallbacks; used reports which config answered.
func (e *Executor) RunReadOnly(ctx context.Context, workdir, prompt string) (answer string, used config.LLMConfig, err error) {
	err = e.withFallback(ctx, func(attempt *Executor, diagnostics io.Writer) error {
		text, runErr := attempt.runReadOnly(ctx, workdir, prompt, diagnostics)
		if runErr == nil {
			answer, used = text, attempt.cfg
		}
		return runErr
	})
	return answer, used, err
}

func (e *Executor) runReadOnly(ctx context.Context, workdir, prompt string, diagnostics io.Writer) (string, error) {
	if err := e.validateKeyIfNeeded(); err != nil {
		return "", err
	}
	cli := e.CLI()
	if err := checkInstalled(cli); err != nil {
		return "", err
	}
	// Scratch space for crush's config and codex's answer, kept out of workdir.
	scratch, err := os.MkdirTemp("", "colony-ask-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)

	args, answerFile, err := e.readOnlyArgs(prompt, workdir, scratch)
	if err != nil {
		return "", err
	}
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Dir = workdir
	cmd.Env = cleanEnvForClaude()
	cmd.Stdout = io.MultiWriter(&stdout, diagnostics)
	cmd.Stderr = diagnostics
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s: %w", cli, err)
	}
	if answerFile == "" {
		return stdout.String(), nil
	}
	data, err := os.ReadFile(answerFile)
	if err != nil {
		return "", fmt.Errorf("read %s answer: %w", cli, err)
	}
	return string(data), nil
}

// readOnlyArgs builds the CLI args for a read-only run. answerFile is where
// the CLI writes its final answer, or "" when stdout carries it.
func (e *Executor) readOnlyArgs(prompt, workdir, scratch string) (args []string, answerFile string, err error) {
	prompt = argSafe(prompt)
	switch e.CLI() {
	case "claude":
		args = []string{
			"-p", prompt,
			"--output-format", "text",
			"--tools", readOnlyClaudeTools,
			"--disallowedTools", deniedClaudeTools,
			"--strict-mcp-config", // no MCP servers, which could act
		}
		if e.cfg.Model != "" {
			args = append(args, "--model", e.cfg.Model)
		}
		return args, "", nil
	case "codex":
		// stdout also carries codex's progress; the last message is the answer.
		answerFile = filepath.Join(scratch, "answer.txt")
		args = []string{"exec", "--sandbox", "read-only", "--ephemeral", "--output-last-message", answerFile}
		if e.cfg.Model != "" {
			args = append(args, "-m", e.cfg.Model)
		}
		return append(args, prompt), answerFile, nil
	default:
		if err := writeCrushReadOnlyConfig(scratch); err != nil {
			return nil, "", err
		}
		// -D makes crush read the config written above; a project's own crush
		// config cannot undo it.
		args = []string{"run", "-q", "-D", scratch, "-c", workdir}
		if e.cfg.Model != "" {
			args = append(args, "-m", e.cfg.Model)
		}
		return append(args, prompt), "", nil
	}
}

// writeCrushReadOnlyConfig writes the guard hook and a crush.json using it
// into dir, which crush then takes as its data directory.
func writeCrushReadOnlyConfig(dir string) error {
	guard := filepath.Join(dir, "guard.sh")
	if err := os.WriteFile(guard, []byte(crushGuard), 0o700); err != nil {
		return fmt.Errorf("write crush guard: %w", err)
	}
	cfg := map[string]any{
		"options": map[string]any{"disabled_tools": crushDisabledTools},
		"hooks":   map[string]any{"PreToolUse": []map[string]string{{"command": guard}}},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "crush.json"), data, 0o600); err != nil {
		return fmt.Errorf("write crush config: %w", err)
	}
	return nil
}
