package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/fix"
	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/futureboard-dev/colony/pkg/storage"
	"github.com/google/uuid"
)

// maxBodyBytes bounds a request body; uploaded requirement files are the only
// large ones.
const maxBodyBytes = 10 << 20

// colonyBinary resolves the executable run for the loop and for jobs.
// Overridable in tests, where the running executable is the test binary.
var colonyBinary = control.ColonyBinary

func init() {
	registerActions = func(mux *http.ServeMux, s *Server) { newActions(s).register(mux) }
}

// actions holds what the action endpoints need beyond the Server: the child
// processes it started and the per-agent logs.
type actions struct {
	*Server
	agents *agentLogs

	mu   sync.Mutex // guards loop and jobs
	loop *control.Runner
	jobs map[string]*job

	specMu       sync.Mutex // serializes edits of TASK.md
	shutdownHook sync.Once
}

func newActions(s *Server) *actions {
	a := &actions{Server: s, jobs: make(map[string]*job)}
	a.agents = newAgentLogs(s.opts.Store, s.hub, a.loopRunning)
	go a.agents.watch()
	return a
}

// register adds every endpoint that acts on the project.
func (a *actions) register(mux *http.ServeMux) {
	for pattern, h := range map[string]actionFunc{
		"POST /api/tasks":                       a.addTask,
		"POST /api/tasks/{id}/retry":            a.retryTask,
		"POST /api/tasks/{id}/block":            a.blockTask,
		"POST /api/tasks/{id}/done":             a.markTaskDone,
		"DELETE /api/tasks/{id}":                a.deleteTask,
		"POST /api/tasks/{id}/fix":              a.fixTask,
		"GET /api/tasks/{id}/diagnosis":         a.diagnoseTask,
		"GET /api/tools":                        a.listTools,
		"POST /api/loop/start":                  a.startLoop,
		"POST /api/loop/stop":                   a.stopLoop,
		"POST /api/loop/kill":                   a.killLoop,
		"POST /api/jobs":                        a.startJob,
		"GET /api/jobs/{id}":                    a.getJob,
		"GET /api/specs":                        a.listSpecs,
		"GET /api/specs/{slug}":                 a.getSpec,
		"POST /api/specs/{slug}/notes":          a.addNote,
		"DELETE /api/specs/{slug}/notes/{line}": a.deleteNote,
		"GET /api/agents":                       a.listAgents,
		"GET /api/agents/{task}/log":            a.getAgentLog,
		"POST /api/tasks/{id}/stop":             a.stopTask,
		"POST /api/tasks/{id}/continue":         a.continueTask,
		"POST /api/ask":                         a.ask,
	} {
		mux.Handle(pattern, h)
	}
}

// actionFunc handles one request and returns its JSON response body. An error
// is sent with the status of its statusError, or as a 500.
type actionFunc func(r *http.Request) (any, error)

// ServeHTTP implements http.Handler.
func (f actionFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross-origin request not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := f(r)
	var se *statusError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, body)
	case errors.As(err, &se):
		writeError(w, se.status, se.msg)
	default:
		writeInternalError(w, err)
	}
}

// sameOrigin rejects requests sent by other pages. Cookies ignore ports, so a
// page on another localhost port would otherwise act with the user's token.
// It covers GET too, because a diagnosis runs an agent.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // not a browser's cross-origin request
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

// statusError is a failure the client caused or can act on.
type statusError struct {
	status int
	msg    string
}

// Error implements error.
func (e *statusError) Error() string { return e.msg }

// failf builds a statusError.
func failf(status int, format string, args ...any) error {
	return &statusError{status: status, msg: fmt.Sprintf(format, args...)}
}

// readJSON decodes the request body into v. An empty body leaves v unchanged.
func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return failf(http.StatusBadRequest, "invalid request body: %v", err)
	}
	return nil
}

// taskBody is the response of every endpoint that changes one task.
type taskBody struct {
	Task taskJSON `json:"task"`
}

// findTask loads one task, or fails with 404.
func (a *actions) findTask(id string) (storage.Task, error) {
	tasks, err := a.opts.Store.QueryTasks(storage.TaskFilter{ID: id})
	if err != nil {
		return storage.Task{}, fmt.Errorf("query task: %w", err)
	}
	if id == "" || len(tasks) == 0 {
		return storage.Task{}, failf(http.StatusNotFound, "task not found")
	}
	return tasks[0], nil
}

