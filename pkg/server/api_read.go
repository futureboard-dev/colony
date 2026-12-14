package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// shippedWindow is how far back the status line's "shipped" count looks.
const shippedWindow = 24 * time.Hour

// stateJSON is the body of GET /api/state and of every "state" event.
type stateJSON struct {
	Loop   loopJSON   `json:"loop"`
	Counts countsJSON `json:"counts"`
	Tasks  []taskJSON `json:"tasks"`
	// Deleted holds deleted tasks apart, so that only history views show them.
	Deleted []taskJSON  `json:"deleted_tasks"`
	Groups  []groupJSON `json:"groups"`
}

type loopJSON struct {
	Label string `json:"label"` // "idle", "running" or "crashed"
	PID   int    `json:"pid"`
}

type countsJSON struct {
	Agents     int `json:"agents"`
	Blocked    int `json:"blocked"`
	Shipped24h int `json:"shipped_24h"`
}

type taskJSON struct {
	ID             string     `json:"id"`
	Description    string     `json:"description"`
	State          string     `json:"state"`
	SpecPath       string     `json:"spec_path"`
	BaseBranch     string     `json:"base_branch"`
	GateOverrides  []string   `json:"gate_overrides"`
	Lang           string     `json:"lang"`
	CycleCount     int        `json:"cycle_count"`
	LastFeedback   string     `json:"last_feedback"`
	ReviewFeedback string     `json:"review_feedback"`
	BlockTool      string     `json:"block_tool"`
	BlockHint      string     `json:"block_hint"`
	BlockAttempts  int        `json:"block_attempts"`
	Branch         string     `json:"branch"`
	PRURL          string     `json:"pr_url"`
	GroupID        string     `json:"group_id"`
	DependsOn      []string   `json:"depends_on"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
}

type groupJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	EpicBranch string     `json:"epic_branch"`
	BaseBranch string     `json:"base_branch"`
	Lang       string     `json:"lang"`
	State      string     `json:"state"`
	PRURL      string     `json:"pr_url"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  *time.Time `json:"updated_at"`
}

type sessionJSON struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"` // a control.SessionType value
	MissionName string     `json:"mission_name"`
	TaskID      string     `json:"task_id"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

type stepJSON struct {
	ID         int64      `json:"id"`
	SessionID  string     `json:"session_id"`
	StepNum    int        `json:"step_num"`
	SubStep    string     `json:"sub_step"`
	AgentID    string     `json:"agent_id"`
	Role       string     `json:"role"`
	InputText  string     `json:"input_text"`
	OutputJSON string     `json:"output_json"`
	Decision   string     `json:"decision"`
	Output     string     `json:"output"`
	DurationMS int64      `json:"duration_ms"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type taskDetailJSON struct {
	Task     taskJSON      `json:"task"`
	Sessions []sessionJSON `json:"sessions"`
}

type sessionsJSON struct {
	Sessions []sessionJSON `json:"sessions"`
}

type stepsJSON struct {
	Steps []stepJSON `json:"steps"`
}

// registerRead adds the read-only endpoints to the API mux.
func (s *Server) registerRead(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/tasks/{id}", s.handleTask)
	mux.HandleFunc("GET /api/sessions", s.handleSessions)
	mux.HandleFunc("GET /api/sessions/{id}/steps", s.handleSteps)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	snap, err := s.readSnapshot()
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.stateBody(snap, time.Now()))
}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tasks, err := s.opts.Store.QueryTasks(storage.TaskFilter{ID: id, IncludeDeleted: true})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if len(tasks) == 0 {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	sessions, err := s.opts.Store.QuerySessions(storage.SessionFilter{TaskID: id})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, taskDetailJSON{
		Task:     toTaskJSON(tasks[0]),
		Sessions: mapSlice(control.ApplySessions(sessions, control.SessionsFilter{}), toSessionJSON),
	})
}

// handleSessions lists sessions, newest first, narrowed by the optional type,
// status and task query parameters.
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.opts.Store.QuerySessions(storage.SessionFilter{})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	query := r.URL.Query()
	filtered := control.ApplySessions(sessions, control.SessionsFilter{
		Type:   query.Get("type"),
		Status: query.Get("status"),
		TaskID: query.Get("task"),
	})
	writeJSON(w, http.StatusOK, sessionsJSON{Sessions: mapSlice(filtered, toSessionJSON)})
}

func (s *Server) handleSteps(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sessions, err := s.opts.Store.QuerySessions(storage.SessionFilter{SessionID: id})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if len(sessions) == 0 {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	steps, err := s.opts.Store.QuerySteps(storage.StepFilter{SessionID: id})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stepsJSON{Steps: mapSlice(steps, toStepJSON)})
}

