package control

import (
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

func TestStateOrder(t *testing.T) {
	groups := [][]string{
		{"open"}, {"in-progress", "building", "running"}, {"needs-fix"}, {"blocked"}, {"paused"}, {"done"}, {"unknown"},
	}
	for i, group := range groups {
		for _, state := range group {
			t.Run(state, func(t *testing.T) {
				if got := StateOrder(state); got != StateOrder(group[0]) {
					t.Errorf("StateOrder(%q) = %d, want the same as %q", state, got, group[0])
				}
				if i > 0 && StateOrder(state) <= StateOrder(groups[i-1][0]) {
					t.Errorf("%q should sort after %q", state, groups[i-1][0])
				}
			})
		}
	}
}

func TestCountByState_Paused(t *testing.T) {
	if n, ok := CountByState(nil)["paused"]; !ok || n != 0 {
		t.Errorf("paused should be a known state with count 0, got %d (present=%v)", n, ok)
	}
	counts := CountByState([]storage.Task{{State: "paused"}, {State: "paused"}, {State: "blocked"}})
	if counts["paused"] != 2 || counts["blocked"] != 1 {
		t.Errorf("counts = %v, want 2 paused and 1 blocked", counts)
	}
}

func TestTaskTimestamp(t *testing.T) {
	created := time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)
	updated := created.Add(time.Hour)
	if got := TaskTimestamp(storage.Task{CreatedAt: created}); !got.Equal(created) {
		t.Errorf("without updated_at = %v, want created_at", got)
	}
	if got := TaskTimestamp(storage.Task{CreatedAt: created, UpdatedAt: &updated}); !got.Equal(updated) {
		t.Errorf("with updated_at = %v, want updated_at", got)
	}
}

func TestSessionDuration(t *testing.T) {
	start := time.Now().Add(-time.Minute)
	end := start.Add(10 * time.Second)
	if got := SessionDuration(start, &end); got != 10*time.Second {
		t.Errorf("finished session = %v, want 10s", got)
	}
	if got := SessionDuration(start, nil); got < time.Minute {
		t.Errorf("live session = %v, want at least 1m", got)
	}
	if got := SessionDuration(time.Time{}, nil); got != 0 {
		t.Errorf("unstarted session = %v, want 0", got)
	}
}