// taskResponse re-reads a task after a change.
func (a *actions) taskResponse(id string) (any, error) {
	t, err := a.findTask(id)
	if err != nil {
		return nil, err
	}
	return taskBody{Task: toTaskJSON(t)}, nil
}

type addTaskRequest struct {
	Description string `json:"description"`
	SpecPath    string `json:"spec_path"`
	Lang        string `json:"lang"`
	Base        string `json:"base"`
	NoFormat    bool   `json:"no_format"`
}

// addTask queues a single task, with the same rules as `colony task add`.
func (a *actions) addTask(r *http.Request) (any, error) {
	var req addTaskRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	description := strings.TrimSpace(req.Description)
	if description == "" && req.SpecPath == "" {
		return nil, failf(http.StatusBadRequest, "description or spec_path is required")
	}
	if req.Lang == "" {
		return nil, failf(http.StatusBadRequest, "lang is required")
	}
	if _, err := module.CommandsFor(req.Lang); err != nil {
		return nil, failf(http.StatusBadRequest, "%v", err)
	}
	task := storage.Task{
		ID:          uuid.New().String(),
		Description: description,
		BaseBranch:  strings.TrimSpace(req.Base),
		Lang:        req.Lang,
		State:       "open",
	}
	if req.NoFormat {
		task.GateOverrides = "format"
	}
	if req.SpecPath != "" {
		rel, err := a.confineSpecPath(req.SpecPath)
		if err != nil {
			return nil, err
		}
		task.SpecPath = filepath.Join(a.opts.Root, rel)
	}
	if err := a.opts.Store.InsertTask(task); err != nil {
		return nil, fmt.Errorf("insert task: %w", err)
	}
	return a.taskResponse(task.ID)
}

// retryTask re-queues a task, keeping its feedback for the agent.
func (a *actions) retryTask(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if t.State == "open" {
		return nil, failf(http.StatusConflict, "task %s is already open", t.ID)
	}
	return a.setTaskState(t, "open")
}

// blockTask parks a task so the loop skips it.
func (a *actions) blockTask(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return a.setTaskState(t, "blocked")
}

// markTaskDone closes a task without running the loop.
func (a *actions) markTaskDone(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return a.setTaskState(t, "done")
}

// setTaskState moves a task to state, keeping its feedback.
func (a *actions) setTaskState(t storage.Task, state string) (any, error) {
	if err := a.opts.Store.UpdateTaskState(t.ID, state, t.LastFeedback); err != nil {
		return nil, fmt.Errorf("update task: %w", err)
	}
	return a.taskResponse(t.ID)
}

// deleteTask takes a task out of the queue, keeping it as history, and removes
// its worktree and branch. A failed worktree cleanup does not stop the delete;
// it is reported as a warning.
func (a *actions) deleteTask(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	warning := ""
	if t.Branch != "" {
		root := a.opts.Root
		if err := module.RemoveWorktree(root, module.ProjectName(root), t.Branch, true); err != nil {
			warning = "worktree cleanup: " + err.Error()
		}
	}
	if err := a.opts.Store.DeleteTask(t.ID); err != nil {
		return nil, fmt.Errorf("delete task: %w", err)
	}
	return map[string]string{"warning": warning}, nil
}

// findBlockedTask loads a task for the recovery actions, which pkg/fix runs on
// blocked tasks only.
func (a *actions) findBlockedTask(id string) (storage.Task, error) {
	t, err := a.findTask(id)
	if err != nil {
		return storage.Task{}, err
	}
	if t.State != "blocked" {
		return storage.Task{}, failf(http.StatusConflict, "task %s is %s, not blocked", t.ID, t.State)
	}
	return t, a.checkFixStore()
}

// checkFixStore makes sure pkg/fix, which opens the database relative to the
// current directory or from COLONY_DB_PATH, uses the same one as this server.
func (a *actions) checkFixStore() error {
	own, err := os.Stat(filepath.Join(a.opts.ColonyDir, "missions.db"))
	if err != nil {
		return fmt.Errorf("find project database: %w", err)
	}
	if used, err := os.Stat(storage.DefaultDBPath()); err != nil || !os.SameFile(own, used) {
		return fmt.Errorf("fix actions would use another database (%s): start colony serve in %s without COLONY_DB_PATH",
			storage.DefaultDBPath(), a.opts.Root)
	}
	return nil
}

