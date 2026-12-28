package server

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/google/uuid"
)

const (
	// eventJob is the SSE event for a job's output lines and its exit.
	eventJob = "job"
	// uploadsDir holds uploaded requirement files, inside the spec directory.
	uploadsDir = "uploads"
	// retryReviewCmd is the job that reviews a blocked task again.
	retryReviewCmd = "loop retry-review"
)

// jobPathFlags names, for each command a job may run, the flags holding a path.
// Those paths must stay inside a spec directory.
var jobPathFlags = map[string][]string{
	"spec-feature":     {"file"},
	"craft":            {"spec", "resume", "continue"},
	"swarm":            {"spec"},
	"task add --group": {"group"},
	retryReviewCmd:     nil,
}

// job is one colony subprocess started from the browser.
type job struct {
	id      string
	cmd     string
	argv    []string
	spec    string // slug a spec-feature job writes to, else empty
	started time.Time
	runner  *control.Runner

	mu       sync.Mutex // guards the fields below
	output   lineBuffer
	finished *time.Time
	exitCode int
	err      string
}

// jobJSON is a job with its recent output. ExitCode and FinishedAt are null
// while it runs; an exit code of -1 means it was killed.
type jobJSON struct {
	ID         string     `json:"id"`
	Cmd        string     `json:"cmd"`
	Argv       []string   `json:"argv"`
	Running    bool       `json:"running"`
	Lines      []string   `json:"lines"`
	LastSeq    int64      `json:"last_seq"`
	ExitCode   *int       `json:"exit_code"`
	Error      string     `json:"error"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// jobLineJSON is the "job" event for one output line.
type jobLineJSON struct {
	ID   string `json:"id"`
	Line string `json:"line"`
	Seq  int64  `json:"seq"`
}

// jobExitJSON is the last "job" event of a job.
type jobExitJSON struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exit_code"`
	Error    string `json:"error"`
}

func (j *job) json() jobJSON {
	j.mu.Lock()
	defer j.mu.Unlock()
	body := jobJSON{
		ID: j.id, Cmd: j.cmd, Argv: j.argv, Running: j.finished == nil,
		Lines: j.output.snapshot(), LastSeq: j.output.last,
		Error: j.err, StartedAt: j.started, FinishedAt: j.finished,
	}
	if j.finished != nil {
		code := j.exitCode
		body.ExitCode = &code
	}
	return body
}

func (j *job) running() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.finished == nil
}

type jobRequest struct {
	Cmd    string            `json:"cmd"`
	Fields map[string]string `json:"fields"`
	Args   []string          `json:"args"`
	// Files are requirement files for spec-feature, passed to it with --file.
	Files []uploadJSON `json:"files"`
}

