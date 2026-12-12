package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

const (
	// eventAgent is the SSE event carrying one output line of one task.
	eventAgent = "agent"
	// bufferLines is how many recent lines are kept per agent and per job.
	bufferLines = 2000
	// taskCacheTTL bounds how stale the task list used to attribute lines may
	// be, so a burst of output does not query the store once per line.
	taskCacheTTL = 100 * time.Millisecond
)

// lineBuffer keeps the most recent bufferLines lines. Lines are numbered from
// 1, so a client can join a replay and the live events without duplicates.
type lineBuffer struct {
	lines []string
	last  int64
}

// add appends a line and returns its number.
func (b *lineBuffer) add(line string) int64 {
	b.last++
	b.lines = append(b.lines, line)
	if len(b.lines) > bufferLines {
		b.lines = b.lines[len(b.lines)-bufferLines:]
	}
	return b.last
}

// snapshot copies the kept lines; it is never nil.
func (b *lineBuffer) snapshot() []string {
	return append([]string{}, b.lines...)
}

// agentLineJSON is the body of an "agent" event.
type agentLineJSON struct {
	Task string `json:"task"`
	Line string `json:"line"`
	Seq  int64  `json:"seq"`
}

// agentLogs splits the loop's output into one buffer per task.
type agentLogs struct {
	store *storage.SQLiteStore
	hub   *hub
	// loopRunning reports whether the loop's whole output is being streamed.
	loopRunning func() bool

	mu      sync.Mutex // guards buffers
	buffers map[string]*lineBuffer

	// Task cache, used only by the goroutine that calls add.
	tasks    []storage.Task
	loadedAt time.Time
}

func newAgentLogs(store *storage.SQLiteStore, h *hub, loopRunning func() bool) *agentLogs {
	return &agentLogs{store: store, hub: h, loopRunning: loopRunning, buffers: make(map[string]*lineBuffer)}
}

// watch feeds every log event into the buffers: the hub carries both the
// output of a loop started here and the tail of loop.log. It runs as long as
// the process.
func (l *agentLogs) watch() {
	var lastID int64
	handle := func(ev event) {
		if ev.name != eventLog {
			return
		}
		lastID = ev.id
		var body logJSON
		if err := json.Unmarshal(ev.data, &body); err != nil {
			slog.Error("decode log event failed", "error", err)
			return
		}
		l.add(body.Line)
	}
	for {
		replay, events, cancel := l.hub.subscribe(lastID)
		for _, ev := range replay {
			handle(ev)
		}
		// The hub closes the channel if this falls behind; start over then.
		for ev := range events {
			handle(ev)
		}
		cancel()
	}
}

// add stores and publishes a line of loop output, if it belongs to a task.
func (l *agentLogs) add(line string) {
	task, text := l.attribute(line)
	if task == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	buf := l.buffers[task]
	if buf == nil {
		buf = &lineBuffer{}
		l.buffers[task] = buf
	}
	if err := l.hub.publish(eventAgent, agentLineJSON{Task: task, Line: text, Seq: buf.add(text)}); err != nil {
		slog.Error("publish agent line failed", "error", err)
	}
}

// attribute returns the ID of the task that printed line, and the line without
// its label. Without --parallel the loop prints no labels; the output of a loop
// started here then belongs to the one running task. Other unlabelled lines
// belong to no task.
func (l *agentLogs) attribute(line string) (task, text string) {
	if label, rest, ok := splitLabel(line); ok {
		if id := l.taskByLabel(label); id != "" {
			return id, rest
		}
	}
	if !l.loopRunning() {
		return "", ""
	}
	for _, t := range l.currentTasks() {
		if t.State != "running" {
			continue
		}
		if task != "" {
			return "", "" // several are running: it could be any of them
		}
		task = t.ID
	}
	return task, line
}

// taskByLabel finds the task whose worker prints label. Groups can share part
// names, so a running task wins, then the most recently updated one.
func (l *agentLogs) taskByLabel(label string) string {
	var best *storage.Task
	for _, t := range l.currentTasks() {
		if workerLabel(t) == label && (best == nil || !fresher(*best, t)) {
			best = &t
		}
	}
	if best == nil {
		return ""
	}
	return best.ID
}

// fresher reports whether a is the likelier source of output than b.
func fresher(a, b storage.Task) bool {
	if aRuns, bRuns := a.State == "running", b.State == "running"; aRuns != bRuns {
		return aRuns
	}
	if a.UpdatedAt == nil || b.UpdatedAt == nil {
		return a.UpdatedAt != nil
	}
	return a.UpdatedAt.After(*b.UpdatedAt)
}

