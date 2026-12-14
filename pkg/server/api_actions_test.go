package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// stubSource is the executable run in place of colony. It reports its argv and
// process ID, waits for the file named by STUB_WAIT if set, and exits with
// STUB_EXIT.
const stubSource = `package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	argv, _ := json.Marshal(os.Args[1:])
	fmt.Printf("argv %s\n", argv)
	fmt.Printf("pid %d\n", os.Getpid())
	fmt.Fprintln(os.Stderr, "from stderr")
	if path := os.Getenv("STUB_WAIT"); path != "" {
		for {
			if _, err := os.Stat(path); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	fmt.Println("last line")
	code, _ := strconv.Atoi(os.Getenv("STUB_EXIT"))
	os.Exit(code)
}
`

func TestMain(m *testing.M) { os.Exit(runWithStub(m)) }

// runWithStub builds the stub and runs the tests with it as the colony binary.
func runWithStub(m *testing.M) int {
	dir, err := os.MkdirTemp("", "colony-stub-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	src, bin := filepath.Join(dir, "main.go"), filepath.Join(dir, "stub")
	if err := os.WriteFile(src, []byte(stubSource), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build stub: %v\n%s", err, out)
		return 1
	}
	colonyBinary = func() string { return bin }
	return m.Run()
}

// call sends a JSON request, checks the status and decodes the response into
// out, unless that is nil.
func (ts *testServer) call(t *testing.T, client *http.Client, method, path string, body any, wantStatus int, out any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		must(t, err)
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, ts.base+path, payload)
	must(t, err)
	resp, err := client.Do(req)
	must(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	must(t, err)
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, wantStatus, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("decode %s: %v: %s", path, err, data)
		}
	}
}

// task reads a task straight from the store.
func (ts *testServer) task(t *testing.T, id string) storage.Task {
	t.Helper()
	tasks, err := ts.store.QueryTasks(storage.TaskFilter{ID: id})
	must(t, err)
	if len(tasks) != 1 {
		t.Fatalf("found %d tasks with id %q", len(tasks), id)
	}
	return tasks[0]
}

// seedTasks returns a seed function that inserts the given tasks.
func seedTasks(t *testing.T, tasks ...storage.Task) func(*storage.SQLiteStore) {
	return func(s *storage.SQLiteStore) {
		for _, task := range tasks {
			must(t, s.InsertTask(task))
		}
	}
}

// eventually polls ok until it holds.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// holdStub makes stub processes wait until the returned function is called.
func holdStub(t *testing.T) (release func()) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "go")
	t.Setenv("STUB_WAIT", path)
	return func() { must(t, os.WriteFile(path, nil, 0o644)) }
}

// waitLogPrefix reads events until a log line with the prefix arrives, and
// returns the rest of that line.
func waitLogPrefix(t *testing.T, events <-chan event, prefix string) string {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev, open := <-events:
			if !open {
				t.Fatal("event stream ended")
			}
			if ev.name != eventLog {
				continue
			}
			var got logJSON
			must(t, json.Unmarshal(ev.data, &got))
			if rest, ok := strings.CutPrefix(got.Line, prefix); ok {
				return rest
			}
		case <-deadline:
			t.Fatalf("no log line starting with %q", prefix)
		}
	}
}

func TestAddTask(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	spec := filepath.Join(ts.colonyDir, "specs", "pay", "TASK.md")
	writeFile(t, spec, "# Pay\n")

	t.Run("with every field", func(t *testing.T) {
		var got taskBody
		ts.call(t, client, "POST", "/api/tasks", map[string]any{
			"description": " fix login ", "lang": "go", "base": "develop", "no_format": true,
			"spec_path": ".colony/specs/pay/TASK.md",
		}, http.StatusOK, &got)
		stored := ts.task(t, got.Task.ID)
		if stored.Description != "fix login" || stored.State != "open" || stored.Lang != "go" ||
			stored.BaseBranch != "develop" || stored.GateOverrides != "format" || stored.SpecPath != spec {
			t.Errorf("stored %+v", stored)
		}
	})

	for name, body := range map[string]any{
		"no description":     map[string]any{"lang": "go"},
		"no language":        map[string]any{"description": "x"},
		"unknown language":   map[string]any{"description": "x", "lang": "cobol"},
		"spec outside specs": map[string]any{"lang": "go", "spec_path": "../../etc/passwd"},
		"unknown field":      map[string]any{"description": "x", "lang": "go", "state": "done"},
		"wrong type":         []string{"x"},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			ts.call(t, client, "POST", "/api/tasks", body, http.StatusBadRequest, nil)
		})
	}
}

