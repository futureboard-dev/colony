package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/mission/graph"
	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/futureboard-dev/colony/pkg/prompt"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// stubAgent stands in for the claude CLI. It records its pid, working
// directory and prompt under $STUB_DIR/<worktree>.<fresh|continue>.*, then
// either finishes (continue prompt, or once $STUB_DIR/release exists) or keeps
// running until it is killed.
const stubAgent = `#!/bin/sh
case "$2" in
*"previous session was interrupted"*) kind=continue ;;
*) kind=fresh ;;
esac
rec="$STUB_DIR/$(basename "$PWD").$kind"
echo $$ > "$rec.pid"
pwd -P > "$rec.dir"
echo "$kind" >> work.txt
printf '%s' "$2" > "$rec.tmp"
mv "$rec.tmp" "$rec.prompt" # last: tests wait for it
while [ "$kind" = fresh ] && [ ! -e "$STUB_DIR/release" ]; do sleep 0.05; done
[ "$kind" = continue ] && [ -e "$STUB_DIR/fail" ] && exit 1
echo '{"type":"result","result":"finished"}'
`

// stubGH keeps the landing step from reaching the real GitHub CLI.
const stubGH = "#!/bin/sh\necho https://example.test/pr/1\n"

// taskControlEnv is a real project (git repo, local bare origin, SQLite store)
// whose agent CLI is stubAgent.
type taskControlEnv struct {
	root, stubDir string
	store         *storage.SQLiteStore
}

func newTaskControlEnv(t *testing.T) *taskControlEnv {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupMinimalProject(t, dir)
	origin := filepath.Join(t.TempDir(), "origin.git")
	runCmd(t, dir, "git", "init", "--bare", "--initial-branch=main", origin)
	runCmd(t, dir, "git", "remote", "add", "origin", origin)
	runCmd(t, dir, "git", "push", "--quiet", "origin", "main")

	bin := t.TempDir()
	for name, script := range map[string]string{"claude": stubAgent, "gh": stubGH} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	stubDir := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STUB_DIR", stubDir)
	t.Setenv("COLONY_WORKTREE_BASE", filepath.Join(t.TempDir(), "worktrees"))
	t.Chdir(dir)

	store, err := openLoopStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &taskControlEnv{root: dir, stubDir: stubDir, store: store}
}

