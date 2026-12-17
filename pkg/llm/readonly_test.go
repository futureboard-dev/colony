package llm

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/config"
)

func TestReadOnlyArgs(t *testing.T) {
	t.Run("claude allows only reading tools", func(t *testing.T) {
		e := New(config.LLMConfig{Provider: "anthropic", Model: "m"})
		args, answer, err := e.readOnlyArgs("why?", "/w", t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(args, " ")
		for _, want := range []string{"-p why?", "--tools Read,Glob,Grep", "--disallowedTools Write,Edit,Bash", "--strict-mcp-config", "--model m"} {
			if !strings.Contains(joined, want) {
				t.Errorf("args %q missing %q", joined, want)
			}
		}
		if answer != "" {
			t.Errorf("claude answers on stdout, got answer file %q", answer)
		}
	})

	t.Run("codex runs in its read-only sandbox", func(t *testing.T) {
		scratch := t.TempDir()
		e := New(config.LLMConfig{Provider: "openai", CLI: "codex"})
		args, answer, err := e.readOnlyArgs("why?", "/w", scratch)
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--sandbox read-only") || args[len(args)-1] != "why?" {
			t.Errorf("unexpected codex args %q", joined)
		}
		if filepath.Dir(answer) != scratch {
			t.Errorf("answer file %q should be in scratch, not the workdir", answer)
		}
	})

	t.Run("crush reads a guarded config from scratch", func(t *testing.T) {
		scratch := t.TempDir()
		e := New(config.LLMConfig{Provider: "deepseek", Model: "deepseek-chat"})
		args, _, err := e.readOnlyArgs("why?", "/w", scratch)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"run", "-q", "-D", scratch, "-c", "/w", "-m", "deepseek-chat", "why?"}
		if strings.Join(args, " ") != strings.Join(want, " ") {
			t.Errorf("args = %q, want %q", args, want)
		}
		var cfg struct {
			Options struct {
				DisabledTools []string `json:"disabled_tools"`
			} `json:"options"`
			Hooks map[string][]struct{ Command string } `json:"hooks"`
		}
		data, err := os.ReadFile(filepath.Join(scratch, "crush.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"bash", "write", "edit"} {
			if !strings.Contains(strings.Join(cfg.Options.DisabledTools, ","), tool) {
				t.Errorf("disabled_tools %v missing %q", cfg.Options.DisabledTools, tool)
			}
		}
		if hooks := cfg.Hooks["PreToolUse"]; len(hooks) != 1 || hooks[0].Command != filepath.Join(scratch, "guard.sh") {
			t.Errorf("PreToolUse hooks = %+v", hooks)
		}
	})
}

func TestCrushGuard(t *testing.T) {
	dir := t.TempDir()
	if err := writeCrushReadOnlyConfig(dir); err != nil {
		t.Fatal(err)
	}
	for tool, wantAllowed := range map[string]bool{
		"view": true, "ls": true, "glob": true, "grep": true,
		"bash": false, "write": false, "edit": false, "crush_logs": false, "mcp_anything": false,
	} {
		t.Run(tool, func(t *testing.T) {
			cmd := exec.Command(filepath.Join(dir, "guard.sh"))
			cmd.Env = append(os.Environ(), "CRUSH_TOOL_NAME="+tool)
			err := cmd.Run()
			var exit *exec.ExitError
			switch {
			case wantAllowed && err != nil:
				t.Errorf("guard refused %s: %v", tool, err)
			case !wantAllowed && (!errors.As(err, &exit) || exit.ExitCode() != 2):
				t.Errorf("guard should refuse %s with status 2, got %v", tool, err)
			}
		})
	}
}