func TestTaskStateActions(t *testing.T) {
	ts := startServer(t, seedTasks(t,
		storage.Task{ID: "t1", State: "needs-fix", LastFeedback: "lint failed"},
		storage.Task{ID: "t2", State: "open"},
	))
	client := ts.login(t)

	for _, tc := range []struct{ action, want string }{{"block", "blocked"}, {"retry", "open"}, {"done", "done"}} {
		t.Run(tc.action, func(t *testing.T) {
			var got taskBody
			ts.call(t, client, "POST", "/api/tasks/t1/"+tc.action, nil, http.StatusOK, &got)
			stored := ts.task(t, "t1")
			if stored.State != tc.want || got.Task.State != tc.want {
				t.Errorf("stored state %q, returned %q, want %q", stored.State, got.Task.State, tc.want)
			}
			if stored.LastFeedback != "lint failed" {
				t.Errorf("feedback %q was not kept", stored.LastFeedback)
			}
		})
		t.Run(tc.action+" unknown task", func(t *testing.T) {
			ts.call(t, client, "POST", "/api/tasks/nope/"+tc.action, nil, http.StatusNotFound, nil)
		})
	}
	t.Run("retry an open task", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/t2/retry", nil, http.StatusConflict, nil)
	})
}

func TestDeleteTask(t *testing.T) {
	t.Setenv("COLONY_WORKTREE_BASE", t.TempDir())
	ts := startServer(t, seedTasks(t,
		storage.Task{ID: "plain", State: "open"},
		storage.Task{ID: "built", State: "blocked", Branch: "agent/built"},
	))
	client := ts.login(t)
	root := ts.opts.Root
	initRepo(t, root)
	worktree, err := module.SetupWorktreeLocal(root, module.ProjectName(root), "agent/built", "")
	must(t, err)

	for _, id := range []string{"plain", "built"} {
		var got map[string]string
		ts.call(t, client, "DELETE", "/api/tasks/"+id, nil, http.StatusOK, &got)
		if got["warning"] != "" {
			t.Errorf("delete %s: warning %q", id, got["warning"])
		}
		ts.call(t, client, "DELETE", "/api/tasks/"+id, nil, http.StatusNotFound, nil)
	}
	if _, err := os.Stat(worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still there: %v", err)
	}
	if out := git(t, root, "branch", "--list", "agent/built"); out != "" {
		t.Errorf("branch still there: %q", out)
	}

	var state stateJSON
	ts.getJSON(t, client, "/api/state", http.StatusOK, &state)
	if len(state.Tasks) != 0 || len(state.Deleted) != 2 || state.Counts.Blocked != 0 {
		t.Errorf("state after delete: %+v", state)
	}
	var detail taskDetailJSON
	ts.getJSON(t, client, "/api/tasks/built", http.StatusOK, &detail)
	if detail.Task.DeletedAt == nil {
		t.Error("deleted task has no deleted_at")
	}
}

// git runs a git command in dir and returns its output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{
		"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
	}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// initRepo makes dir a git repository with one commit.
func initRepo(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "init", "--quiet")
	git(t, dir, "commit", "--quiet", "--allow-empty", "-m", "start")
}

// enterProject makes the project's database the one pkg/fix opens.
func enterProject(t *testing.T, ts *testServer) {
	t.Helper()
	t.Setenv("COLONY_DB_PATH", "")
	t.Chdir(ts.opts.Root)
}

// fakeTools puts an executable named claude, and no other agent, on PATH.
func fakeTools(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	gitPath, err := exec.LookPath("git")
	must(t, err)
	must(t, os.Symlink(gitPath, filepath.Join(dir, "git")))
	t.Setenv("PATH", dir+":/bin:/usr/bin")
}

func TestListTools(t *testing.T) {
	fakeTools(t, "exit 0")
	ts := startServer(t, nil)
	var got map[string][]string
	ts.getJSON(t, ts.login(t), "/api/tools", http.StatusOK, &got)
	if !slices.Contains(got["tools"], "claude") {
		t.Errorf("tools = %v, want claude among them", got["tools"])
	}
}

