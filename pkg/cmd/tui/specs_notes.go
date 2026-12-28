package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/futureboard-dev/colony/pkg/spec"
)

// errSpecMoved means TASK.md no longer has what the screen showed at that line,
// because something else edited it.
var errSpecMoved = errors.New("the spec changed on disk")

// editSpecFile rereads a spec's TASK.md, applies edit to it, and writes the
// result through a temporary file in the same directory and a rename, so a
// reader never sees half a file. TASK.hash is left alone, as the server's note
// code leaves it: a note makes TASK.md differ from the hash, which is what
// lets `spec-feature --continue` see that there is something to revise.
func (m *Model) editSpecFile(slug string, edit func(text string) (string, error)) error {
	text, err := m.readSpecText(slug)
	if err != nil {
		return fmt.Errorf("read %s: %w", specTaskFile, err)
	}
	out, err := edit(text)
	if err != nil {
		return err
	}
	path := m.specFile(slug, specTaskFile)
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", specTaskFile, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".TASK.md.*")
	if err != nil {
		return fmt.Errorf("write %s: %w", specTaskFile, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone after the rename
	if _, err := tmp.WriteString(out); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", specTaskFile, err)
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", specTaskFile, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", specTaskFile, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", specTaskFile, err)
	}
	return nil
}

// beginNote opens the note input for the line under the cursor.
func (m *Model) beginNote() {
	s := &m.specs
	if m.noteLocked() {
		return
	}
	row, ok := m.currentRow()
	switch {
	case !ok:
		m.notifier.Push("No line selected", ToastErr)
	case row.kind == spec.DiffRemoved:
		m.notifier.Push("That line was removed by the revision", ToastErr)
	case strings.TrimSpace(row.text) == "":
		// A note needs a quote, and a blank line has none.
		m.notifier.Push("Cannot add a note to a blank line", ToastErr)
	default:
		s.entering = true
		s.entryLine = row.fileLine
		s.entryText = strings.TrimSpace(row.text)
		s.input.SetValue("")
		s.input.Focus()
	}
}

// saveNote writes the note being typed. The input stays open on failure so the
// comment is not lost.
func (m *Model) saveNote() {
	s := &m.specs
	comment := strings.TrimSpace(s.input.Value())
	if comment == "" {
		m.notifier.Push("Write a comment first (Esc cancels)", ToastErr)
		return
	}
	if m.noteLocked() {
		return
	}
	err := m.editSpecFile(s.slug, func(text string) (string, error) {
		for _, l := range spec.ParseLines(text) {
			if l.FileLine == s.entryLine {
				if strings.TrimSpace(l.Text) != s.entryText {
					return "", errSpecMoved
				}
				return spec.AddNote(text, l.FileLine, s.entryText, comment)
			}
		}
		return "", errSpecMoved
	})
	if err != nil {
		m.noteFailed("Add note failed", err)
		return
	}
	s.entering = false
	s.input.Blur()
	s.dropOpenDiff() // the text now differs from the revision's result
	m.loadSpecs()
	m.notifier.Push("Note added "+m.theme.icon(iconApproved), ToastOK)
}

// deleteNoteAtCursor removes the first note under the line at the cursor.
func (m *Model) deleteNoteAtCursor() {
	s := &m.specs
	if m.noteLocked() {
		return
	}
	row, ok := m.currentRow()
	if !ok || len(row.notes) == 0 {
		m.notifier.Push("No note on this line", ToastErr)
		return
	}
	shown := row.notes[0]
	err := m.editSpecFile(s.slug, func(text string) (string, error) {
		for _, l := range spec.ParseLines(text) {
			for _, n := range l.Notes {
				if n.FileLine == shown.FileLine {
					if n.Quote != shown.Quote || n.Comment != shown.Comment {
						return "", errSpecMoved
					}
					return spec.DeleteNote(text, n.FileLine)
				}
			}
		}
		return "", errSpecMoved
	})
	if err != nil {
		m.noteFailed("Delete note failed", err)
		return
	}
	s.dropOpenDiff()
	m.loadSpecs()
	m.notifier.Push("Note deleted", ToastOK)
}

// noteFailed reports a failed edit. When the file moved under the screen, the
// screen is reloaded so the next try uses what is on disk.
func (m *Model) noteFailed(what string, err error) {
	if errors.Is(err, errSpecMoved) {
		m.specs.entering = false
		m.specs.input.Blur()
		m.loadSpecs()
		m.notifier.Push(what+": the spec changed on disk, reloaded", ToastErr)
		return
	}
	m.notifier.Push(what+": "+err.Error(), ToastErr)
}
