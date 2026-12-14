package server

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// seedProject fills a store with one group, four tasks, three sessions and
// two steps.
func seedProject(t *testing.T) func(*storage.SQLiteStore) {
	return func(store *storage.SQLiteStore) {
		t.Helper()
		start := time.Now().Add(-time.Hour).Truncate(time.Second)
		must(t, store.InsertGroup(storage.TaskGroup{ID: "g1", Name: "payments", EpicBranch: "feature/payments"}))
		for i, task := range []storage.Task{
			{ID: "t1", Description: "schema", State: "open", GroupID: "g1"},
			{ID: "t2", Description: "api", State: "blocked", GroupID: "g1", DependsOn: "t1, t0", GateOverrides: "format"},
			{ID: "t3", Description: "ui", State: "running"},
			// Done when inserted, so it has no updated_at and is not "shipped".
			{ID: "t4", Description: "old", State: "done"},
		} {
			task.CreatedAt = start.Add(time.Duration(i) * time.Minute)
			must(t, store.InsertTask(task))
		}
		must(t, store.UpdateTaskState("t1", "done", ""))

		must(t, store.InsertSession(storage.Session{ID: "loop-1", TaskID: "t2", Status: "running", StartedAt: start}))
		must(t, store.InsertSession(storage.Session{ID: "retry-gate-1", TaskID: "t2", Status: "running", StartedAt: start.Add(time.Minute)}))
		must(t, store.UpdateSession("retry-gate-1", "failed", start.Add(2*time.Minute)))
		must(t, store.InsertSession(storage.Session{ID: "m1", MissionName: "nightly", Status: "running", StartedAt: start.Add(3 * time.Minute)}))

		must(t, store.InsertStep(storage.Step{SessionID: "loop-1", StepNum: 2, AgentID: "gate", Role: "gate", StartedAt: start}))
		must(t, store.InsertStep(storage.Step{
			SessionID: "loop-1", StepNum: 1, AgentID: "builder", Role: "engineer", Output: "ok",
			DurationMS: 1500, StartedAt: start, FinishedAt: start.Add(time.Second),
		}))
	}
}

func TestState(t *testing.T) {
	ts := startServer(t, seedProject(t))
	client := ts.login(t)

	var got stateJSON
	ts.getJSON(t, client, "/api/state", http.StatusOK, &got)
	if want := (loopJSON{Label: "idle"}); got.Loop != want {
		t.Errorf("loop = %+v, want %+v", got.Loop, want)
	}
	if want := (countsJSON{Agents: 2, Blocked: 1, Shipped24h: 1}); got.Counts != want {
		t.Errorf("counts = %+v, want %+v", got.Counts, want)
	}
	if len(got.Tasks) != 4 || got.Tasks[0].ID != "t1" || got.Tasks[1].GroupID != "g1" {
		t.Errorf("unexpected tasks: %+v", got.Tasks)
	}
	if len(got.Groups) != 1 || got.Groups[0].EpicBranch != "feature/payments" {
		t.Errorf("unexpected groups: %+v", got.Groups)
	}

	t.Run("running loop", func(t *testing.T) {
		pid := os.Getpid()
		must(t, os.WriteFile(filepath.Join(ts.colonyDir, control.LoopPidFile), []byte(strconv.Itoa(pid)), 0o644))
		ts.getJSON(t, client, "/api/state", http.StatusOK, &got)
		if want := (loopJSON{Label: "running", PID: pid}); got.Loop != want {
			t.Errorf("loop = %+v, want %+v", got.Loop, want)
		}
	})
}

func TestStateEmptyProject(t *testing.T) {
	ts := startServer(t, nil)
	var got map[string]any
	ts.getJSON(t, ts.login(t), "/api/state", http.StatusOK, &got)
	for _, key := range []string{"tasks", "groups"} {
		if list, ok := got[key].([]any); !ok || len(list) != 0 {
			t.Errorf("%s = %v, want []", key, got[key])
		}
	}
}

func TestStateStoreFailure(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	must(t, ts.store.Close())
	for _, path := range []string{"/api/state", "/api/tasks/t1", "/api/sessions", "/api/sessions/s/steps"} {
		var got map[string]string
		ts.getJSON(t, client, path, http.StatusInternalServerError, &got)
		if got["error"] == "" {
			t.Errorf("%s: no error message", path)
		}
	}
}

