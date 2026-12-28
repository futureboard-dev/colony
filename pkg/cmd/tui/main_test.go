package tui

import (
	"os"
	"testing"
)

// TestMain keeps tests that start a loop from launching the test binary, which
// would run the whole suite again, and so on without end.
func TestMain(m *testing.M) {
	colonyBinary = func() string { return "false" }
	os.Exit(m.Run())
}
