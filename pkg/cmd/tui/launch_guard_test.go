package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/control"
)

func TestLaunchGuardForwardsToControl(t *testing.T) {
	dir := t.TempDir()

	t.Run("lock", func(t *testing.T) {
		if err := AcquireTUILock(dir, false); err != nil {
			t.Fatal(err)
		}
		if !control.TUIInstanceRunning(dir) {
			t.Error("expected the lock to be held after acquire")
		}
		ReleaseTUILock(dir)
		if control.TUIInstanceRunning(dir) {
			t.Error("expected the lock to be gone after release")
		}
	})

	t.Run("stale pid", func(t *testing.T) {
		if RecoverStalePid(dir) {
			t.Error("nothing to recover without a pid file")
		}
		pidPath := filepath.Join(dir, control.LoopPidFile)
		if err := os.WriteFile(pidPath, []byte("99999999\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if !RecoverStalePid(dir) {
			t.Error("expected the dead pid file to be recovered")
		}
	})
}

func TestPaletteStillAcceptsInteractive(t *testing.T) {
	// control.BuildArgv rejects interactive flags; the palette must keep
	// accepting them as it did before the specs moved.
	idx, spec := specByName(t, "spec-feature")
	m := newTestModel(t, ViewDashboard, sampleStore())
	m.openPalette()
	m.selectPaletteCommand(idx)
	m.palette.posValue = "payments"
	for i, f := range spec.Flags {
		if f.Name == "interactive" {
			m.palette.bools[i] = true
		}
	}
	argv, err := m.palette.buildArgv(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(argv, " "); got != "spec-feature payments --interactive" {
		t.Errorf("argv = %q", got)
	}
}
