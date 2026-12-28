package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/futureboard-dev/colony/pkg/spec"
)

// fakeColony stands in for the colony executable. It records its arguments,
// waits for a release file, then exits with the status in the "exit" file (0
// if there is none), after printing what is in the "output" file to stderr.
type fakeColony struct{ dir string }

func newFakeColony(t *testing.T) fakeColony {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" > '` + dir + `/args'
while [ ! -e '` + dir + `/release' ]; do sleep 0.02; done
[ -e '` + dir + `/output' ] && cat '` + dir + `/output' >&2
if [ -e '` + dir + `/exit' ]; then exit "$(cat '` + dir + `/exit')"; fi
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "colony"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return fakeColony{dir}
}

func (f fakeColony) bin() string { return filepath.Join(f.dir, "colony") }

func (f fakeColony) set(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// finish lets the command end and returns the message it reports.
func (f fakeColony) finish(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	f.set(t, "release", "")
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		return msg
	case <-time.After(10 * time.Second):
		t.Fatal("the fake colony did not end")
		return nil
	}
}

const notedSpec = "# T\nA\n<!-- note: \"A\" — change it -->\nB\n"

func newReviseModel(t *testing.T) (*Model, fakeColony, string) {
	t.Helper()
	m := newSpecsModel(t)
	fake := newFakeColony(t)
	m.specs.reviseBin = fake.bin()
	path := writeSpec(t, m, "alpha", "TASK.md", notedSpec)
	openSpec(t, m)
	return m, fake, path
}

func TestReviseWithNoNotesDoesNotRunAnything(t *testing.T) {
	m := newSpecsModel(t)
	fake := newFakeColony(t)
	m.specs.reviseBin = fake.bin()
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)

	if cmd := press(t, m, "r"); cmd != nil {
		t.Error("r with no notes returned a command")
	}
	wantToast(t, m, "No notes")
	if m.specs.runner.Running() || m.specs.reviseSlug != "" {
		t.Error("a revision started with no notes")
	}
	if _, err := os.Stat(filepath.Join(fake.dir, "args")); err == nil {
		t.Error("the command was run")
	}
}

