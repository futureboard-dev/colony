package control

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTaskStop_Lifecycle(t *testing.T) {
	// The directory does not exist yet: a request must create it.
	dir := filepath.Join(t.TempDir(), ".colony")

	if TaskStopRequested(dir, "t1") {
		t.Fatal("no stop was requested yet")
	}
	if err := ClearTaskStop(dir, "t1"); err != nil {
		t.Errorf("clearing a missing stop file: %v", err)
	}

	for range 2 { // a repeated request is not an error
		if err := RequestTaskStop(dir, "t1"); err != nil {
			t.Fatalf("RequestTaskStop: %v", err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "stop", "t1")); err != nil {
		t.Errorf("stop file should be .colony/stop/<task-id>: %v", err)
	}
	if !TaskStopRequested(dir, "t1") {
		t.Error("stop should be requested for t1")
	}
	if TaskStopRequested(dir, "t2") {
		t.Error("a stop for t1 must not affect t2")
	}

	if err := ClearTaskStop(dir, "t1"); err != nil {
		t.Fatalf("ClearTaskStop: %v", err)
	}
	if TaskStopRequested(dir, "t1") {
		t.Error("stop should be cleared")
	}
}

func TestTaskStop_RejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name, colonyDir, id string }{
		{"empty id", dir, ""},
		{"slash", dir, "a/b"},
		{"backslash", dir, `a\b`},
		{"traversal", dir, "../loop.stop"},
		{"dot", dir, "."},
		{"dot dot", dir, ".."},
		{"nul byte", dir, "a\x00b"},
		{"empty colony dir", "", "t1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := RequestTaskStop(tc.colonyDir, tc.id); err == nil {
				t.Error("RequestTaskStop should fail")
			}
			if TaskStopRequested(tc.colonyDir, tc.id) {
				t.Error("TaskStopRequested should be false")
			}
			if err := ClearTaskStop(tc.colonyDir, tc.id); err == nil {
				t.Error("ClearTaskStop should fail")
			}
		})
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("rejected requests must write nothing, found %v", entries)
	}
}
