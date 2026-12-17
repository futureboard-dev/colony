package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// echoClaude answers with its working directory and every argument, the
// prompt among them, so a test can see what the agent was given.
const echoClaude = `printf 'cwd=%s\n' "$PWD"; for a in "$@"; do printf '%s\n' "$a"; done`

func TestAsk(t *testing.T) {
	t.Setenv("COLONY_WORKTREE_BASE", t.TempDir())
	fakeTools(t, echoClaude)
	ts := startServer(t, seedTasks(t,
		storage.Task{ID: "t1", Description: "token store", State: "blocked", LastFeedback: "lint: unused var", Branch: "agent/t1"},
		storage.Task{ID: "t2", Description: "no branch yet", State: "open"},
	))
	client := ts.login(t)
	root := ts.opts.Root
	must(t, os.WriteFile(filepath.Join(ts.colonyDir, "config.json"),
		[]byte(`{"llm":{"provider":"anthropic","model":"the-default"},"commands":{"ask":{"llm":{"provider":"anthropic","model":"the-asker"}}}}`), 0o644))
	must(t, os.WriteFile(filepath.Join(ts.colonyDir, "loop.log"), []byte("\x1b[31mgate fail\x1b[0m lint\n"), 0o644))

	ask := func(t *testing.T, req askRequest) askJSON {
		t.Helper()
		var got askJSON
		ts.call(t, client, "POST", "/api/ask", req, http.StatusOK, &got)
		return got
	}
	// The agent reports its directory with symlinks resolved (/private/var on macOS).
	inDir := func(t *testing.T, answer, dir string) {
		t.Helper()
		resolved, err := filepath.EvalSymlinks(dir)
		must(t, err)
		if !strings.Contains(answer, "cwd="+resolved+"\n") {
			t.Errorf("agent did not run in %s:\n%s", resolved, answer)
		}
	}
	contains := func(t *testing.T, answer string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(answer, want) {
				t.Errorf("answer missing %q:\n%s", want, answer)
			}
		}
	}

	t.Run("about the loop log, read-only, on the ask model", func(t *testing.T) {
		got := ask(t, askRequest{Question: "anything stuck?"})
		inDir(t, got.Answer, root)
		contains(t, got.Answer, "gate fail lint", "anything stuck?", "--tools\nRead,Glob,Grep")
		if strings.Contains(got.Answer, "\x1b[") {
			t.Errorf("color codes reached the prompt:\n%q", got.Answer)
		}
		if got.CLI != "claude" || got.Model != "the-asker" {
			t.Errorf("answered by %s %s, want claude the-asker", got.CLI, got.Model)
		}
	})

	t.Run("about a task without a worktree", func(t *testing.T) {
		got := ask(t, askRequest{Question: "what next?", Task: "t2"})
		inDir(t, got.Answer, root)
		contains(t, got.Answer, "# Task t2", "no branch yet")
	})

	t.Run("about a task, in its worktree, with its changes", func(t *testing.T) {
		initRepo(t, root)
		worktree, err := module.SetupWorktreeLocal(root, module.ProjectName(root), "agent/t1", "")
		must(t, err)
		must(t, os.WriteFile(filepath.Join(worktree, "store.go"), []byte("package store\n"), 0o644))
		got := ask(t, askRequest{
			Question: "why blocked?",
			Task:     "t1",
			History:  []askTurnJSON{{Question: "what is it?", Answer: "a token store"}},
		})
		inDir(t, got.Answer, worktree)
		contains(t, got.Answer, "lint: unused var", "New files not yet added to git:\nstore.go",
			"what is it?", "a token store", "# Question\nwhy blocked?")
	})

	t.Run("refuses an empty question and an unknown task", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/ask", askRequest{Question: "  "}, http.StatusBadRequest, nil)
		ts.call(t, client, "POST", "/api/ask", askRequest{Question: "why?", Task: "nope"}, http.StatusNotFound, nil)
	})
}

func TestReadTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loop.log")
	must(t, os.WriteFile(path, []byte("first line\nsecond line\nthird\n"), 0o644))
	t.Run("whole file", func(t *testing.T) {
		if got := readTail(path, 1024); got != "first line\nsecond line\nthird" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("drops the line the limit cuts", func(t *testing.T) {
		if got := readTail(path, 15); got != "third" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if got := readTail(filepath.Join(t.TempDir(), "none"), 10); got != "" {
			t.Errorf("got %q", got)
		}
	})
}