// snapshot is one read of everything the state body is derived from.
type snapshot struct {
	tasks    []storage.Task
	deleted  []storage.Task
	groups   []storage.TaskGroup
	sessions []storage.Session
}

func (s *Server) readSnapshot() (snapshot, error) {
	var snap snapshot
	tasks, err := s.opts.Store.QueryTasks(storage.TaskFilter{IncludeDeleted: true})
	if err != nil {
		return snapshot{}, err
	}
	for _, t := range tasks {
		if t.DeletedAt != nil {
			snap.deleted = append(snap.deleted, t)
		} else {
			snap.tasks = append(snap.tasks, t)
		}
	}
	if snap.groups, err = s.opts.Store.QueryGroups(storage.GroupFilter{}); err != nil {
		return snapshot{}, err
	}
	if snap.sessions, err = s.opts.Store.QuerySessions(storage.SessionFilter{}); err != nil {
		return snapshot{}, err
	}
	return snap, nil
}

// stateBody combines a snapshot with the loop's live status.
func (s *Server) stateBody(snap snapshot, now time.Time) stateJSON {
	label, pid := control.LoopState(s.opts.ColonyDir)
	return stateJSON{
		Loop:    loopJSON{Label: label, PID: pid},
		Counts:  countStatus(snap, now),
		Tasks:   mapSlice(snap.tasks, toTaskJSON),
		Deleted: mapSlice(snap.deleted, toTaskJSON),
		Groups:  mapSlice(snap.groups, toGroupJSON),
	}
}

// countStatus computes the status-line counts as of now.
func countStatus(snap snapshot, now time.Time) countsJSON {
	var c countsJSON
	for _, sess := range snap.sessions {
		if sess.Status == "running" {
			c.Agents++
		}
	}
	for _, t := range snap.tasks {
		if t.State == "blocked" {
			c.Blocked++
		}
	}
	// Deleting a task does not undo that it shipped.
	for _, t := range slices.Concat(snap.tasks, snap.deleted) {
		if t.State == "done" && t.UpdatedAt != nil && now.Sub(*t.UpdatedAt) <= shippedWindow {
			c.Shipped24h++
		}
	}
	return c
}

func toTaskJSON(t storage.Task) taskJSON {
	return taskJSON{
		ID:             t.ID,
		Description:    t.Description,
		State:          t.State,
		SpecPath:       t.SpecPath,
		BaseBranch:     t.BaseBranch,
		GateOverrides:  splitList(t.GateOverrides),
		Lang:           t.Lang,
		CycleCount:     t.CycleCount,
		LastFeedback:   t.LastFeedback,
		ReviewFeedback: t.ReviewFeedback,
		BlockTool:      t.BlockTool,
		BlockHint:      t.BlockHint,
		BlockAttempts:  t.BlockAttempts,
		Branch:         t.Branch,
		PRURL:          t.PRURL,
		GroupID:        t.GroupID,
		DependsOn:      splitList(t.DependsOn),
		CreatedAt:      t.CreatedAt,
		UpdatedAt:      t.UpdatedAt,
		DeletedAt:      t.DeletedAt,
	}
}

func toGroupJSON(g storage.TaskGroup) groupJSON {
	return groupJSON(g)
}

func toSessionJSON(s storage.Session) sessionJSON {
	return sessionJSON{
		ID:          s.ID,
		Type:        control.SessionType(s),
		MissionName: s.MissionName,
		TaskID:      s.TaskID,
		Status:      s.Status,
		StartedAt:   s.StartedAt,
		FinishedAt:  s.FinishedAt,
	}
}

func toStepJSON(st storage.Step) stepJSON {
	out := stepJSON{
		ID:         st.ID,
		SessionID:  st.SessionID,
		StepNum:    st.StepNum,
		SubStep:    st.SubStep,
		AgentID:    st.AgentID,
		Role:       st.Role,
		InputText:  st.InputText,
		OutputJSON: st.OutputJSON,
		Decision:   st.Decision,
		Output:     st.Output,
		DurationMS: st.DurationMS,
		StartedAt:  st.StartedAt,
	}
	if !st.FinishedAt.IsZero() {
		out.FinishedAt = &st.FinishedAt
	}
	return out
}

// mapSlice converts every item. The result is never nil, so it encodes as []
// rather than null.
func mapSlice[T, U any](in []T, convert func(T) U) []U {
	out := make([]U, 0, len(in))
	for _, v := range in {
		out = append(out, convert(v))
	}
	return out
}

// splitList splits a comma-joined column, dropping empty entries.
func splitList(joined string) []string {
	out := []string{}
	for part := range strings.SplitSeq(joined, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// writeJSON sends v as the response body.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("write response failed", "error", err)
	}
}

// writeError sends {"error": msg} with the given status.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeInternalError reports an unexpected failure as a 500.
func writeInternalError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, err.Error())
}