func TestFixTask(t *testing.T) {
	fakeTools(t, "exit 0")
	blocked := func(id string) storage.Task {
		return storage.Task{ID: id, State: "blocked", LastFeedback: "tests failed"}
	}
	ts := startServer(t, seedTasks(t, blocked("retry"), blocked("hint"), blocked("escalate"), blocked("bad"),
		storage.Task{ID: "open", State: "open"}))
	client := ts.login(t)
	enterProject(t, ts)

	t.Run("retry keeps the reason", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/retry/fix", fixRequest{Mode: "retry"}, http.StatusOK, nil)
		if got := ts.task(t, "retry"); got.State != "needs-fix" || got.LastFeedback != "tests failed" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("hint reaches the agent", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/hint/fix", fixRequest{Mode: "hint", Hint: "use a mutex"}, http.StatusOK, nil)
		got := ts.task(t, "hint")
		if got.State != "needs-fix" || got.BlockHint != "use a mutex" || !strings.Contains(got.LastFeedback, "use a mutex") {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("escalate records the tool", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/escalate/fix",
			fixRequest{Mode: "escalate", Tool: "claude", Model: "opus"}, http.StatusOK, nil)
		if got := ts.task(t, "escalate"); got.State != "needs-fix" || got.BlockTool != "claude" {
			t.Errorf("got %+v", got)
		}
	})
	for name, body := range map[string]fixRequest{
		"empty hint":     {Mode: "hint", Hint: "  "},
		"unknown tool":   {Mode: "escalate", Tool: "rm"},
		"unknown mode":   {Mode: "interactive"},
		"missing mode":   {},
		"escalate blank": {Mode: "escalate"},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			ts.call(t, client, "POST", "/api/tasks/bad/fix", body, http.StatusBadRequest, nil)
			if got := ts.task(t, "bad"); got.State != "blocked" {
				t.Errorf("state changed to %q", got.State)
			}
		})
	}
	t.Run("task not blocked", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/open/fix", fixRequest{Mode: "retry"}, http.StatusConflict, nil)
	})
	t.Run("another database", func(t *testing.T) {
		t.Setenv("COLONY_DB_PATH", filepath.Join(t.TempDir(), "other.db"))
		ts.call(t, client, "POST", "/api/tasks/bad/fix", fixRequest{Mode: "retry"}, http.StatusInternalServerError, nil)
	})
}

func TestDiagnoseTask(t *testing.T) {
	t.Setenv("COLONY_WORKTREE_BASE", t.TempDir())
	ts := startServer(t, seedTasks(t,
		storage.Task{ID: "t1", State: "blocked", LastFeedback: "lint failed"},
		storage.Task{ID: "t2", State: "open"},
		storage.Task{ID: "t3", State: "blocked", LastFeedback: "lint failed", Branch: "agent/t3"},
	))
	client := ts.login(t)
	enterProject(t, ts)

	t.Run("explains a block without a worktree", func(t *testing.T) {
		var got diagnosisJSON
		ts.getJSON(t, client, "/api/tasks/t1/diagnosis", http.StatusOK, &got)
		if !strings.Contains(got.Cause, "quality gate") || got.NextStep == "" || got.Fixed || got.Error != "" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("task not blocked", func(t *testing.T) {
		ts.call(t, client, "GET", "/api/tasks/t2/diagnosis", nil, http.StatusConflict, nil)
	})
	t.Run("a repaired task goes back to the loop", func(t *testing.T) {
		root := ts.opts.Root
		initRepo(t, root)
		_, err := module.SetupWorktreeLocal(root, module.ProjectName(root), "agent/t3", "")
		must(t, err)
		fakeTools(t, "echo fixed > repaired.txt")
		var got diagnosisJSON
		ts.getJSON(t, client, "/api/tasks/t3/diagnosis", http.StatusOK, &got)
		if !got.Fixed || !strings.Contains(got.Change, "repaired.txt") {
			t.Errorf("got %+v", got)
		}
		if state := ts.task(t, "t3").State; state != "needs-fix" {
			t.Errorf("state %q, want needs-fix", state)
		}
	})
}

func TestLoopStart(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	events := openEvents(t, ts, client, "")

	t.Run("rejects bad flags", func(t *testing.T) {
		for _, fields := range []map[string]string{{"interactive": "true"}, {"bogus": "1"}, {"once": "maybe"}} {
			ts.call(t, client, "POST", "/api/loop/start", map[string]any{"fields": fields}, http.StatusBadRequest, nil)
		}
	})
	t.Run("streams output and refuses a second loop", func(t *testing.T) {
		must(t, control.WriteStopSentinel(ts.colonyDir))
		release := holdStub(t)
		body := map[string]any{"fields": map[string]string{"parallel": "2", "review": "true"}}
		ts.call(t, client, "POST", "/api/loop/start", body, http.StatusOK, nil)
		if got, want := waitLogPrefix(t, events, "argv "), `["loop","--review","--parallel","2"]`; got != want {
			t.Errorf("argv %s, want %s", got, want)
		}
		if _, err := os.Stat(filepath.Join(ts.colonyDir, control.LoopStopFile)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stale stop sentinel was kept: %v", err)
		}
		if got := control.LastLoopArgs(ts.colonyDir); !slices.Equal(got, []string{"loop", "--review", "--parallel", "2"}) {
			t.Errorf("remembered args %v", got)
		}
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusConflict, nil)
		release()
		waitLogPrefix(t, events, "✓ loop finished")
	})
	t.Run("reports a failed loop and can start again", func(t *testing.T) {
		t.Setenv("STUB_EXIT", "3")
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusOK, nil)
		if got := waitLogPrefix(t, events, "✗ loop exited: "); got != "exit status 3" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("refuses while another process runs the loop", func(t *testing.T) {
		pidFile := filepath.Join(ts.colonyDir, control.LoopPidFile)
		writeFile(t, pidFile, fmt.Sprint(os.Getpid()))
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusConflict, nil)
		must(t, os.Remove(pidFile))
	})
}

func TestLoopStopAndKill(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)

	t.Run("stop writes the sentinel", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/loop/stop", nil, http.StatusOK, nil)
		if _, err := os.Stat(filepath.Join(ts.colonyDir, control.LoopStopFile)); err != nil {
			t.Error(err)
		}
	})
	t.Run("kill without a loop", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/loop/kill", nil, http.StatusConflict, nil)
	})
	t.Run("kill ends the loop started here", func(t *testing.T) {
		holdStub(t)
		events := openEvents(t, ts, client, "")
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusOK, nil)
		ts.call(t, client, "POST", "/api/loop/kill", nil, http.StatusOK, nil)
		if got := waitLogPrefix(t, events, "✗ loop exited: "); !strings.Contains(got, "terminated") {
			t.Errorf("got %q", got)
		}
	})
	t.Run("kill ends a loop started elsewhere", func(t *testing.T) {
		cmd := exec.Command("/bin/sleep", "60")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		must(t, cmd.Start())
		writeFile(t, filepath.Join(ts.colonyDir, control.LoopPidFile), fmt.Sprint(cmd.Process.Pid))
		ts.call(t, client, "POST", "/api/loop/kill", nil, http.StatusOK, nil)
		if err := cmd.Wait(); err == nil {
			t.Error("process ended without a signal")
		}
	})
}

