package server

import (
	"net/http"
	"slices"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// init chains the Running screen's endpoints onto those of api_actions.go. Go
// runs the init functions of a package in file name order, so that file's hook
// is already in place here.
func init() {
	registerOthers := registerActions
	registerActions = func(mux *http.ServeMux, s *Server) {
		registerOthers(mux, s)
		mux.HandleFunc("GET /api/runs", s.handleRuns)
		mux.HandleFunc("GET /api/loop/args", s.handleLoopArgs)
	}
}

// runJSON is one craft or swarm run.
type runJSON struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"` // "craft" or "swarm"
	Language   string     `json:"language"`
	Model      string     `json:"model"`
	Mode       string     `json:"mode"` // swarm mode; empty for craft
	Branch     string     `json:"branch"`
	Status     string     `json:"status"` // "running", "complete" or "blocked"
	Approved   int        `json:"approved"`
	Rejected   int        `json:"rejected"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type runsJSON struct {
	Runs []runJSON `json:"runs"`
}

type loopArgsJSON struct {
	Args []string `json:"args"` // starts with "loop"
}

// handleRuns lists the craft and swarm runs, newest first.
func (s *Server) handleRuns(w http.ResponseWriter, _ *http.Request) {
	runs, err := s.opts.Store.QueryRuns(storage.RunFilter{})
	if err != nil {
		writeInternalError(w, err)
		return
	}
	slices.Reverse(runs)
	writeJSON(w, http.StatusOK, runsJSON{Runs: mapSlice(runs, toRunJSON)})
}

// handleLoopArgs returns the arguments the loop was last started with, whether
// from here or from the TUI.
func (s *Server) handleLoopArgs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, loopArgsJSON{Args: control.LastLoopArgs(s.opts.ColonyDir)})
}

func toRunJSON(r storage.Run) runJSON {
	return runJSON{
		ID:         r.ID,
		Kind:       r.Kind,
		Language:   r.Language,
		Model:      r.Model,
		Mode:       r.Mode,
		Branch:     r.Branch,
		Status:     r.Status,
		Approved:   r.Approved,
		Rejected:   r.Rejected,
		StartedAt:  r.StartedAt,
		FinishedAt: r.FinishedAt,
	}
}
