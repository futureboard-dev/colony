package tui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/spec"
)

// Files of a spec directory, as pkg/server names them.
const (
	specTaskFile = "TASK.md"
	specPrevFile = "TASK.prev.md"
)

// specSlugPattern is what pkg/server accepts as a spec directory name.
var specSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// specSummary is one line of the spec list.
type specSummary struct {
	slug  string
	notes int
}

// specRow is one line of the open spec as it is shown. A removed row is a line
// of the previous version that the revision took out; it has no notes and
// cannot be annotated.
type specRow struct {
	kind     spec.DiffKind
	text     string
	line     int // displayed line number, from 1; 0 for a removed row
	fileLine int // line in TASK.md as stored; 0 for a removed row
	notes    []spec.Note
}

// specDiff is the result of the last revision, kept while TASK.md still holds
// the text it produced.
type specDiff struct {
	slug  string
	text  string
	lines []spec.DiffLine
}

// specsState is the state of the Specs view.
type specsState struct {
	list       []specSummary
	listCursor int

	open   bool
	slug   string
	text   string
	rows   []specRow
	cursor int
	diff   *specDiff

	// Writing a note: the line it is for is fixed when the input opens, and
	// checked again against the file when the note is saved.
	entering  bool
	input     textinput.Model
	entryLine int
	entryText string

	// reviseSlug is the spec being revised, and reviseBefore its text when the
	// revision started. reviseBin overrides the executable, for tests.
	reviseSlug   string
	reviseBefore string
	reviseBin    string
	runner       *control.Runner // its own, so a revision never takes over the loop's
}

func newSpecsState() specsState {
	in := textinput.New()
	in.Placeholder = "comment"
	in.CharLimit = 500
	return specsState{input: in, runner: control.NewRunner()}
}

// specsDir is the directory holding one directory per spec. It is empty when
// the colony directory is unknown, so a model without one never reads from the
// working directory.
func (m *Model) specsDir() string {
	if m.opts.ColonyDir == "" {
		return ""
	}
	return filepath.Join(m.opts.ColonyDir, "specs")
}

func (m *Model) specFile(slug, name string) string {
	return filepath.Join(m.specsDir(), slug, name)
}

// readSpecText reads a spec's TASK.md.
func (m *Model) readSpecText(slug string) (string, error) {
	return m.readSpecFile(slug, specTaskFile)
}