func TestCountStatusShippedWindow(t *testing.T) {
	now := time.Now()
	done := func(age time.Duration) storage.Task {
		at := now.Add(-age)
		return storage.Task{State: "done", UpdatedAt: &at}
	}
	got := countStatus(snapshot{tasks: []storage.Task{
		done(time.Minute), done(23 * time.Hour), done(25 * time.Hour), {State: "done"},
	}, deleted: []storage.Task{done(time.Minute), {State: "blocked"}}}, now)
	if got.Shipped24h != 3 || got.Blocked != 0 {
		t.Errorf("shipped = %d, blocked = %d, want 3 and 0", got.Shipped24h, got.Blocked)
	}
}

func TestTaskDetail(t *testing.T) {
	ts := startServer(t, seedProject(t))
	client := ts.login(t)

	t.Run("task with its sessions", func(t *testing.T) {
		var got taskDetailJSON
		ts.getJSON(t, client, "/api/tasks/t2", http.StatusOK, &got)
		if got.Task.ID != "t2" || got.Task.State != "blocked" {
			t.Errorf("unexpected task: %+v", got.Task)
		}
		if want := []string{"t1", "t0"}; !reflect.DeepEqual(got.Task.DependsOn, want) {
			t.Errorf("depends_on = %v, want %v", got.Task.DependsOn, want)
		}
		if want := []string{"format"}; !reflect.DeepEqual(got.Task.GateOverrides, want) {
			t.Errorf("gate_overrides = %v, want %v", got.Task.GateOverrides, want)
		}
		if ids := sessionIDs(got.Sessions); !reflect.DeepEqual(ids, []string{"retry-gate-1", "loop-1"}) {
			t.Errorf("sessions = %v", ids)
		}
	})
	t.Run("unknown task", func(t *testing.T) {
		var got map[string]string
		ts.getJSON(t, client, "/api/tasks/nope", http.StatusNotFound, &got)
	})
}

func TestSessions(t *testing.T) {
	ts := startServer(t, seedProject(t))
	client := ts.login(t)
	cases := []struct {
		name, query string
		want        []string
	}{
		{"all, newest first", "", []string{"m1", "retry-gate-1", "loop-1"}},
		{"by type", "?type=mission", []string{"m1"}},
		{"by status", "?status=running", []string{"m1", "loop-1"}},
		{"by task", "?task=t2", []string{"retry-gate-1", "loop-1"}},
		{"combined", "?task=t2&status=failed&type=retry-gate", []string{"retry-gate-1"}},
		{"no match", "?type=escalation", []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got sessionsJSON
			ts.getJSON(t, client, "/api/sessions"+tc.query, http.StatusOK, &got)
			if ids := sessionIDs(got.Sessions); !reflect.DeepEqual(ids, tc.want) {
				t.Errorf("got %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestSteps(t *testing.T) {
	ts := startServer(t, seedProject(t))
	client := ts.login(t)

	t.Run("in step order", func(t *testing.T) {
		var got stepsJSON
		ts.getJSON(t, client, "/api/sessions/loop-1/steps", http.StatusOK, &got)
		if len(got.Steps) != 2 {
			t.Fatalf("got %d steps, want 2", len(got.Steps))
		}
		first, second := got.Steps[0], got.Steps[1]
		if first.AgentID != "builder" || first.Output != "ok" || first.DurationMS != 1500 || first.FinishedAt == nil {
			t.Errorf("unexpected first step: %+v", first)
		}
		if second.AgentID != "gate" || second.FinishedAt != nil {
			t.Errorf("unexpected second step: %+v", second)
		}
	})
	t.Run("session without steps", func(t *testing.T) {
		var got stepsJSON
		ts.getJSON(t, client, "/api/sessions/m1/steps", http.StatusOK, &got)
		if got.Steps == nil || len(got.Steps) != 0 {
			t.Errorf("steps = %v, want []", got.Steps)
		}
	})
	t.Run("unknown session", func(t *testing.T) {
		var got map[string]string
		ts.getJSON(t, client, "/api/sessions/nope/steps", http.StatusNotFound, &got)
	})
}

func sessionIDs(sessions []sessionJSON) []string {
	return mapSlice(sessions, func(s sessionJSON) string { return s.ID })
}
