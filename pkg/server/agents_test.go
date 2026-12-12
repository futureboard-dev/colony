package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// newTestAgentLogs builds agent logs over a real store holding the tasks.
func newTestAgentLogs(t *testing.T, loopRunning bool, tasks ...storage.Task) *agentLogs {
	t.Helper()
	store := openStore(t, t.TempDir())
	seedTasks(t, tasks...)(store)
	return newAgentLogs(store, newHub(), func() bool { return loopRunning })
}

func TestAgentLogsDemux(t *testing.T) {
	l := newTestAgentLogs(t, true,
		storage.Task{ID: "a", State: "running", GroupID: "g", SpecPath: "/x/parts/01-models.md"},
		storage.Task{ID: "b", State: "running"},
	)
	_, events, cancel := l.hub.subscribe(0)
	defer cancel()
	for _, line := range []string{
		"[01-models] one", "[b] uno", "[01-models] two", "unlabelled", "[nobody] lost", "[b] [x] dos", "[b] ",
	} {
		l.add(line)
	}

	for task, want := range map[string][]string{"a": {"one", "two"}, "b": {"uno", "[x] dos", ""}} {
		got, last := l.replay(task)
		if !slices.Equal(got, want) || last != int64(len(want)) {
			t.Errorf("task %s: lines %q, last %d, want %q", task, got, last, want)
		}
	}
	if got, last := l.replay("nobody"); got == nil || len(got) != 0 || last != 0 {
		t.Errorf("unknown task: %v, %d", got, last)
	}

	var first agentLineJSON
	ev := <-events
	must(t, json.Unmarshal(ev.data, &first))
	if ev.name != eventAgent || first != (agentLineJSON{Task: "a", Line: "one", Seq: 1}) {
		t.Errorf("first event %s %+v", ev.name, first)
	}
	if len(events) != 4 {
		t.Errorf("%d more events, want 4", len(events))
	}
}

func TestAgentLogsUnlabelled(t *testing.T) {
	running := storage.Task{ID: "a", State: "running"}
	waiting := storage.Task{ID: "b", State: "open"}
	t.Run("belongs to the only running task", func(t *testing.T) {
		l := newTestAgentLogs(t, true, running, waiting)
		l.add("    builder │ hello")
		if got, _ := l.replay("a"); !slices.Equal(got, []string{"    builder │ hello"}) {
			t.Errorf("got %q", got)
		}
	})
	t.Run("ignored when the loop was not started here", func(t *testing.T) {
		l := newTestAgentLogs(t, false, running, waiting)
		l.add("daemon started")
		if got, _ := l.replay("a"); len(got) != 0 {
			t.Errorf("got %q", got)
		}
	})
	t.Run("ignored when nothing is running", func(t *testing.T) {
		l := newTestAgentLogs(t, true, waiting)
		l.add("idle: no tasks ready")
		if got, _ := l.replay("b"); len(got) != 0 {
			t.Errorf("got %q", got)
		}
	})
}

func TestTaskByLabelPrefersRunning(t *testing.T) {
	part := func(id, group, state string) storage.Task {
		return storage.Task{ID: id, State: state, GroupID: group, SpecPath: "/x/" + group + "/01-core.md"}
	}
	l := newTestAgentLogs(t, true, part("now", "g1", "running"), part("later", "g2", "open"))
	if got := l.taskByLabel("01-core"); got != "now" {
		t.Errorf("got %q, want the running task", got)
	}
}

