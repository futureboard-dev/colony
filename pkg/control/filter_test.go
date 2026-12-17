package control

import (
	"reflect"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

func baseTasks() []storage.Task {
	base := time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)
	return []storage.Task{
		{ID: "t-1", Description: "fix login redirect loop", State: "open", CreatedAt: base},
		{ID: "t-2", Description: "add rate limiter to middleware", State: "needs-fix", CreatedAt: base.Add(time.Minute)},
		{ID: "t-3", Description: "update docs for auth", State: "done", CreatedAt: base.Add(2 * time.Minute)},
		{ID: "t-4", Description: "blocked refactor", State: "blocked", CreatedAt: base.Add(3 * time.Minute)},
	}
}

func ids(tasks []storage.Task) []string {
	out := make([]string, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, t.ID)
	}
	return out
}

func TestQueueStateFilter(t *testing.T) {
	tasks := baseTasks()
	t.Run("all states", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{State: ""})
		if len(got) != 4 {
			t.Fatalf("expected 4 tasks, got %d", len(got))
		}
	})
	t.Run("single state", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{State: "needs-fix"})
		if len(got) != 1 || got[0].ID != "t-2" {
			t.Errorf("expected only the needs-fix task, got %v", ids(got))
		}
	})
	t.Run("counts by state", func(t *testing.T) {
		counts := CountByState(tasks)
		if counts["open"] != 1 || counts["done"] != 1 || counts["blocked"] != 1 || counts["needs-fix"] != 1 {
			t.Errorf("unexpected counts: %v", counts)
		}
	})

	t.Run("counts running", func(t *testing.T) {
		withRunning := append(baseTasks(), storage.Task{ID: "t-5", Description: "running task", State: "running", CreatedAt: time.Now()})
		counts := CountByState(withRunning)
		if counts["running"] != 1 {
			t.Errorf("expected 1 running task, got %d", counts["running"])
		}
	})

	t.Run("filter running", func(t *testing.T) {
		withRunning := append(baseTasks(), storage.Task{ID: "t-5", Description: "running task", State: "running", CreatedAt: time.Now()})
		got := Apply(withRunning, QueueFilter{State: "running"})
		if len(got) != 1 || got[0].ID != "t-5" {
			t.Errorf("expected only the running task, got %v", ids(got))
		}
	})
}

func TestQueueSort(t *testing.T) {
	tasks := baseTasks()
	t.Run("created order", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{Sort: "created"})
		want := []string{"t-1", "t-2", "t-3", "t-4"}
		if !reflect.DeepEqual(ids(got), want) {
			t.Errorf("created sort mismatch: got %v want %v", ids(got), want)
		}
	})
	t.Run("state order groups", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{Sort: "state"})
		if got[0].State != "open" {
			t.Errorf("expected open first, got %s", got[0].State)
		}
		if got[len(got)-1].State != "done" {
			t.Errorf("expected done last, got %s", got[len(got)-1].State)
		}
	})
	t.Run("updated sort uses updated_at", func(t *testing.T) {
		up := baseTasks()
		up[0].ID = "t-1"
		stamp := time.Date(2026, 8, 3, 11, 0, 0, 0, time.UTC)
		// Give t-1 (now removed) an updated_at so it sorts newest-first.
		for i := range up {
			if up[i].ID == "t-1" {
				up[i].UpdatedAt = &stamp
			}
		}
		got := Apply(up, QueueFilter{Sort: "updated"})
		if got[0].ID != "t-1" {
			t.Errorf("expected t-1 to sort first by updated_at, got %v", ids(got))
		}
	})
}