type fixRequest struct {
	Mode  string `json:"mode"` // "retry", "hint" or "escalate"
	Hint  string `json:"hint"`
	Tool  string `json:"tool"`
	Model string `json:"model"`
}

// fixTask sends a blocked task back to the loop, optionally with a hint or
// another tool and model.
func (a *actions) fixTask(r *http.Request) (any, error) {
	var req fixRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	t, err := a.findBlockedTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	fixReq := fix.Request{TaskID: t.ID, Reason: t.LastFeedback, Flow: "fix"}
	switch req.Mode {
	case "retry":
	case "hint":
		if fixReq.Hint = strings.TrimSpace(req.Hint); fixReq.Hint == "" {
			return nil, failf(http.StatusBadRequest, "hint is required")
		}
	case "escalate":
		tools, err := fix.InstalledTools(r.Context())
		if err != nil {
			return nil, fmt.Errorf("list tools: %w", err)
		}
		if !slices.Contains(tools, fix.Tool(req.Tool)) {
			return nil, failf(http.StatusBadRequest, "tool %q is not installed", req.Tool)
		}
		fixReq.Choice = fix.Choice{Tool: fix.Tool(req.Tool), Model: strings.TrimSpace(req.Model)}
		if err := a.opts.Store.UpdateTaskBlockTool(t.ID, req.Tool); err != nil {
			return nil, fmt.Errorf("record tool: %w", err)
		}
	default:
		return nil, failf(http.StatusBadRequest, "mode must be retry, hint or escalate")
	}
	if err := fix.Retry(r.Context(), fixReq); err != nil {
		return nil, err
	}
	return a.taskResponse(t.ID)
}

// diagnosisJSON explains why a task is blocked. Fixed means the unattended
// attempt repaired it, and the task was sent back to the loop.
type diagnosisJSON struct {
	Cause    string `json:"cause"`
	NextStep string `json:"next_step"`
	Fixed    bool   `json:"fixed"`
	Change   string `json:"change"`
	// Error says why the attempt failed; Cause then comes from the stored
	// feedback alone.
	Error string `json:"error"`
}

// diagnoseTask runs the one automatic attempt a block gets, or explains the
// block if that was used up. The attempt can take minutes; it ends early when
// the client disconnects.
func (a *actions) diagnoseTask(r *http.Request) (any, error) {
	t, err := a.findBlockedTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	req := fix.Request{
		TaskID: t.ID, Description: t.Description, Reason: t.LastFeedback, Flow: "fix",
		Choice: fix.Choice{Tool: fix.Tool(t.BlockTool)},
	}
	if t.Branch != "" {
		req.Worktree = module.WorktreePath(module.ProjectName(a.opts.Root), t.Branch)
	}
	diag, err := fix.Diagnose(r.Context(), req)
	if err != nil {
		body := diagnosisJSON{Cause: t.LastFeedback, Error: err.Error()}
		if expl, explErr := fix.Explain(r.Context(), req); explErr == nil {
			body.Cause, body.NextStep = expl.Cause, expl.NextStep
		}
		return body, nil
	}
	if diag.Fixed {
		// The user may have acted on the task while the attempt was running.
		if now, err := a.findTask(t.ID); err != nil {
			return nil, err
		} else if now.State == "blocked" {
			if err := fix.Retry(r.Context(), fix.Request{TaskID: t.ID, Reason: t.LastFeedback, Flow: "fix"}); err != nil {
				return nil, err
			}
		}
	}
	return diagnosisJSON{
		Cause: diag.Explanation.Cause, NextStep: diag.Explanation.NextStep,
		Fixed: diag.Fixed, Change: diag.Change,
	}, nil
}

// listTools lists the agent tools a blocked task can be escalated to.
func (a *actions) listTools(r *http.Request) (any, error) {
	tools, err := fix.InstalledTools(r.Context())
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	return map[string][]string{
		"tools": mapSlice(tools, func(t fix.Tool) string { return string(t) }),
	}, nil
}

