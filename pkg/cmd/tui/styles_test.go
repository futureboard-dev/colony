package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

func TestPausedStateStyle(t *testing.T) {
	if StateIcon("paused") == "?" {
		t.Error("paused should have its own icon")
	}
	color := &Theme{} // not DefaultTheme: NO_COLOR in the environment would win
	if got := StateColor("paused", color); got == "" || got == StateColor("blocked", color) {
		t.Errorf("paused color = %q, want one distinct from blocked", got)
	}
	if got := StateColor("paused", DefaultTheme(true)); got != "" {
		t.Errorf("monochrome paused color = %q, want none", got)
	}
}

func TestDashboardShowsPausedCount(t *testing.T) {
	st := sampleStore()
	if out := newTestModel(t, ViewDashboard, st).dashQueueSummary(60); strings.Contains(out, "paused") {
		t.Errorf("paused row should be hidden when nothing is paused:\n%s", out)
	}
	st.tasks = append(st.tasks, storage.Task{ID: "t-p", State: "paused", CreatedAt: time.Now()})
	if out := newTestModel(t, ViewDashboard, st).dashQueueSummary(60); !strings.Contains(out, "paused") {
		t.Errorf("expected a paused row:\n%s", out)
	}
}