func TestQueueFuzzySearch(t *testing.T) {
	tasks := baseTasks()
	t.Run("matches description tokens", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{Search: "rate limiter"})
		if len(got) != 1 || got[0].ID != "t-2" {
			t.Errorf("expected only rate-limiter task, got %v", ids(got))
		}
	})
	t.Run("no match", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{Search: "zzz notpresent"})
		if len(got) != 0 {
			t.Errorf("expected no matches, got %v", ids(got))
		}
	})
	t.Run("case insensitive", func(t *testing.T) {
		got := Apply(tasks, QueueFilter{Search: "FIX LOGIN"})
		if len(got) != 1 || got[0].ID != "t-1" {
			t.Errorf("expected case-insensitive match, got %v", ids(got))
		}
	})
}

func filterFixture() []storage.Session {
	now := time.Now()
	return []storage.Session{
		{ID: "loop-fix-login-0000", TaskID: "t-1", Status: "failed", StartedAt: now.Add(-9 * time.Minute), FinishedAt: ptrTime(now.Add(-8 * time.Minute))},
		{ID: "retry-gate-fix-login-0001", TaskID: "t-1", Status: "completed", StartedAt: now.Add(-6 * time.Minute), FinishedAt: ptrTime(now.Add(-1 * time.Minute))},
		{ID: "escalation-t-2-0002", TaskID: "t-2", Status: "running", StartedAt: now.Add(-3 * time.Minute)},
		{ID: "nightly-audit-0003", Status: "completed", StartedAt: now.Add(-1 * time.Minute), FinishedAt: ptrTime(now)},
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestSessionTypeClassification(t *testing.T) {
	cases := map[string]string{
		"loop-fix-login-0000":       "loop",
		"retry-gate-fix-login-0001": "retry-gate",
		"escalation-t-2-0002":       "escalation",
		"nightly-audit-0003":        "mission",
	}
	for id, want := range cases {
		t.Run(want, func(t *testing.T) {
			if got := SessionType(storage.Session{ID: id}); got != want {
				t.Errorf("SessionType(%q) = %q, want %q", id, got, want)
			}
		})
	}
}

func TestApplySessionsFilters(t *testing.T) {
	sessions := filterFixture()

	t.Run("empty filter returns all", func(t *testing.T) {
		if got := ApplySessions(sessions, SessionsFilter{}); len(got) != 4 {
			t.Errorf("expected 4, got %d", len(got))
		}
	})

	t.Run("by type", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{Type: "retry-gate"})
		if len(got) != 1 || got[0].ID != "retry-gate-fix-login-0001" {
			t.Errorf("unexpected result: %+v", got)
		}
	})

	t.Run("by status", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{Status: "completed"})
		if len(got) != 2 {
			t.Errorf("expected 2 completed, got %d", len(got))
		}
	})

	t.Run("by task", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{TaskID: "t-1"})
		if len(got) != 2 {
			t.Fatalf("expected 2 sessions for t-1, got %d", len(got))
		}
		for _, s := range got {
			if s.TaskID != "t-1" {
				t.Errorf("leaked session %s", s.ID)
			}
		}
	})

	t.Run("filters compose", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{TaskID: "t-1", Status: "failed"})
		if len(got) != 1 || got[0].ID != "loop-fix-login-0000" {
			t.Errorf("unexpected result: %+v", got)
		}
	})

	t.Run("unlinked session excluded by task filter", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{TaskID: "t-2"})
		if len(got) != 1 || got[0].ID != "escalation-t-2-0002" {
			t.Errorf("unexpected result: %+v", got)
		}
	})
}

func TestApplySessionsSort(t *testing.T) {
	sessions := filterFixture()

	t.Run("started is newest first", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{Sort: "started"})
		if got[0].ID != "nightly-audit-0003" {
			t.Errorf("expected newest first, got %s", got[0].ID)
		}
	})

	t.Run("duration is longest first", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{Sort: "duration"})
		if got[0].ID != "retry-gate-fix-login-0001" {
			t.Errorf("expected longest first, got %s", got[0].ID)
		}
	})

	t.Run("status groups alphabetically", func(t *testing.T) {
		got := ApplySessions(sessions, SessionsFilter{Sort: "status"})
		if got[0].Status != "completed" {
			t.Errorf("expected completed first, got %s", got[0].Status)
		}
	})
}