type uploadJSON struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// startJob runs a colony command built from typed fields.
func (a *actions) startJob(r *http.Request) (any, error) {
	var req jobRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	id := uuid.New().String()
	// Uploads wait outside the spec directory, because drafting a spec fails
	// if that already exists. The path is relative to the project root, where
	// the job runs.
	staging := filepath.Join(a.opts.ColonyDir, uploadsDir, id)
	argv, err := a.jobArgv(req, staging)
	if err != nil {
		return nil, err
	}
	j := &job{id: id, cmd: req.Cmd, argv: argv, started: time.Now(), runner: control.NewRunner()}
	switch req.Cmd {
	case "spec-feature":
		j.spec = req.Args[0]
	case retryReviewCmd:
		if err := a.checkReviewable(req.Args[0]); err != nil {
			return nil, err
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if j.cmd == retryReviewCmd {
		// An approved review merges and lands the task, which the CLI only
		// coordinates within one process.
		if err := a.landingBusyLocked(); err != nil {
			return nil, err
		}
	}
	if j.spec != "" && a.specBusyLocked(j.spec) {
		return nil, failf(http.StatusConflict, "a job is already running on spec %q", j.spec)
	}
	if j.spec != "" && slices.Contains(argv, "--continue") {
		// The revision saves TASK.prev.md itself; this only fails early for a
		// spec that does not exist.
		if err := a.checkSpecExists(j.spec); err != nil {
			return nil, err
		}
	}
	if len(req.Files) > 0 {
		if err := writeUploads(staging, req.Files); err != nil {
			_ = os.RemoveAll(staging)
			return nil, err
		}
	}
	a.stopChildrenOnShutdown(r)
	if err := j.runner.Start(colonyBinary(), a.opts.Root, j.cmd, argv); err != nil {
		_ = os.RemoveAll(staging)
		return nil, err
	}
	a.jobs[id] = j
	go a.followJob(j, staging, len(req.Files) > 0)
	return j.json(), nil
}

// checkReviewable makes sure a task is blocked and has been built, so that
// there is something to review again.
func (a *actions) checkReviewable(id string) error {
	t, err := a.findTask(id)
	if err != nil {
		return err
	}
	if t.State != "blocked" {
		return failf(http.StatusConflict, "task %s is %s, not blocked", t.ID, t.State)
	}
	if t.Branch == "" {
		return failf(http.StatusConflict, "task %s has not been built yet, so there is nothing to review", t.ID)
	}
	return nil
}

// jobArgv validates the request and builds the job's command line.
func (a *actions) jobArgv(req jobRequest, staging string) ([]string, error) {
	pathFlags, ok := jobPathFlags[req.Cmd]
	if !ok {
		return nil, failf(http.StatusBadRequest, "command %q cannot be run as a job", req.Cmd)
	}
	fields := maps.Clone(req.Fields)
	if fields == nil {
		fields = make(map[string]string)
	}
	for _, name := range pathFlags {
		if strings.TrimSpace(fields[name]) == "" {
			continue
		}
		confined, err := a.confineFlag(name, fields[name])
		if err != nil {
			return nil, err
		}
		fields[name] = confined
	}

	switch req.Cmd {
	case "craft", "swarm":
		if strings.TrimSpace(fields["spec"]) == "" {
			return nil, failf(http.StatusBadRequest, "--spec is required")
		}
		if req.Cmd == "craft" {
			fields["headless"] = "true"
		}
	case "spec-feature":
		if len(req.Args) == 1 {
			if err := validNewSlug(req.Args[0]); err != nil {
				return nil, err
			}
		}
	}

	if len(req.Files) > 0 {
		if req.Cmd != "spec-feature" || fields["file"] != "" {
			return nil, failf(http.StatusBadRequest, "files are only accepted for spec-feature, without a file field")
		}
		paths, err := a.uploadPaths(staging, req.Files)
		if err != nil {
			return nil, err
		}
		fields["file"] = strings.Join(paths, ",")
	}

	argv, err := control.BuildArgv(req.Cmd, fields, req.Args)
	if err != nil {
		return nil, failf(http.StatusBadRequest, "%v", err)
	}
	if len(req.Files) > 0 && slices.Contains(argv, "--continue") {
		return nil, failf(http.StatusBadRequest, "files cannot be combined with --continue")
	}
	return argv, nil
}

// confineFlag checks a path flag's value and returns it relative to the
// project root. --file accepts several comma-separated paths.
func (a *actions) confineFlag(name, value string) (string, error) {
	paths := []string{value}
	if name == "file" {
		if strings.ContainsAny(value, "\"\r\n") { // the child parses it as CSV
			return "", failf(http.StatusBadRequest, "--file must not contain quotes or line breaks")
		}
		paths = strings.Split(value, ",")
	}
	for i, p := range paths {
		rel, err := a.confineSpecPath(strings.TrimSpace(p))
		if err != nil {
			return "", err
		}
		paths[i] = rel
	}
	return strings.Join(paths, ","), nil
}

// validNewSlug accepts a slug only if spec-feature would use it unchanged as
// the directory name; it shortens and cleans up names itself.
func validNewSlug(slug string) error {
	if err := validSlug(slug); err != nil {
		return err
	}
	if used := module.Slugify(slug); used != slug {
		return failf(http.StatusBadRequest, "spec-feature would rename %q to %q; use that name", slug, used)
	}
	return nil
}

// uploadPaths validates the uploaded file names and returns the paths they
// will be written to, relative to the project root.
func (a *actions) uploadPaths(staging string, files []uploadJSON) ([]string, error) {
	dir, err := filepath.Rel(a.opts.Root, staging)
	if err != nil {
		return nil, fmt.Errorf("locate uploads: %w", err)
	}
	seen := make(map[string]bool, len(files))
	paths := make([]string, 0, len(files))
	for _, f := range files {
		// Commas and quotes are special in the --file list. The path is
		// trimmed on the way to the child, so the name must be too.
		if f.Name == "" || len(f.Name) > 255 || strings.HasPrefix(f.Name, ".") ||
			strings.TrimSpace(f.Name) != f.Name || strings.ContainsAny(f.Name, `/\,"`) ||
			strings.ContainsFunc(f.Name, unicode.IsControl) {
			return nil, failf(http.StatusBadRequest, "invalid file name %q", f.Name)
		}
		if seen[f.Name] {
			return nil, failf(http.StatusBadRequest, "duplicate file name %q", f.Name)
		}
		seen[f.Name] = true
		paths = append(paths, filepath.Join(dir, f.Name))
	}
	return paths, nil
}

// writeUploads writes files, whose names are already validated, into dir.
func writeUploads(dir string, files []uploadJSON) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create upload directory: %w", err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), []byte(f.Content), 0o644); err != nil {
			return fmt.Errorf("save upload: %w", err)
		}
	}
	return nil
}