// currentTasks returns the task list, at most taskCacheTTL old.
func (l *agentLogs) currentTasks() []storage.Task {
	if time.Since(l.loadedAt) < taskCacheTTL {
		return l.tasks
	}
	tasks, err := l.store.QueryTasks(storage.TaskFilter{})
	if err != nil {
		slog.Error("read tasks for agent logs failed", "error", err)
		return l.tasks
	}
	l.tasks, l.loadedAt = tasks, time.Now()
	return tasks
}

// replay returns a task's kept lines and the number of the last one.
func (l *agentLogs) replay(task string) ([]string, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	buf := l.buffers[task]
	if buf == nil {
		return []string{}, 0
	}
	return buf.snapshot(), buf.last
}

// splitLabel splits the "[label] text" format of output.PrefixWriter.
func splitLabel(line string) (label, text string, ok bool) {
	rest, ok := strings.CutPrefix(line, "[")
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "] ")
}

// workerLabel is the label the loop prints for a task. It must match
// workerLabel in pkg/cmd/loop.go, which this package cannot import.
func workerLabel(t storage.Task) string {
	if t.GroupID != "" && t.SpecPath != "" {
		base := filepath.Base(t.SpecPath)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return t.ID
}

// agentJSON is one running agent. Session is empty and StartedAt null until
// the task's session is recorded.
type agentJSON struct {
	Task      string     `json:"task"`
	Label     string     `json:"label"`
	Session   string     `json:"session"`
	StartedAt *time.Time `json:"started_at"`
}

// listAgents lists the tasks an agent is working on.
func (a *actions) listAgents(_ *http.Request) (any, error) {
	snap, err := a.readSnapshot()
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	running := make(map[string]storage.Session)
	for _, sess := range snap.sessions { // oldest first, so the newest wins
		if sess.Status == "running" && sess.TaskID != "" {
			running[sess.TaskID] = sess
		}
	}
	agents := []agentJSON{}
	for _, t := range snap.tasks {
		sess, ok := running[t.ID]
		if !ok && t.State != "running" {
			continue
		}
		agent := agentJSON{Task: t.ID, Label: workerLabel(t), Session: sess.ID}
		if ok {
			agent.StartedAt = &sess.StartedAt
		}
		agents = append(agents, agent)
	}
	return map[string][]agentJSON{"agents": agents}, nil
}

// agentLogJSON is the body of GET /api/agents/{task}/log.
type agentLogJSON struct {
	Task    string   `json:"task"`
	Lines   []string `json:"lines"`
	LastSeq int64    `json:"last_seq"`
}

// getAgentLog replays a task's recent output.
func (a *actions) getAgentLog(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("task"))
	if err != nil {
		return nil, err
	}
	lines, last := a.agents.replay(t.ID)
	return agentLogJSON{Task: t.ID, Lines: lines, LastSeq: last}, nil
}

// stopTask asks the loop to stop one running task. The loop pauses it.
func (a *actions) stopTask(r *http.Request) (any, error) {
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	// A stop file for a task that is not running would pause its next run.
	if t.State != "running" {
		return nil, failf(http.StatusConflict, "task %s is %s, not running", t.ID, t.State)
	}
	if err := control.RequestTaskStop(a.opts.ColonyDir, t.ID); err != nil {
		return nil, fmt.Errorf("stop task: %w", err)
	}
	return struct{}{}, nil
}

// continueTask re-queues a paused task with an optional message. The loop then
// resumes it in its worktree.
func (a *actions) continueTask(r *http.Request) (any, error) {
	var req struct {
		Message string `json:"message"`
	}
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	t, err := a.findTask(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if t.State != control.StatePaused {
		return nil, failf(http.StatusConflict, "task %s is %s, not paused", t.ID, t.State)
	}
	// A leftover stop file would pause the task again straight away.
	if err := control.ClearTaskStop(a.opts.ColonyDir, t.ID); err != nil {
		return nil, fmt.Errorf("continue task: %w", err)
	}
	// Written even when empty, to drop the hint of an earlier block.
	if err := a.opts.Store.UpdateTaskBlockHint(t.ID, strings.TrimSpace(req.Message)); err != nil {
		return nil, fmt.Errorf("record message: %w", err)
	}
	// This exact feedback makes the loop continue instead of building afresh.
	if err := a.opts.Store.UpdateTaskState(t.ID, "open", control.PausedFeedback); err != nil {
		return nil, fmt.Errorf("continue task: %w", err)
	}
	return a.taskResponse(t.ID)
}
