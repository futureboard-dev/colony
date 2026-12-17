package tui

import "github.com/futureboard-dev/colony/pkg/control"

// These forward to pkg/control for `colony tui` (pkg/cmd/tui.go), which guards
// its launch through this package.

// AcquireTUILock takes the single-instance lock; see control.AcquireTUILock.
func AcquireTUILock(colonyDir string, force bool) error {
	return control.AcquireTUILock(colonyDir, force)
}

// ReleaseTUILock drops the single-instance lock; see control.ReleaseTUILock.
func ReleaseTUILock(colonyDir string) { control.ReleaseTUILock(colonyDir) }

// RecoverStalePid removes a dead loop's PID file; see control.RecoverStalePid.
func RecoverStalePid(colonyDir string) bool { return control.RecoverStalePid(colonyDir) }