func (e *taskControlEnv) addTask(t *testing.T, id string) {
	t.Helper()
	if err := e.store.InsertTask(storage.Task{
		ID: id, Description: id + " work", State: "open", Lang: "none", BaseBranch: "main", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}

func (e *taskControlEnv) task(t *testing.T, id string) storage.Task {
	t.Helper()
	tasks, err := e.store.QueryTasks(storage.TaskFilter{ID: id})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("query task %q: %d rows, err=%v", id, len(tasks), err)
	}
	return tasks[0]
}

func (e *taskControlEnv) worktree(task storage.Task) string {
	return module.WorktreePath(module.ProjectName(e.root), task.Branch)
}

// record returns what the stub recorded for a task's run, or "" if nothing.
func (e *taskControlEnv) record(t *testing.T, task storage.Task, suffix string) string {
	t.Helper()
	if task.Branch == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(e.stubDir, filepath.Base(task.Branch)+"."+suffix))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func (e *taskControlEnv) agentAlive(t *testing.T, task storage.Task) bool {
	t.Helper()
	pid := atoi(e.record(t, task, "fresh.pid"))
	if pid == 0 {
		t.Fatalf("no agent pid recorded for %q", task.ID)
	}
	return syscall.Kill(pid, 0) == nil
}

// release lets every running and future fresh agent finish.
func (e *taskControlEnv) release(t *testing.T) {
	t.Helper()
	writeFileForCmd(t, e.stubDir, "release", "")
}

// startLoop runs the real loop for a number of passes and returns a function
// that waits for it to end.
func (e *taskControlEnv) startLoop(t *testing.T, parallel, passes int) (wait func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := setupLoopCmd(ctx)
	prevParallel, prevPasses := loopParallel, loopMaxPasses
	loopParallel, loopMaxPasses = parallel, passes

	var loopErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		loopErr = runLoop(cmd, nil)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		loopParallel, loopMaxPasses = prevParallel, prevPasses
	})
	return func() {
		t.Helper()
		select {
		case <-done:
			if loopErr != nil {
				t.Fatalf("runLoop: %v", loopErr)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("loop did not finish")
		}
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func assertPaused(t *testing.T, e *taskControlEnv, id, branch string) {
	t.Helper()
	got := e.task(t, id)
	if got.State != "paused" || got.LastFeedback != "paused by user" {
		t.Errorf("task %q: state=%q feedback=%q, want paused by user", id, got.State, got.LastFeedback)
	}
	if got.Branch == "" || got.Branch != branch {
		t.Errorf("task %q: branch = %q, want %q kept", id, got.Branch, branch)
	}
	if got.BlockTool != "" || got.BlockAttempts != 0 {
		t.Errorf("a pause must not be recorded as a block: tool=%q attempts=%d", got.BlockTool, got.BlockAttempts)
	}
	if _, err := os.Stat(filepath.Join(e.worktree(got), "work.txt")); err != nil {
		t.Errorf("worktree and its work should be kept: %v", err)
	}
	if control.TaskStopRequested(module.ColonyDir(e.root), id) {
		t.Error("stop file should be cleared")
	}
}

func TestLoopTaskControl_StopAndContinueInParallel(t *testing.T) {
	e := newTaskControlEnv(t)
	e.addTask(t, "alpha")
	e.addTask(t, "beta")
	wait := e.startLoop(t, 2, 2)

	eventually(t, "both agents to start", func() bool {
		return e.record(t, e.task(t, "alpha"), "fresh.prompt") != "" && e.record(t, e.task(t, "beta"), "fresh.prompt") != ""
	})
	alpha, beta := e.task(t, "alpha"), e.task(t, "beta")

	if err := control.RequestTaskStop(module.ColonyDir(e.root), "alpha"); err != nil {
		t.Fatal(err)
	}
	// The stop file is cleared last, after the state is recorded.
	eventually(t, "alpha to pause", func() bool {
		return !control.TaskStopRequested(module.ColonyDir(e.root), "alpha")
	})
	assertPaused(t, e, "alpha", alpha.Branch)
	if e.agentAlive(t, alpha) {
		t.Error("the stopped task's agent should have exited")
	}
	if got := e.task(t, "beta"); got.State != "running" || !e.agentAlive(t, beta) {
		t.Errorf("beta should keep running, state=%q", got.State)
	}

	e.release(t)
	wait()
	if got := e.task(t, "beta"); got.State != "done" {
		t.Fatalf("beta: state=%q feedback=%q, want done", got.State, got.LastFeedback)
	}

	// Paused tasks are not picked up.
	if picked, err := pickNextTask(context.Background(), e.store); err != nil || picked != nil {
		t.Fatalf("a paused task must be skipped, picked %+v err=%v", picked, err)
	}

	// Continue, as the web server will: message in BlockHint, state back to open.
	const message = "keep the old API; only change the handler"
	if err := e.store.UpdateTaskBlockHint("alpha", message); err != nil {
		t.Fatal(err)
	}
	if err := e.store.UpdateTaskState("alpha", "open", control.PausedFeedback); err != nil {
		t.Fatal(err)
	}
	e.startLoop(t, 2, 1)()

	basePrompt, err := prompt.BuildContinue("none")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := e.record(t, alpha, "continue.prompt"), basePrompt+"\n\n"+message; got != want {
		t.Errorf("continue prompt = %q\nwant %q", got, want)
	}
	if got, want := e.record(t, alpha, "continue.dir"), e.record(t, alpha, "fresh.dir"); got == "" || got != want {
		t.Errorf("continued in %q, want the same workdir %q", got, want)
	}
	got := e.task(t, "alpha")
	if got.State != "done" || got.Branch != alpha.Branch {
		t.Errorf("alpha: state=%q branch=%q feedback=%q, want done on %q", got.State, got.Branch, got.LastFeedback, alpha.Branch)
	}
	if got.BlockHint != "" {
		t.Errorf("message should be cleared once used, got %q", got.BlockHint)
	}
}

func TestLoopTaskControl_SequentialLoopHonoursStop(t *testing.T) {
	e := newTaskControlEnv(t)
	e.addTask(t, "solo")
	wait := e.startLoop(t, 1, 1)
	eventually(t, "the agent to start", func() bool {
		return e.record(t, e.task(t, "solo"), "fresh.prompt") != ""
	})
	branch := e.task(t, "solo").Branch
	if err := control.RequestTaskStop(module.ColonyDir(e.root), "solo"); err != nil {
		t.Fatal(err)
	}
	wait()
	assertPaused(t, e, "solo", branch)
}

// A continued run that fails must not lose the user's message: the block retry
// hands it to the next agent.
func TestLoopTaskControl_FailedContinueKeepsMessage(t *testing.T) {
	e := newTaskControlEnv(t)
	e.addTask(t, "solo")
	wait := e.startLoop(t, 1, 1)
	eventually(t, "the agent to start", func() bool {
		return e.record(t, e.task(t, "solo"), "fresh.prompt") != ""
	})
	if err := control.RequestTaskStop(module.ColonyDir(e.root), "solo"); err != nil {
		t.Fatal(err)
	}
	wait()

	writeFileForCmd(t, e.stubDir, "fail", "")
	if err := e.store.UpdateTaskBlockHint("solo", "use postgres"); err != nil {
		t.Fatal(err)
	}
	if err := e.store.UpdateTaskState("solo", "open", control.PausedFeedback); err != nil {
		t.Fatal(err)
	}
	e.startLoop(t, 1, 1)()
	if got := e.task(t, "solo"); got.State != "blocked" || got.BlockHint != "use postgres" {
		t.Errorf("state=%q hint=%q, want blocked with the message kept", got.State, got.BlockHint)
	}
}

func TestWithTaskStop(t *testing.T) {
	waitForCancel := func(ctx context.Context) { <-ctx.Done() }
	cases := []struct {
		name         string
		stop         bool // request a stop before the work starts
		interrupt    bool // cancel the loop's own context instead
		work         func(ctx context.Context, s *storage.SQLiteStore) error
		wantState    string
		wantFeedback string
		wantErr      bool
	}{
		{
			name: "error caused by the stop is a pause", stop: true,
			work: func(ctx context.Context, _ *storage.SQLiteStore) error {
				waitForCancel(ctx)
				return errors.New("killed")
			},
			wantState: "paused", wantFeedback: "paused by user",
		},
		{
			name: "a block recorded while stopping is a pause", stop: true,
			work: func(ctx context.Context, s *storage.SQLiteStore) error {
				waitForCancel(ctx)
				return s.UpdateTaskState("t1", "blocked", "fetch failed")
			},
			wantState: "paused", wantFeedback: "paused by user",
		},
		{
			name: "a task that finished anyway stays done", stop: true,
			work: func(ctx context.Context, s *storage.SQLiteStore) error {
				waitForCancel(ctx)
				return s.UpdateTaskState("t1", "done", "pr-url")
			},
			wantState: "done", wantFeedback: "pr-url",
		},
		{
			name: "loop interrupt is not a pause", interrupt: true,
			work: func(ctx context.Context, s *storage.SQLiteStore) error {
				waitForCancel(ctx)
				return s.UpdateTaskState("t1", "needs-fix", "")
			},
			wantState: "needs-fix",
		},
		{
			name:      "real failure is passed on",
			work:      func(context.Context, *storage.SQLiteStore) error { return errors.New("boom") },
			wantState: "running", wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := openBlockTestStore(t)
			task := storage.Task{ID: "t1", State: "running", CreatedAt: time.Now()}
			if err := store.InsertTask(task); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if tc.stop {
				if err := control.RequestTaskStop(dir, "t1"); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if tc.interrupt {
				cancel()
			}

			err := withTaskStop(ctx, dir, store, &task, io.Discard, func(ctx context.Context) error { return tc.work(ctx, store) })
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
			tasks, qerr := store.QueryTasks(storage.TaskFilter{ID: "t1"})
			if qerr != nil || len(tasks) != 1 {
				t.Fatalf("query: %v", qerr)
			}
			if tasks[0].State != tc.wantState || tasks[0].LastFeedback != tc.wantFeedback {
				t.Errorf("state=%q feedback=%q, want %q %q", tasks[0].State, tasks[0].LastFeedback, tc.wantState, tc.wantFeedback)
			}
			if control.TaskStopRequested(dir, "t1") {
				t.Error("stop file should not outlive the run")
			}
		})
	}
}

func TestBlockTask_StoppedTaskIsNotBlocked(t *testing.T) {
	store := openBlockTestStore(t)
	task := storage.Task{ID: "t1", State: "running", CreatedAt: time.Now()}
	if err := store.InsertTask(task); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(errTaskStopped)
	var log bytes.Buffer
	if err := blockTask(ctx, nil, store, &task, graph.RoleFixer, "gate failed", "", &log); err != nil {
		t.Fatal(err)
	}
	tasks, err := store.QueryTasks(storage.TaskFilter{ID: "t1"})
	if err != nil || len(tasks) != 1 {
		t.Fatalf("query: %v", err)
	}
	if tasks[0].State != "running" || log.Len() != 0 {
		t.Errorf("state=%q log=%q, want the block ignored", tasks[0].State, log.String())
	}
}

func TestContinuedFromPause(t *testing.T) {
	base := storage.Task{State: "open", Branch: "agent/x", LastFeedback: "paused by user"}
	cases := []struct {
		name   string
		edit   func(*storage.Task)
		branch string
		want   bool
	}{
		{"continued", func(*storage.Task) {}, "agent/x", true},
		{"worktree gone, new branch", func(*storage.Task) {}, "agent/y", false},
		{"never built", func(t *storage.Task) { t.Branch = "" }, "", false},
		{"other feedback", func(t *storage.Task) { t.LastFeedback = "gate failed" }, "agent/x", false},
		{"needs-fix", func(t *storage.Task) { t.State = "needs-fix" }, "agent/x", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := base
			tc.edit(&task)
			if got := continuedFromPause(&task, tc.branch); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// The pause marker is not feedback: neither the reviewer nor a rebuilt task
// should be told to address it.
func TestPausedMarkerIsNotFeedback(t *testing.T) {
	task := storage.Task{State: "needs-fix", LastFeedback: "paused by user"}
	if got := reviewChecklist(&task); got != "" {
		t.Errorf("review checklist = %q, want empty", got)
	}
	if got := withPriorFeedback("spec", &task); strings.Contains(got, "paused") {
		t.Errorf("builder input = %q, want no pause marker", got)
	}
	task.ReviewFeedback = "1. stub at a.go:3"
	if got := reviewChecklist(&task); got != task.ReviewFeedback {
		t.Errorf("review checklist = %q, want the open findings", got)
	}
}
