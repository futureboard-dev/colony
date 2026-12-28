package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/futureboard-dev/colony/pkg/spec"
)

const sampleSpec = "# Title\n\nFirst line.\nSecond line.\n"

// newSpecsModel builds a Specs view model on a temporary colony directory.
func newSpecsModel(t *testing.T) *Model {
	t.Helper()
	m := newTestModel(t, ViewSpecs, sampleStore())
	root := t.TempDir()
	m.opts.Root = root
	m.opts.ColonyDir = filepath.Join(root, ".colony")
	if err := os.MkdirAll(filepath.Join(m.opts.ColonyDir, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return m
}

func writeSpec(t *testing.T, m *Model, slug, file, text string) string {
	t.Helper()
	dir := filepath.Join(m.opts.ColonyDir, "specs", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// press sends keys through Update, as the program does.
func press(t *testing.T, m *Model, keys ...string) tea.Cmd {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = m.Update(key(k))
	}
	return cmd
}

func typeText(t *testing.T, m *Model, s string) {
	t.Helper()
	for _, r := range s {
		press(t, m, string(r))
	}
}

// openSpec loads the list and opens the first spec.
func openSpec(t *testing.T, m *Model) {
	t.Helper()
	m.loadSpecs()
	press(t, m, "enter")
	if !m.specs.open {
		t.Fatal("spec did not open")
	}
}

// toasts returns the messages on screen.
func toasts(m *Model) string {
	var msgs []string
	for _, ts := range m.notifier.All() {
		msgs = append(msgs, ts.Message)
	}
	return strings.Join(msgs, " | ")
}

func wantToast(t *testing.T, m *Model, sub string) {
	t.Helper()
	if !strings.Contains(toasts(m), sub) {
		t.Errorf("toasts = %q, want one containing %q", toasts(m), sub)
	}
}

// cursorTo moves the cursor to the row with the given text.
func cursorTo(t *testing.T, m *Model, text string) {
	t.Helper()
	for i, r := range m.specs.rows {
		if r.text == text {
			m.specs.cursor = i
			return
		}
	}
	t.Fatalf("no row %q", text)
}

func TestSpecsListShowsSpecsWithNoteCounts(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	writeSpec(t, m, "beta", "TASK.md", sampleSpec+"<!-- note: \"First line.\" — a -->\n<!-- note: \"First line.\" — b -->\n")
	writeSpec(t, m, "no-task", "PLAN.md", "# plan\n")  // no TASK.md: not listed
	writeSpec(t, m, "Bad_Name", "TASK.md", sampleSpec) // not a valid slug
	m.loadSpecs()

	if len(m.specs.list) != 2 || m.specs.list[0].slug != "alpha" || m.specs.list[1].slug != "beta" {
		t.Fatalf("list = %+v, want alpha and beta", m.specs.list)
	}
	if m.specs.list[0].notes != 0 || m.specs.list[1].notes != 2 {
		t.Errorf("note counts = %d, %d, want 0, 2", m.specs.list[0].notes, m.specs.list[1].notes)
	}
	out := ansi.Strip(m.View())
	for _, want := range []string{"Specs (2)", "alpha", "beta"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
}

func TestSpecsListEmptyAndWithoutColonyDir(t *testing.T) {
	m := newSpecsModel(t)
	m.loadSpecs()
	if len(m.specs.list) != 0 {
		t.Errorf("list = %+v, want none", m.specs.list)
	}
	if out := ansi.Strip(m.View()); !strings.Contains(out, "no specs") {
		t.Errorf("empty list should say so:\n%s", out)
	}
	press(t, m, "enter") // nothing to open
	if m.specs.open {
		t.Error("Enter opened a spec in an empty list")
	}

	m2 := newTestModel(t, ViewSpecs, sampleStore())
	m2.loadSpecs() // ColonyDir is empty: must not read the working directory
	if len(m2.specs.list) != 0 {
		t.Errorf("list without a colony dir = %+v", m2.specs.list)
	}
}

func TestSpecsViewIsReachableByKeysAndFlagValue(t *testing.T) {
	for _, k := range []string{"6", "p"} {
		m := newSpecsModel(t)
		m.view = ViewDashboard
		press(t, m, k)
		if m.view != ViewSpecs {
			t.Errorf("key %q: view = %v, want Specs", k, m.view)
		}
	}
	if v, ok := FromNumber(6); !ok || v != ViewSpecs {
		t.Errorf("FromNumber(6) = %v, %v", v, ok)
	}
	// Starting on the view loads the list.
	opts := Options{StartView: ViewSpecs, ColonyDir: filepath.Join(t.TempDir(), ".colony")}
	if m := New(opts, nil); m.view != ViewSpecs {
		t.Errorf("start view = %v", m.view)
	}
}

func TestSpecsKeysDoNotClashWithGlobalOnes(t *testing.T) {
	// The keys of this view must reach the view, not a global binding.
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	for _, k := range []string{"j", "k", "g", "G", "n", "x", "r"} {
		m.specs.entering = false
		handled, _ := m.handleViewKey(key(k))
		if !handled {
			t.Errorf("key %q was not handled by the Specs view", k)
		}
		m.notifier = NewNotifier(nil)
	}
	if m.modal != ModalNone {
		t.Errorf("a key opened modal %v", m.modal)
	}
}

func TestSpecsNavigation(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	writeSpec(t, m, "beta", "TASK.md", sampleSpec)
	writeSpec(t, m, "gamma", "TASK.md", sampleSpec)
	m.loadSpecs()

	press(t, m, "j", "j", "j") // stops at the last
	if m.specs.listCursor != 2 {
		t.Errorf("list cursor = %d, want 2", m.specs.listCursor)
	}
	press(t, m, "g")
	if m.specs.listCursor != 0 {
		t.Errorf("g: list cursor = %d", m.specs.listCursor)
	}
	press(t, m, "G")
	if m.specs.listCursor != 2 {
		t.Errorf("G: list cursor = %d", m.specs.listCursor)
	}
	press(t, m, "k", "enter")
	if !m.specs.open || m.specs.slug != "beta" {
		t.Fatalf("Enter opened %q (open=%v), want beta", m.specs.slug, m.specs.open)
	}

	press(t, m, "j", "j")
	if m.specs.cursor != 2 {
		t.Errorf("cursor = %d, want 2", m.specs.cursor)
	}
	press(t, m, "G")
	if m.specs.cursor != len(m.specs.rows)-1 {
		t.Errorf("G: cursor = %d, want %d", m.specs.cursor, len(m.specs.rows)-1)
	}
	press(t, m, "k", "k", "k", "k", "k", "k", "k")
	if m.specs.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after moving up past the top", m.specs.cursor)
	}
	press(t, m, "G", "g")
	if m.specs.cursor != 0 {
		t.Errorf("g: cursor = %d", m.specs.cursor)
	}
	press(t, m, "esc")
	if m.specs.open {
		t.Error("Esc did not go back to the list")
	}
}

func TestSpecsOpenSpecShowsLinesAndNotes(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec+"<!-- note: \"Second line.\" — tighten this -->\n")
	openSpec(t, m)

	out := ansi.Strip(m.View())
	for _, want := range []string{"alpha (1 notes)", "# Title", "First line.", "Second line.", "note: tighten this"} {
		if !strings.Contains(out, want) {
			t.Errorf("view lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "   3 │") {
		t.Errorf("view lacks line numbers:\n%s", out)
	}
}

func TestAddNoteWritesTheNoteAfterTheLine(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	hash := writeSpec(t, m, "alpha", "TASK.hash", "abc\n")
	openSpec(t, m)

	cursorTo(t, m, "First line.")
	press(t, m, "n")
	if !m.specs.entering {
		t.Fatal("n did not open the note input")
	}
	typeText(t, m, "needs --> detail")
	press(t, m, "enter")

	want := "# Title\n\nFirst line.\n<!-- note: \"First line.\" — needs --&gt; detail -->\nSecond line.\n"
	if got := readFile(t, path); got != want {
		t.Errorf("TASK.md =\n%q\nwant\n%q", got, want)
	}
	if got := readFile(t, hash); got != "abc\n" {
		t.Errorf("TASK.hash changed to %q", got)
	}
	if m.specs.entering {
		t.Error("input stayed open after saving")
	}
	if n := countNotes(m.specs.text); n != 1 {
		t.Errorf("open notes = %d, want 1", n)
	}
	if got := m.specs.rows[m.specs.cursor].notes; len(got) != 1 || got[0].Comment != "needs --> detail" {
		t.Errorf("notes under the cursor = %+v", got)
	}
	wantToast(t, m, "Note added")
	if entries, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".TASK.md.*")); len(entries) != 0 {
		t.Errorf("temp files left behind: %v", entries)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, %v, want 0644", info.Mode(), err)
	}
}

func TestAddNoteQuotesTheTrimmedLine(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", "# T\n  - indented item  \n")
	openSpec(t, m)
	cursorTo(t, m, "  - indented item  ")
	press(t, m, "n")
	typeText(t, m, "why")
	press(t, m, "enter")
	if got := readFile(t, path); !strings.Contains(got, `<!-- note: "- indented item" — why -->`) {
		t.Errorf("TASK.md = %q", got)
	}
}

func TestAddNoteOnBlankLineShowsToast(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	m.specs.cursor = 1 // the blank line after the title
	press(t, m, "n")
	if m.specs.entering {
		t.Error("a note input opened on a blank line")
	}
	wantToast(t, m, "blank line")
	if got := readFile(t, path); got != sampleSpec {
		t.Errorf("TASK.md changed: %q", got)
	}
}

func TestAddNoteWithEmptyCommentKeepsInputOpen(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	cursorTo(t, m, "First line.")
	press(t, m, "n", "enter")
	if !m.specs.entering {
		t.Error("input closed on an empty comment")
	}
	wantToast(t, m, "comment")
	if got := readFile(t, path); got != sampleSpec {
		t.Errorf("TASK.md changed: %q", got)
	}

	typeText(t, m, "q") // keys go to the input, not to the global quit
	if m.specs.input.Value() != "q" {
		t.Errorf("input = %q, want q", m.specs.input.Value())
	}
	press(t, m, "esc")
	if m.specs.entering {
		t.Error("Esc did not cancel the input")
	}
	if got := readFile(t, path); got != sampleSpec {
		t.Errorf("TASK.md changed after cancel: %q", got)
	}
}

func TestAddNoteRereadsTheFileBeforeWriting(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	cursorTo(t, m, "Second line.")
	press(t, m, "n")
	typeText(t, m, "hm")

	// Someone adds a line above while the input is open: the screen's line
	// number now points at other text, so nothing may be written.
	changed := "# Title\n\nNew line above.\nFirst line.\nSecond line.\n"
	writeSpec(t, m, "alpha", "TASK.md", changed)
	press(t, m, "enter")

	if got := readFile(t, path); got != changed {
		t.Errorf("TASK.md = %q, want it untouched", got)
	}
	wantToast(t, m, "changed on disk")
	if m.specs.entering {
		t.Error("input stayed open")
	}
	if len(m.specs.rows) != 5 {
		t.Errorf("rows = %d, want the reloaded 5", len(m.specs.rows))
	}
}

func TestAddNoteKeepsTheNotesOfOtherLines(t *testing.T) {
	m := newSpecsModel(t)
	text := "# T\nA\n<!-- note: \"A\" — one -->\nB\n"
	path := writeSpec(t, m, "alpha", "TASK.md", text)
	openSpec(t, m)
	cursorTo(t, m, "B")
	press(t, m, "n")
	typeText(t, m, "two")
	press(t, m, "enter")
	want := "# T\nA\n<!-- note: \"A\" — one -->\nB\n<!-- note: \"B\" — two -->\n"
	if got := readFile(t, path); got != want {
		t.Errorf("TASK.md = %q, want %q", got, want)
	}
}

func TestDeleteNote(t *testing.T) {
	m := newSpecsModel(t)
	text := "# T\nA\n<!-- note: \"A\" — one -->\nB\n<!-- note: \"B\" — two -->\n"
	path := writeSpec(t, m, "alpha", "TASK.md", text)
	hash := writeSpec(t, m, "alpha", "TASK.hash", "abc\n")
	openSpec(t, m)

	cursorTo(t, m, "A")
	press(t, m, "x")
	if got, want := readFile(t, path), "# T\nA\nB\n<!-- note: \"B\" — two -->\n"; got != want {
		t.Errorf("TASK.md = %q, want %q", got, want)
	}
	if got := readFile(t, hash); got != "abc\n" {
		t.Errorf("TASK.hash changed to %q", got)
	}
	wantToast(t, m, "Note deleted")
	if n := countNotes(m.specs.text); n != 1 {
		t.Errorf("open notes = %d, want 1", n)
	}
}

func TestDeleteNoteWithNoNoteShowsToast(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	cursorTo(t, m, "First line.")
	press(t, m, "x")
	wantToast(t, m, "No note on this line")
	if got := readFile(t, path); got != sampleSpec {
		t.Errorf("TASK.md changed: %q", got)
	}
}

func TestDeleteNoteWhenTheNoteIsGone(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", "# T\nA\n<!-- note: \"A\" — one -->\nB\n")
	openSpec(t, m)
	cursorTo(t, m, "A")
	// The note is replaced by another one on the same line number.
	other := "# T\nA\n<!-- note: \"A\" — different -->\nB\n"
	writeSpec(t, m, "alpha", "TASK.md", other)
	press(t, m, "x")
	if got := readFile(t, path); got != other {
		t.Errorf("TASK.md = %q, want it untouched", got)
	}
	wantToast(t, m, "changed on disk")
}

func TestDeleteTheFirstOfSeveralNotesOnALine(t *testing.T) {
	m := newSpecsModel(t)
	path := writeSpec(t, m, "alpha", "TASK.md", "# T\nA\n<!-- note: \"A\" — one -->\n<!-- note: \"A\" — two -->\n")
	openSpec(t, m)
	cursorTo(t, m, "A")
	press(t, m, "x")
	if got, want := readFile(t, path), "# T\nA\n<!-- note: \"A\" — two -->\n"; got != want {
		t.Errorf("TASK.md = %q, want %q", got, want)
	}
}

func TestListKeysThatNeedAnOpenSpec(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	m.loadSpecs()
	for _, k := range []string{"n", "x", "r"} {
		m.notifier = NewNotifier(nil)
		press(t, m, k)
		wantToast(t, m, "Open a spec first")
	}
}

func TestSpecsViewFollowsEditsMadeElsewhere(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	if n := countNotes(m.specs.text); n != 0 {
		t.Fatalf("notes = %d", n)
	}
	// A note added in the web UI shows up on the next poll tick.
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec+"<!-- note: \"Second line.\" — from the web -->\n")
	m.Update(pollTickMsg{})
	if n := countNotes(m.specs.text); n != 1 {
		t.Errorf("notes after a tick = %d, want 1", n)
	}
	// A spec that was deleted closes the view of it.
	if err := os.RemoveAll(filepath.Join(m.opts.ColonyDir, "specs", "alpha")); err != nil {
		t.Fatal(err)
	}
	m.Update(pollTickMsg{})
	if m.specs.open {
		t.Error("the spec stayed open after its directory was removed")
	}
}

func TestTheViewDoesNotReloadWhileANoteIsTyped(t *testing.T) {
	m := newSpecsModel(t)
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec)
	openSpec(t, m)
	cursorTo(t, m, "First line.")
	press(t, m, "n")
	writeSpec(t, m, "alpha", "TASK.md", sampleSpec+"extra\n")
	m.Update(pollTickMsg{})
	if len(m.specs.rows) != 4 {
		t.Errorf("rows = %d, the screen should not change under the input", len(m.specs.rows))
	}
}