// loopRunning reports whether a loop started by this server is running.
func (a *actions) loopRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loop != nil && a.loop.Running()
}

// startLoop runs `colony loop` with the given flags and streams its output as
// log events.
func (a *actions) startLoop(r *http.Request) (any, error) {
	var req struct {
		Fields map[string]string `json:"fields"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	argv, err := control.BuildArgv("loop", req.Fields, nil)
	if err != nil {
		return nil, failf(http.StatusBadRequest, "%v", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.landingBusyLocked(); err != nil {
		return nil, err
	}
	// A stale sentinel from a previous stop would halt the new run immediately.
	control.ClearStopSentinel(a.opts.ColonyDir)
	a.stopChildrenOnShutdown(r)
	runner := control.NewRunner()
	if err := runner.Start(colonyBinary(), a.opts.Root, "loop", argv); err != nil {
		return nil, err
	}
	a.loop = runner
	control.RememberLoopArgs(a.opts.ColonyDir, argv)
	go a.followLoop(runner)
	return map[string][]string{"argv": argv}, nil
}

// landingBusyLocked fails while a loop, whoever started it, or a review retry
// is running. Both can land tasks, so only one of them may run at a time.
func (a *actions) landingBusyLocked() error {
	if a.loop != nil && a.loop.Running() {
		return failf(http.StatusConflict, "the loop is already running")
	}
	if label, pid := control.LoopState(a.opts.ColonyDir); label == "running" {
		return failf(http.StatusConflict, "a loop is already running (pid %d)", pid)
	}
	for _, j := range a.jobs {
		if j.cmd == retryReviewCmd && j.running() {
			return failf(http.StatusConflict, "a review retry is already running")
		}
	}
	return nil
}

// followLoop publishes the loop's output, then how it ended.
func (a *actions) followLoop(runner *control.Runner) {
	publish := func(line string) {
		if err := a.hub.publish(eventLog, logJSON{Line: line}); err != nil {
			slog.Error("publish loop output failed", "error", err)
		}
	}
	if err := follow(runner, publish); err != nil {
		publish("✗ loop exited: " + err.Error())
		return
	}
	publish("✓ loop finished")
}

// follow passes each output line of a started runner to emit, and returns the
// child's exit error after the last one.
func follow(runner *control.Runner, emit func(string)) error {
	exited := make(chan error, 1)
	go func() { exited <- runner.Wait() }()
	for {
		select {
		case line := <-runner.Lines():
			emit(line)
		case err := <-exited:
			for {
				select {
				case line := <-runner.Lines():
					emit(line)
				default:
					return err
				}
			}
		}
	}
}

// stopLoop asks the loop, whoever started it, to exit after its current task.
func (a *actions) stopLoop(_ *http.Request) (any, error) {
	if err := control.WriteStopSentinel(a.opts.ColonyDir); err != nil {
		return nil, fmt.Errorf("stop loop: %w", err)
	}
	return struct{}{}, nil
}

// killLoop terminates the loop now: the one this server started, or else the
// one named by the pid file.
func (a *actions) killLoop(_ *http.Request) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.loop != nil && a.loop.Running() {
		if err := a.loop.Signal(syscall.SIGTERM); err != nil {
			return nil, fmt.Errorf("kill loop: %w", err)
		}
		return struct{}{}, nil
	}
	if err := control.KillLoop(a.opts.ColonyDir); err != nil {
		return nil, failf(http.StatusConflict, "%v", err)
	}
	return struct{}{}, nil
}

// stopChildrenOnShutdown arranges for the loop and jobs to be terminated with
// the server: they write to its pipes, so they cannot outlive it anyway, and a
// signal lets the loop put its tasks back in the queue.
func (a *actions) stopChildrenOnShutdown(r *http.Request) {
	srv, ok := r.Context().Value(http.ServerContextKey).(*http.Server)
	if !ok {
		return
	}
	a.shutdownHook.Do(func() { srv.RegisterOnShutdown(a.stopChildren) })
}

func (a *actions) stopChildren() {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Signal fails only for a child that has already exited.
	if a.loop != nil {
		_ = a.loop.Signal(syscall.SIGTERM)
	}
	for _, j := range a.jobs {
		_ = j.runner.Signal(syscall.SIGTERM)
	}
}
