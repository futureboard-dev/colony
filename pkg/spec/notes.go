// Package spec holds the logic on spec text that the server, the CLI and the
// TUI share. It works on strings only: reading and writing files, locking and
// mapping errors to HTTP status codes are left to the callers.
//
// Reviewer notes are stored in TASK.md on the line after their target:
//
//	<!-- note: "quote" — comment -->
package spec

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Errors returned for notes. Callers match them with errors.Is, for example to
// answer 400 for ErrNoteText and ErrNoteLine, and 404 for ErrNoNote.
var (
	// ErrNoteText means the quote or the comment of a new note is empty.
	ErrNoteText = errors.New("quote and comment are required")
	// ErrNoteLine means a line to annotate is not in the text.
	ErrNoteLine = errors.New("line is not in the text")
	// ErrNoNote means there is no note on the line to delete.
	ErrNoNote = errors.New("no note on line")
)

var (
	// noteLinePattern matches the lines FormatNote writes, for deleting. It
	// accepts the CR of a CRLF file.
	noteLinePattern = regexp.MustCompile(`^<!-- note: ".*" — .* -->\r?$`)
	// noteParsePattern matches a note once its line end is removed. It is
	// written to give the same results as NOTE in web/src/screens/specs/doc.ts,
	// where "." leaves out the line terminators of JavaScript.
	noteParsePattern = regexp.MustCompile(`^<!-- note: "([^\n\r\x{2028}\x{2029}]*?)" — ([^\n\r\x{2028}\x{2029}]*) -->$`)
)

// Note is a reviewer's note found in a spec.
type Note struct {
	// FileLine is the line of the comment in the text as stored, from 1. It
	// identifies the note for DeleteNote.
	FileLine int
	// Line is the displayed number of the line the note is about, from 1.
	Line int
	// Quote and Comment are the stored text with "--&gt;" turned back into
	// "-->".
	Quote   string
	Comment string
}

// Line is one displayed line of a spec: a line that is not a note.
type Line struct {
	Text string
	// Line is the position among the displayed lines, from 1.
	Line int
	// FileLine is the position in the text as stored, from 1.
	FileLine int
	// Notes are the notes that follow the line.
	Notes []Note
}

// ParseLines splits a stored spec into its lines, with each note attached to
// the line before it. It gives the same results as parseLines in
// web/src/screens/specs/doc.ts, so it also reads notes inside code blocks. A
// note with no line before it is a line of text, as is any other comment.
func ParseLines(text string) []Line {
	raw := strings.Split(text, "\n")
	if raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	var lines []Line
	for i, l := range raw {
		l = strings.TrimSuffix(l, "\r")
		if m := noteParsePattern.FindStringSubmatch(l); m != nil && len(lines) > 0 {
			target := &lines[len(lines)-1]
			target.Notes = append(target.Notes, Note{
				FileLine: i + 1,
				Line:     target.Line,
				Quote:    noteUnescape(m[1]),
				Comment:  noteUnescape(m[2]),
			})
			continue
		}
		lines = append(lines, Line{Text: l, Line: len(lines) + 1, FileLine: i + 1})
	}
	return lines
}

// FormatNote builds the note comment as a single line. White space is
// collapsed, and "-->" is escaped because it would end the comment early.
func FormatNote(quote, comment string) (string, error) {
	quote, comment = noteClean(quote), noteClean(comment)
	if quote == "" || comment == "" {
		return "", ErrNoteText
	}
	return fmt.Sprintf(`<!-- note: "%s" — %s -->`, quote, comment), nil
}

// IsNoteLine reports whether a line of a spec, with or without a trailing CR,
// is a note as FormatNote writes it.
func IsNoteLine(line string) bool {
	return noteLinePattern.MatchString(line)
}

// AddNote inserts a note after a line of text, and returns the new text. Line
// counts from 1 in the text as stored, including earlier notes. It returns
// ErrNoteLine if the line is not in the text, and ErrNoteText if the quote or
// the comment is empty.
func AddNote(text string, line int, quote, comment string) (string, error) {
	note, err := FormatNote(quote, comment)
	if err != nil {
		return "", err
	}
	lines := strings.Split(text, "\n")
	if line < 1 || line > noteLineCount(lines) {
		return "", fmt.Errorf("%w: %d", ErrNoteLine, line)
	}
	return strings.Join(slices.Insert(lines, line, note), "\n"), nil
}

// DeleteNote removes the note on a line of text, counted from 1 as stored, and
// returns the new text. It returns ErrNoNote if the line is not a note.
func DeleteNote(text string, line int) (string, error) {
	lines := strings.Split(text, "\n")
	if line < 1 || line > len(lines) || !noteLinePattern.MatchString(lines[line-1]) {
		return "", fmt.Errorf("%w: %d", ErrNoNote, line)
	}
	return strings.Join(slices.Delete(lines, line-1, line), "\n"), nil
}

// noteClean puts text on one line and escapes the end of a comment.
func noteClean(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "-->", "--&gt;")
}

// noteUnescape undoes noteClean's escape of the end of a comment.
func noteUnescape(s string) string {
	return strings.ReplaceAll(s, "--&gt;", "-->")
}

// noteLineCount counts lines split on "\n", without the empty string that
// follows a final line break.
func noteLineCount(lines []string) int {
	if lines[len(lines)-1] == "" {
		return len(lines) - 1
	}
	return len(lines)
}