func TestReviseSuccessShowsTheChanges(t *testing.T) {
	m, fake, path := newReviseModel(t)

	cmd := press(t, m, "r")
	if cmd == nil || m.specs.reviseSlug != "alpha" {
		t.Fatalf("revision did not start: cmd=%v slug=%q toasts=%s", cmd != nil, m.specs.reviseSlug, toasts(m))
	}
	// `spec-feature <slug> --continue`, run in the project root.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if data, err := os.ReadFile(filepath.Join(fake.dir, "args")); err == nil {
			if got := strings.TrimSpace(string(data)); got != "spec-feature alpha --continue" {
				t.Errorf("args = %q", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// What `spec-feature --continue` does on success.
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "TASK.prev.md"), []byte(notedSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# T\nA2\nB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	msg := fake.finish(t, cmd)
	m.Update(msg)

	if m.specs.reviseSlug != "" {
		t.Error("the revision is still marked as running")
	}
	wantToast(t, m, "Revised alpha: +1 -2")
	if m.specs.diff == nil {
		t.Fatal("no diff after a revision")
	}
	var marks []string
	for _, r := range m.specs.rows {
		marks = append(marks, strconv.Itoa(int(r.kind))+r.text)
	}
	// Removed: the old line and its note. Added: the new line.
	want := "0# T,2A,2<!-- note: \"A\" — change it -->,1A2,0B"
	if strings.Join(marks, ",") != want {
		t.Errorf("rows = %v, want %s", marks, want)
	}
	if !strings.Contains(m.View(), "changes from the last revision") {
		t.Error("the title does not say the diff is shown")
	}

	// A removed line cannot take a note, an added one can; a note drops the diff.
	m.specs.cursor = 1
	press(t, m, "n")
	if m.specs.entering {
		t.Error("a note input opened on a removed line")
	}
	wantToast(t, m, "removed by the revision")
	cursorTo(t, m, "A2")
	press(t, m, "n")
	typeText(t, m, "ok")
	press(t, m, "enter")
	if m.specs.diff != nil {
		t.Error("the diff stayed after the text changed")
	}
}

func TestReviseFailureShowsTheErrorAndKeepsTheNotes(t *testing.T) {
	m, fake, path := newReviseModel(t)
	fake.set(t, "exit", "1")
	fake.set(t, "output", "Revising spec...\nError: llm: cannot merge the reply\n")

	cmd := press(t, m, "r")
	msg := fake.finish(t, cmd)
	m.Update(msg)

	wantToast(t, m, "Error: llm: cannot merge the reply")
	if m.specs.reviseSlug != "" {
		t.Error("the revision is still marked as running")
	}
	if m.specs.diff != nil {
		t.Error("a diff was shown for a failed revision")
	}
	if got := readFile(t, path); got != notedSpec {
		t.Errorf("TASK.md = %q, want it untouched", got)
	}
	if n := countNotes(m.specs.text); n != 1 {
		t.Errorf("notes after a failure = %d, want 1", n)
	}
	// The next try is allowed.
	if m.specs.runner.Running() {
		t.Error("the runner is still busy")
	}
}

func TestReviseThatChangesNothingShowsNoDiff(t *testing.T) {
	m, fake, _ := newReviseModel(t)
	cmd := press(t, m, "r")
	m.Update(fake.finish(t, cmd))
	wantToast(t, m, "changed nothing")
	if m.specs.diff != nil {
		t.Error("a diff was shown")
	}
}

// A revision does not touch the loop, so it can start while the loop runs, and
// while it runs the notes of that spec are locked.
func TestReviseStartsWhileTheLoopRunsAndLocksNotesUntilItEnds(t *testing.T) {
	m, fake, path := newReviseModel(t)
	// A loop.pid naming a live process is what a running loop looks like.
	if err := os.WriteFile(filepath.Join(m.opts.ColonyDir, "loop.pid"), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	if state, _ := m.loopState(); state != "running" {
		t.Fatalf("loop state = %q, want running", state)
	}

	cmd := press(t, m, "r")
	if cmd == nil || m.specs.reviseSlug != "alpha" {
		t.Fatalf("revision did not start while the loop runs: %s", toasts(m))
	}
	if strings.Contains(toasts(m), "loop is already running") {
		t.Errorf("the loop guard stopped the revision: %s", toasts(m))
	}
	if m.runner.Running() {
		t.Error("the revision used the loop's runner")
	}
	if m.view != ViewSpecs {
		t.Errorf("the revision switched to %v", m.view)
	}

	// Notes are locked: no input, no delete, no second revision.
	before := readFile(t, path)
	cursorTo(t, m, "B")
	m.notifier = NewNotifier(nil)
	press(t, m, "n")
	if m.specs.entering {
		t.Error("a note input opened during a revision")
	}
	wantToast(t, m, "locked")
	cursorTo(t, m, "A")
	m.notifier = NewNotifier(nil)
	press(t, m, "x")
	wantToast(t, m, "locked")
	if got := readFile(t, path); got != before {
		t.Errorf("TASK.md changed during the revision: %q", got)
	}
	m.notifier = NewNotifier(nil)
	if second := press(t, m, "r"); second != nil {
		t.Error("a second revision started")
	}
	wantToast(t, m, "Already revising alpha")

	// A note input that was open when the lock came on cannot be saved either.
	m.specs.entering, m.specs.entryLine, m.specs.entryText = true, 2, "A"
	m.specs.input.SetValue("late")
	m.notifier = NewNotifier(nil)
	press(t, m, "enter")
	wantToast(t, m, "locked")
	if got := readFile(t, path); got != before {
		t.Errorf("TASK.md changed during the revision: %q", got)
	}
	m.specs.entering = false

	// When it ends, editing is back.
	m.Update(fake.finish(t, cmd))
	m.notifier = NewNotifier(nil)
	cursorTo(t, m, "A")
	press(t, m, "x")
	wantToast(t, m, "Note deleted")
}

func TestNotesOfOtherSpecsStayEditableDuringARevision(t *testing.T) {
	m, fake, _ := newReviseModel(t)
	writeSpec(t, m, "beta", "TASK.md", sampleSpec)
	cmd := press(t, m, "r")
	press(t, m, "esc", "j", "enter") // open beta
	if m.specs.slug != "beta" {
		t.Fatalf("slug = %q", m.specs.slug)
	}
	cursorTo(t, m, "First line.")
	press(t, m, "n")
	if !m.specs.entering {
		t.Errorf("the lock on alpha stopped notes on beta: %s", toasts(m))
	}
	press(t, m, "esc")
	m.Update(fake.finish(t, cmd))
}

// finishRevision does what a successful `spec-feature --continue` does to the
// files, then ends the command.
func finishRevision(t *testing.T, m *Model, fake fakeColony, path string, cmd tea.Cmd) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "TASK.prev.md"), []byte(notedSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# T\nA2\nB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Update(fake.finish(t, cmd))
}

func diffKinds(m *Model) (added, removed int) {
	for _, r := range m.specs.rows {
		switch r.kind {
		case spec.DiffAdded:
			added++
		case spec.DiffRemoved:
			removed++
		}
	}
	return
}

// The diff of a revision belongs to its spec: it is not lost when another spec
// is open as the revision ends, and it is not shown on the other spec.
func TestReviseDiffSurvivesAnotherSpecBeingOpen(t *testing.T) {
	m, fake, path := newReviseModel(t)
	writeSpec(t, m, "beta", "TASK.md", sampleSpec)
	cmd := press(t, m, "r")
	press(t, m, "esc", "j", "enter") // open beta
	if m.specs.slug != "beta" {
		t.Fatalf("slug = %q", m.specs.slug)
	}
	finishRevision(t, m, fake, path, cmd)

	if a, r := diffKinds(m); a != 0 || r != 0 {
		t.Errorf("beta shows diff rows: +%d -%d", a, r)
	}
	if strings.Contains(m.View(), "changes from the last revision") {
		t.Error("beta's title says it has a revision diff")
	}

	press(t, m, "esc", "k", "enter") // open alpha
	if m.specs.slug != "alpha" {
		t.Fatalf("slug = %q", m.specs.slug)
	}
	if a, r := diffKinds(m); a != 1 || r != 2 {
		t.Errorf("alpha diff rows: +%d -%d, want +1 -2", a, r)
	}
	if !strings.Contains(m.View(), "changes from the last revision") {
		t.Error("alpha's title does not say the diff is shown")
	}
}

// A note edit on another spec leaves the diff of the revised one alone.
func TestNoteOnAnotherSpecKeepsTheRevisionDiff(t *testing.T) {
	m, fake, path := newReviseModel(t)
	writeSpec(t, m, "beta", "TASK.md", sampleSpec)
	cmd := press(t, m, "r")
	finishRevision(t, m, fake, path, cmd)
	if m.specs.diff == nil {
		t.Fatal("no diff after the revision")
	}

	press(t, m, "esc", "j", "enter") // open beta
	cursorTo(t, m, "First line.")
	press(t, m, "n")
	typeText(t, m, "hm")
	press(t, m, "enter")
	if m.specs.entering {
		t.Fatalf("the note was not saved: %s", toasts(m))
	}

	press(t, m, "esc", "k", "enter") // open alpha
	if a, r := diffKinds(m); a != 1 || r != 2 {
		t.Errorf("alpha diff rows after a note on beta: +%d -%d, want +1 -2", a, r)
	}
}

func TestReviseFailsToStart(t *testing.T) {
	m := newSpecsModel(t)
	m.specs.reviseBin = filepath.Join(t.TempDir(), "missing")
	writeSpec(t, m, "alpha", "TASK.md", notedSpec)
	openSpec(t, m)
	if cmd := press(t, m, "r"); cmd != nil {
		t.Error("a command was returned for a revision that did not start")
	}
	wantToast(t, m, "Revise failed")
	if m.specs.reviseSlug != "" {
		t.Error("the spec is marked as being revised")
	}
}

func TestLastLine(t *testing.T) {
	if got := lastLine([]string{"a", " b ", "", "  "}); got != "b" {
		t.Errorf("lastLine = %q", got)
	}
	if got := lastLine(nil); got != "" {
		t.Errorf("lastLine(nil) = %q", got)
	}
}