func TestChildrenStopWithServer(t *testing.T) {
	holdStub(t)
	root := t.TempDir()
	colonyDir := filepath.Join(root, ".colony")
	srv, err := Listen(Options{Root: root, ColonyDir: colonyDir, Store: openStore(t, colonyDir)})
	must(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ctx) }()
	ts := &testServer{Server: srv, base: strings.Split(srv.URL(), "/?")[0], colonyDir: colonyDir}
	client := ts.login(t)
	events := openEvents(t, ts, client, "")

	ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusOK, nil)
	var pid int
	_, err = fmt.Sscan(waitLogPrefix(t, events, "pid "), &pid)
	must(t, err)
	cancel()
	must(t, <-served)
	eventually(t, "the loop to end", func() bool {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	})
}

func TestActionsNeedTokenAndSameOrigin(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)

	t.Run("no token", func(t *testing.T) {
		ts.call(t, http.DefaultClient, "POST", "/api/loop/stop", nil, http.StatusUnauthorized, nil)
	})
	for _, tc := range []struct {
		name, header, value string
		want                int
	}{
		{"own page", "Origin", ts.base, http.StatusOK},
		{"page on another port", "Origin", "http://127.0.0.1:1", http.StatusForbidden},
		{"opaque origin", "Origin", "null", http.StatusForbidden},
		{"browser says same origin", "Sec-Fetch-Site", "same-origin", http.StatusOK},
		{"browser says same site", "Sec-Fetch-Site", "same-site", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, ts.base+"/api/tools", nil)
			must(t, err)
			req.Header.Set(tc.header, tc.value)
			resp, err := client.Do(req)
			must(t, err)
			defer resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("status %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestActionFuncErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"client error", failf(http.StatusConflict, "busy"), http.StatusConflict},
		{"wrapped client error", fmt.Errorf("x: %w", failf(http.StatusNotFound, "gone")), http.StatusNotFound},
		{"other error", errors.New("disk full"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h := actionFunc(func(*http.Request) (any, error) { return nil, tc.err })
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
			if rec.Code != tc.want {
				t.Errorf("status %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
