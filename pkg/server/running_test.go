package server

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

func TestRuns(t *testing.T) {
	start := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	end := start.Add(20 * time.Minute)
	ts := startServer(t, func(store *storage.SQLiteStore) {
		must(t, store.InsertRun(storage.Run{ID: "craft-1", Kind: "craft", Language: "go", Status: "running", StartedAt: start}))
		must(t, store.UpdateRun(storage.Run{ID: "craft-1", Status: "complete", Branch: "agent/x", FinishedAt: &end}))
		must(t, store.InsertRun(storage.Run{ID: "swarm-1", Kind: "swarm", Mode: "full", Status: "running", StartedAt: end}))
	})
	client := ts.login(t)

	t.Run("newest first", func(t *testing.T) {
		var got runsJSON
		ts.getJSON(t, client, "/api/runs", http.StatusOK, &got)
		want := []runJSON{
			{ID: "swarm-1", Kind: "swarm", Mode: "full", Status: "running", StartedAt: end},
			{ID: "craft-1", Kind: "craft", Language: "go", Branch: "agent/x", Status: "complete", StartedAt: start, FinishedAt: &end},
		}
		if !reflect.DeepEqual(got.Runs, want) {
			t.Errorf("runs = %+v, want %+v", got.Runs, want)
		}
	})
	t.Run("store failure", func(t *testing.T) {
		must(t, ts.store.Close())
		var got map[string]string
		ts.getJSON(t, client, "/api/runs", http.StatusInternalServerError, &got)
		if got["error"] == "" {
			t.Error("no error message")
		}
	})
}

func TestRunsEmpty(t *testing.T) {
	ts := startServer(t, nil)
	var got map[string]any
	ts.getJSON(t, ts.login(t), "/api/runs", http.StatusOK, &got)
	if list, ok := got["runs"].([]any); !ok || len(list) != 0 {
		t.Errorf("runs = %v, want []", got["runs"])
	}
}

func TestLoopArgs(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	check := func(want ...string) {
		t.Helper()
		var got loopArgsJSON
		ts.getJSON(t, client, "/api/loop/args", http.StatusOK, &got)
		if !reflect.DeepEqual(got.Args, want) {
			t.Errorf("args = %v, want %v", got.Args, want)
		}
	}
	t.Run("never started", func(*testing.T) { check("loop") })
	t.Run("remembered", func(*testing.T) {
		control.RememberLoopArgs(ts.colonyDir, []string{"loop", "--review", "--parallel", "2"})
		check("loop", "--review", "--parallel", "2")
	})
}

// The endpoints are added next to the actions, not instead of them.
func TestRunningKeepsActionsAndToken(t *testing.T) {
	ts := startServer(t, nil)
	ts.call(t, ts.login(t), "POST", "/api/loop/stop", nil, http.StatusOK, nil)
	for _, path := range []string{"/api/runs", "/api/loop/args"} {
		ts.call(t, http.DefaultClient, "GET", path, nil, http.StatusUnauthorized, nil)
	}
}