// readSpecFile reads a file of a spec directory. A symlink is refused, since
// the file may not be inside the spec directory.
func (m *Model) readSpecFile(slug, name string) (string, error) {
	if m.specsDir() == "" || !specSlugPattern.MatchString(slug) {
		return "", fs.ErrNotExist
	}
	path := m.specFile(slug, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", name)
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

// loadSpecs reads the spec list and, if a spec is open, its text.
func (m *Model) loadSpecs() {
	s := &m.specs
	s.list = nil
	if dir := m.specsDir(); dir != "" {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.IsDir() || !specSlugPattern.MatchString(e.Name()) {
				continue
			}
			text, err := m.readSpecText(e.Name())
			if err != nil {
				continue
			}
			s.list = append(s.list, specSummary{slug: e.Name(), notes: countNotes(text)})
		}
	}
	s.listCursor = clamp(s.listCursor, 0, maxInt(0, len(s.list)-1))
	if s.open {
		m.reloadOpenSpec()
	}
}

// countNotes counts the notes in a spec.
func countNotes(text string) int {
	n := 0
	for _, l := range spec.ParseLines(text) {
		n += len(l.Notes)
	}
	return n
}

// reloadOpenSpec rereads the open spec. The spec is closed if it is gone.
func (m *Model) reloadOpenSpec() {
	s := &m.specs
	text, err := m.readSpecText(s.slug)
	if err != nil {
		s.open, s.entering = false, false
		s.input.Blur()
		return
	}
	s.text = text
	// A diff of another spec stays for when that spec is opened; one of this
	// spec goes once its text is no longer what the revision produced.
	if s.diff != nil && s.diff.slug == s.slug && s.diff.text != text {
		s.diff = nil
	}
	s.rows = buildSpecRows(text, s.openDiff())
	s.cursor = clamp(s.cursor, 0, maxInt(0, len(s.rows)-1))
}

// openDiff is the revision diff of the open spec, or nil.
func (s *specsState) openDiff() *specDiff {
	if s.diff != nil && s.diff.slug == s.slug {
		return s.diff
	}
	return nil
}

// dropOpenDiff forgets the open spec's diff, leaving other specs' alone.
func (s *specsState) dropOpenDiff() {
	if s.openDiff() != nil {
		s.diff = nil
	}
}

// refreshSpecs keeps the view current with edits made elsewhere, such as notes
// added in the web UI. It leaves the screen alone while a note is being typed.
func (m *Model) refreshSpecs() {
	if m.view == ViewSpecs && !m.specs.entering {
		m.loadSpecs()
	}
}

// buildSpecRows lists the lines to show: the lines of the text, or with a diff
// the lines of both versions.
func buildSpecRows(text string, diff *specDiff) []specRow {
	parsed := spec.ParseLines(text)
	if diff == nil {
		rows := make([]specRow, len(parsed))
		for i, l := range parsed {
			rows[i] = specRow{kind: spec.DiffSame, text: l.Text, line: l.Line, fileLine: l.FileLine, notes: l.Notes}
		}
		return rows
	}
	byFileLine := make(map[int]spec.Line, len(parsed))
	for _, l := range parsed {
		byFileLine[l.FileLine] = l
	}
	var rows []specRow
	for _, d := range diff.lines {
		if d.Kind == spec.DiffRemoved {
			rows = append(rows, specRow{kind: spec.DiffRemoved, text: d.Text})
			continue
		}
		if l, ok := byFileLine[d.New]; ok {
			rows = append(rows, specRow{kind: d.Kind, text: l.Text, line: l.Line, fileLine: l.FileLine, notes: l.Notes})
		}
	}
	return rows
}

// handleSpecsKey handles the keys of the Specs view. Keys it does not handle
// fall through to the global ones.
func (m *Model) handleSpecsKey(key tea.KeyMsg) (bool, tea.Cmd) {
	s := &m.specs
	if s.entering {
		return m.handleNoteInputKey(key)
	}
	k := key.String()
	if !s.open {
		switch k {
		case "j", "down":
			s.listCursor = clamp(s.listCursor+1, 0, maxInt(0, len(s.list)-1))
		case "k", "up":
			s.listCursor = clamp(s.listCursor-1, 0, maxInt(0, len(s.list)-1))
		case "g":
			s.listCursor = 0
		case "G":
			s.listCursor = maxInt(0, len(s.list)-1)
		case "enter":
			m.openSpecAt(s.listCursor)
		case "n", "x", "r":
			m.notifier.Push("Open a spec first (Enter)", ToastErr)
		default:
			return false, nil
		}
		return true, nil
	}

	last := maxInt(0, len(s.rows)-1)
	switch k {
	case "j", "down":
		s.cursor = clamp(s.cursor+1, 0, last)
	case "k", "up":
		s.cursor = clamp(s.cursor-1, 0, last)
	case "g":
		s.cursor = 0
	case "G":
		s.cursor = last
	case "esc":
		s.open = false
		m.loadSpecs()
	case "n":
		m.beginNote()
	case "x":
		m.deleteNoteAtCursor()
	case "r":
		return true, m.reviseOpenSpec()
	default:
		return false, nil
	}
	return true, nil
}

// openSpecAt opens the listed spec.
func (m *Model) openSpecAt(i int) {
	s := &m.specs
	if i < 0 || i >= len(s.list) {
		return
	}
	s.open, s.slug, s.cursor = true, s.list[i].slug, 0
	m.reloadOpenSpec()
}

// noteLocked reports whether notes on the open spec cannot change because a
// revision is rewriting it.
func (m *Model) noteLocked() bool {
	if m.specs.reviseSlug != "" && m.specs.reviseSlug == m.specs.slug {
		m.notifier.Push("Revising "+m.specs.slug+" — notes are locked until it ends", ToastErr)
		return true
	}
	return false
}

// currentRow returns the row under the cursor.
func (m *Model) currentRow() (specRow, bool) {
	s := &m.specs
	if s.cursor < 0 || s.cursor >= len(s.rows) {
		return specRow{}, false
	}
	return s.rows[s.cursor], true
}

// handleNoteInputKey routes keys to the note input. Ctrl+C still quits.
func (m *Model) handleNoteInputKey(key tea.KeyMsg) (bool, tea.Cmd) {
	s := &m.specs
	switch key.String() {
	case "ctrl+c":
		return false, nil
	case "esc":
		s.entering = false
		s.input.Blur()
		return true, nil
	case "enter":
		m.saveNote()
		return true, nil
	}
	var cmd tea.Cmd
	s.input, cmd = s.input.Update(key)
	return true, cmd
}

// renderSpecs draws the list or the open spec.
func (m *Model) renderSpecs(w, h int) string {
	if m.specs.open {
		return m.renderSpecDoc(w, h)
	}
	return m.renderSpecList(w, h)
}

func (m *Model) renderSpecList(w, h int) string {
	s := &m.specs
	var b strings.Builder
	b.WriteString(m.theme.Dim.Render(fmt.Sprintf("   %-40s %s", "SPEC", "NOTES")) + "\n")
	if len(s.list) == 0 {
		b.WriteString("\n" + m.theme.Dim.Render("   (no specs — create one with `colony spec-feature <name>`)"))
	}
	rows := maxInt(1, h-3)
	start, end := window(len(s.list), s.listCursor, rows)
	for i := start; i < end; i++ {
		e := s.list[i]
		marker, notes := " ", "-"
		if e.notes > 0 {
			notes = itoa(e.notes)
		}
		if i == s.listCursor {
			marker = m.theme.icon("▶")
		}
		row := fitLine(fmt.Sprintf(" %s %-40s %s", marker, truncate(e.slug, 40), notes), w-2)
		if i == s.listCursor {
			row = m.theme.Selected.Render(row)
		}
		b.WriteString(row + "\n")
	}
	title := fmt.Sprintf("Specs (%d)", len(s.list))
	return m.theme.pane(title, strings.TrimRight(b.String(), "\n"), w, h, true)
}

func (m *Model) renderSpecDoc(w, h int) string {
	s := &m.specs
	inner := w - 2
	rows := h - 2
	if s.entering {
		rows-- // the last line is the note input
	}
	rows = maxInt(1, rows)

	// One screen line per row, plus one per note under it.
	type vline struct{ text, kind string }
	var lines []vline
	cursorAt := 0
	textW := maxInt(8, inner-9)
	for i, r := range s.rows {
		if i == s.cursor {
			cursorAt = len(lines)
		}
		marker, kind := " ", "same"
		switch r.kind {
		case spec.DiffAdded:
			marker, kind = "+", "added"
		case spec.DiffRemoved:
			marker, kind = "-", "removed"
		}
		num := "    "
		if r.line > 0 {
			num = fmt.Sprintf("%4d", r.line)
		}
		body := truncate(strings.ReplaceAll(r.text, "\t", "    "), textW)
		cur := " "
		if i == s.cursor {
			cur = m.theme.icon("▶")
		}
		lines = append(lines, vline{fmt.Sprintf("%s%s %s │ %s", cur, marker, num, body), kind})
		for _, n := range r.notes {
			note := fmt.Sprintf("         %s note: %s", m.theme.icon("▸"), truncate(n.Comment, maxInt(8, inner-18)))
			lines = append(lines, vline{note, "note"})
		}
	}

	var b strings.Builder
	start, end := window(len(lines), cursorAt, rows)
	for i := start; i < end; i++ {
		l := fitLine(lines[i].text, inner)
		switch {
		case i == cursorAt:
			l = m.theme.Selected.Render(l)
		case lines[i].kind == "added":
			l = m.theme.StateDone.Render(l)
		case lines[i].kind == "removed":
			l = m.theme.StateBlocked.Render(l)
		case lines[i].kind == "note":
			l = m.theme.StateNeedsFix.Render(l)
		}
		b.WriteString(l + "\n")
	}
	if len(s.rows) == 0 {
		b.WriteString(m.theme.Dim.Render("  (empty spec)") + "\n")
	}
	body := strings.TrimRight(b.String(), "\n")
	if s.entering {
		pad := strings.Repeat("\n", maxInt(0, rows-strings.Count(body, "\n")-1))
		body += pad + "\n" + " " + m.theme.Accent.Render(fmt.Sprintf("Note on line %d:", s.entryLineDisplay())) + " " + s.input.View()
	}

	title := fmt.Sprintf("%s (%d notes)", s.slug, countNotes(s.text))
	if s.openDiff() != nil {
		title += " — changes from the last revision"
	}
	if s.reviseSlug == s.slug {
		title += " — revising…"
	}
	return m.theme.pane(title, body, w, h, true)
}

// entryLineDisplay is the displayed number of the line a note is being written
// for.
func (s *specsState) entryLineDisplay() int {
	for _, r := range s.rows {
		if r.fileLine == s.entryLine {
			return r.line
		}
	}
	return s.entryLine
}