func TestSpecsViewRendersAtEverySize(t *testing.T) {
	var long strings.Builder
	for i := 0; i < 80; i++ {
		long.WriteString("line " + strconv.Itoa(i) + " " + strings.Repeat("word ", 40) + "\n")
		if i%7 == 0 {
			long.WriteString("<!-- note: \"line\" — a note that is long enough to be cut " + strings.Repeat("x", 200) + " -->\n")
		}
	}
	for _, size := range frameSizes {
		m := newSpecsModel(t)
		writeSpec(t, m, "alpha", "TASK.md", long.String())
		openSpec(t, m)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.specs.cursor = 40
		m.specs.entering = true // the input line takes a row too
		lines := strings.Split(m.View(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines, want %d", size, len(lines), size[1])
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Errorf("%v: line %d is %d wide", size, i, w)
			}
		}
		if !strings.Contains(ansi.Strip(m.View()), "line 4") {
			t.Errorf("%v: the cursor's line is not on screen", size)
		}
	}
}

func TestBuildSpecRowsMarksAddedAndRemovedLines(t *testing.T) {
	text := "# T\nnew\nkeep\n"
	d := &specDiff{lines: spec.DiffLines("# T\nold\nkeep\n", text)}
	rows := buildSpecRows(text, d)
	var got []string
	for _, r := range rows {
		got = append(got, strconv.Itoa(int(r.kind))+":"+r.text+":"+strconv.Itoa(r.line))
	}
	want := []string{"0:# T:1", "2:old:0", "1:new:2", "0:keep:3"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("rows = %v, want %v", got, want)
	}
}
