package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

func TestCycleWraps(t *testing.T) {
	if got := cycle(sessionTypes, ""); got != "loop" {
		t.Errorf("first cycle = %q, want loop", got)
	}
	if got := cycle(sessionTypes, "mission"); got != "" {
		t.Errorf("cycle past last = %q, want empty (all)", got)
	}
	if got := cycle(sessionTypes, "bogus"); got != "" {
		t.Errorf("cycle from unknown = %q, want empty (all)", got)
	}
}

func TestSessionFilterKeysCycle(t *testing.T) {
	m := newTestModel(t, ViewSessions, sampleStore())

	m = sendKey(m, "t")
	if m.sessFilt.Type != "loop" {
		t.Errorf("after 't', Type = %q, want loop", m.sessFilt.Type)
	}
	m = sendKey(m, "S")
	if m.sessFilt.Status != "running" {
		t.Errorf("after 'S', Status = %q, want running", m.sessFilt.Status)
	}
	m = sendKey(m, "f")
	if m.sessFilt.Sort != "duration" {
		t.Errorf("after 'f', Sort = %q, want duration", m.sessFilt.Sort)
	}
}

func TestSessionFilterBarShowsActiveValues(t *testing.T) {
	m := newTestModel(t, ViewSessions, sampleStore())
	m = sendKey(m, "t")

	out := render(m)
	if !strings.Contains(out, "loop") {
		t.Error("filter bar should show the active type")
	}
}

func TestSessionTaskScopeToggle(t *testing.T) {
	m := newTestModel(t, ViewSessions, sampleStore())

	m = sendKey(m, "T")
	if m.sessFilt.TaskID == "" {
		t.Fatal("expected scope to be set to the selected session's task")
	}
	scoped := m.sessFilt.TaskID
	if got := m.filteredSessions(); len(got) != 1 || got[0].TaskID != scoped {
		t.Errorf("expected only %s sessions, got %+v", scoped, got)
	}

	m = sendKey(m, "T")
	if m.sessFilt.TaskID != "" {
		t.Errorf("second 'T' should clear the scope, got %q", m.sessFilt.TaskID)
	}
}

func TestSessionTaskScopeRejectsUnlinkedSession(t *testing.T) {
	st := sampleStore()
	st.sessions = []storage.Session{{ID: "nightly-audit-0003", Status: "completed", StartedAt: time.Now()}}
	m := newTestModel(t, ViewSessions, st)

	m = sendKey(m, "T")
	if m.sessFilt.TaskID != "" {
		t.Errorf("unlinked session should not set a scope, got %q", m.sessFilt.TaskID)
	}
}

func TestSessionFilterClampsCursor(t *testing.T) {
	m := newTestModel(t, ViewSessions, sampleStore())
	m.cursor = 1

	// Filtering to a single task must pull the cursor back into range.
	m = sendKey(m, "T")
	if m.cursor >= len(m.filteredSessions()) {
		t.Errorf("cursor %d out of range for %d sessions", m.cursor, len(m.filteredSessions()))
	}
}

func TestSessionsForTaskUsesTaskID(t *testing.T) {
	m := newTestModel(t, ViewSessions, sampleStore())

	if got := m.sessionsForTask("t-1"); len(got) != 1 || got[0].ID != "loop-t-1-0000" {
		t.Errorf("expected the t-1 session, got %+v", got)
	}

	// A legacy session with no TaskID must not match on ID substring.
	m.sessions = []storage.Session{{ID: "loop-t-1-legacy", Status: "completed", StartedAt: time.Now()}}
	if got := m.sessionsForTask("t-1"); len(got) != 0 {
		t.Errorf("unlinked session should not match, got %+v", got)
	}
}