// specBusy reports whether a spec-feature job is rewriting the spec.
func (a *actions) specBusy(slug string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.specBusyLocked(slug)
}

func (a *actions) specBusyLocked(slug string) bool {
	for _, j := range a.jobs {
		if j.spec == slug && j.running() {
			return true
		}
	}
	return false
}

// followJob records and publishes the job's output and exit.
func (a *actions) followJob(j *job, staging string, hasUploads bool) {
	err := follow(j.runner, func(line string) { a.addJobLine(j, line) })
	if hasUploads {
		if err == nil {
			if moveErr := a.moveUploads(staging, j.spec); moveErr != nil {
				a.addJobLine(j, "could not keep the uploaded files: "+moveErr.Error())
			}
		}
		_ = os.RemoveAll(staging)
	}

	exit := jobExitJSON{ID: j.id}
	if err != nil {
		exit.ExitCode, exit.Error = -1, err.Error()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exit.ExitCode = ee.ExitCode()
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	now := time.Now()
	j.finished, j.exitCode, j.err = &now, exit.ExitCode, exit.Error
	if err := a.hub.publish(eventJob, exit); err != nil {
		slog.Error("publish job exit failed", "error", err)
	}
}

func (a *actions) addJobLine(j *job, line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := a.hub.publish(eventJob, jobLineJSON{ID: j.id, Line: line, Seq: j.output.add(line)}); err != nil {
		slog.Error("publish job line failed", "error", err)
	}
}

// moveUploads moves a finished job's uploads into its spec directory.
func (a *actions) moveUploads(staging, slug string) error {
	dir := filepath.Join(a.specsDir(), slug, uploadsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return fmt.Errorf("read uploads: %w", err)
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(staging, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("move upload: %w", err)
		}
	}
	return nil
}

// getJob replays a job's recent output and reports how it ended. Jobs are
// remembered until the server exits.
func (a *actions) getJob(r *http.Request) (any, error) {
	a.mu.Lock()
	j, ok := a.jobs[r.PathValue("id")]
	a.mu.Unlock()
	if !ok {
		return nil, failf(http.StatusNotFound, "job not found")
	}
	return j.json(), nil
}