func TestFresher(t *testing.T) {
	early, late := time.Unix(1, 0), time.Unix(2, 0)
	for _, tc := range []struct {
		name string
		a, b storage.Task
		want bool
	}{
		{"running beats newer", storage.Task{State: "running", UpdatedAt: &early}, storage.Task{State: "done", UpdatedAt: &late}, true},
		{"newer wins", storage.Task{UpdatedAt: &late}, storage.Task{UpdatedAt: &early}, true},
		{"older loses", storage.Task{UpdatedAt: &early}, storage.Task{UpdatedAt: &late}, false},
		{"updated beats never updated", storage.Task{UpdatedAt: &early}, storage.Task{}, true},
		{"equal", storage.Task{}, storage.Task{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fresher(tc.a, tc.b); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLineBufferKeepsRecentLines(t *testing.T) {
	var b lineBuffer
	if got := b.snapshot(); got == nil || len(got) != 0 {
		t.Errorf("empty snapshot = %#v", got)
	}
	for i := 1; i <= bufferLines+5; i++ {
		b.add(fmt.Sprint(i))
	}
	got := b.snapshot()
	if len(got) != bufferLines || got[0] != "6" || b.last != bufferLines+5 {
		t.Errorf("%d lines from %q, last %d", len(got), got[0], b.last)
	}
}

func TestListAgents(t *testing.T) {
	started := time.Now().Add(-time.Minute).Truncate(time.Second)
	ts := startServer(t, func(s *storage.SQLiteStore) {
		seedTasks(t,
			storage.Task{ID: "t1", State: "running", GroupID: "g", SpecPath: "/x/02-api.md"},
			storage.Task{ID: "t2", State: "running"},
			storage.Task{ID: "t3", State: "done"},
		)(s)
		for _, sess := range []storage.Session{
			{ID: "old", TaskID: "t1", Status: "failed", StartedAt: started.Add(-time.Hour)},
			{ID: "new", TaskID: "t1", Status: "running", StartedAt: started},
			{ID: "done", TaskID: "t3", Status: "completed", StartedAt: started},
		} {
			must(t, s.InsertSession(sess))
		}
	})
	var got map[string][]agentJSON
	ts.getJSON(t, ts.login(t), "/api/agents", http.StatusOK, &got)
	agents := got["agents"]
	if len(agents) != 2 {
		t.Fatalf("got %+v, want t1 and t2", agents)
	}
	if a := agents[0]; a.Task != "t1" || a.Label != "02-api" || a.Session != "new" || a.StartedAt == nil || !a.StartedAt.Equal(started) {
		t.Errorf("first agent %+v", a)
	}
	if a := agents[1]; a.Task != "t2" || a.Label != "t2" || a.Session != "" || a.StartedAt != nil {
		t.Errorf("second agent %+v", a)
	}
}

func TestAgentLogFromLoopLog(t *testing.T) {
	ts := startServer(t, seedTasks(t, storage.Task{ID: "t1", State: "running"}, storage.Task{ID: "t2", State: "running"}))
	client := ts.login(t)
	writeFile(t, filepath.Join(ts.colonyDir, control.LoopLogFile), "[t1] one\n[t2] uno\n[t1] two\n")

	var got agentLogJSON
	eventually(t, "both lines", func() bool {
		ts.getJSON(t, client, "/api/agents/t1/log", http.StatusOK, &got)
		return got.LastSeq >= 2
	})
	if !slices.Equal(got.Lines, []string{"one", "two"}) || got.Task != "t1" {
		t.Errorf("got %+v", got)
	}
	ts.call(t, client, "GET", "/api/agents/nope/log", nil, http.StatusNotFound, nil)
}

func TestStopTask(t *testing.T) {
	ts := startServer(t, seedTasks(t, storage.Task{ID: "t1", State: "running"}, storage.Task{ID: "t2", State: "open"}))
	client := ts.login(t)
	ts.call(t, client, "POST", "/api/tasks/t1/stop", nil, http.StatusOK, nil)
	if _, err := os.Stat(filepath.Join(ts.colonyDir, control.TaskStopDir, "t1")); err != nil {
		t.Errorf("stop file: %v", err)
	}
	ts.call(t, client, "POST", "/api/tasks/t2/stop", nil, http.StatusConflict, nil)
	if control.TaskStopRequested(ts.colonyDir, "t2") {
		t.Error("stop file created for a task that is not running")
	}
	ts.call(t, client, "POST", "/api/tasks/nope/stop", nil, http.StatusNotFound, nil)
}

func TestContinueTask(t *testing.T) {
	paused := func(id string) storage.Task {
		return storage.Task{ID: id, State: control.StatePaused, LastFeedback: control.PausedFeedback,
			BlockHint: "old hint", Branch: "agent/" + id}
	}
	ts := startServer(t, seedTasks(t, paused("t1"), paused("t2"), storage.Task{ID: "t3", State: "blocked"}))
	client := ts.login(t)
	must(t, control.RequestTaskStop(ts.colonyDir, "t1"))

	for _, tc := range []struct {
		id       string
		body     any
		wantHint string
	}{{"t1", map[string]string{"message": "use sqlite"}, "use sqlite"}, {"t2", nil, ""}} {
		t.Run(tc.id, func(t *testing.T) {
			ts.call(t, client, "POST", "/api/tasks/"+tc.id+"/continue", tc.body, http.StatusOK, nil)
			got := ts.task(t, tc.id)
			if got.State != "open" || got.BlockHint != tc.wantHint || got.LastFeedback != control.PausedFeedback || got.Branch != "agent/"+tc.id {
				t.Errorf("got %+v", got)
			}
			if control.TaskStopRequested(ts.colonyDir, tc.id) {
				t.Error("leftover stop file was kept")
			}
		})
	}
	t.Run("only paused tasks", func(t *testing.T) {
		for _, id := range []string{"t3", "t1"} { // t1 is open by now
			ts.call(t, client, "POST", "/api/tasks/"+id+"/continue", nil, http.StatusConflict, nil)
		}
		if got := ts.task(t, "t3"); got.State != "blocked" {
			t.Errorf("state changed to %q", got.State)
		}
	})
	t.Run("unknown task", func(t *testing.T) {
		ts.call(t, client, "POST", "/api/tasks/nope/continue", nil, http.StatusNotFound, nil)
	})
}
