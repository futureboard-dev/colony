package spec

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const noteTask = "# Feature: Rate limiting\n\n## Acceptance\n- Limits configured per route\n- burst allowance TBD\n" +
	"<!-- note: \"burst allowance\" — burst = 2× limit -->\n## Gates\n- go test ./pkg/limit/...\n"

func TestParseLines(t *testing.T) {
	t.Run("takes notes out and keeps both line numbers", func(t *testing.T) {
		lines := ParseLines(noteTask)
		for _, l := range lines {
			if strings.Contains(l.Text, "<!--") {
				t.Errorf("note left in the text: %q", l.Text)
			}
		}
		want := Line{
			Text: "- burst allowance TBD", Line: 5, FileLine: 5,
			Notes: []Note{{FileLine: 6, Line: 5, Quote: "burst allowance", Comment: "burst = 2× limit"}},
		}
		if !reflect.DeepEqual(lines[4], want) {
			t.Errorf("got %+v, want %+v", lines[4], want)
		}
		if g := lines[5]; g.Text != "## Gates" || g.Line != 6 || g.FileLine != 7 {
			t.Errorf("line after the note: %+v", g)
		}
	})

	t.Run("puts several notes on the same line", func(t *testing.T) {
		lines := ParseLines("x y\n<!-- note: \"x\" — one -->\n<!-- note: \"y\" — two -->\n")
		if len(lines) != 1 {
			t.Fatalf("got %d lines, want 1", len(lines))
		}
		want := []Note{
			{FileLine: 2, Line: 1, Quote: "x", Comment: "one"},
			{FileLine: 3, Line: 1, Quote: "y", Comment: "two"},
		}
		if !reflect.DeepEqual(lines[0].Notes, want) {
			t.Errorf("got %+v, want %+v", lines[0].Notes, want)
		}
	})

	t.Run("undoes the escaped comment end and accepts CRLF", func(t *testing.T) {
		lines := ParseLines("a --> b\r\n<!-- note: \"a --&gt; b\" — use --&gt; -->\r\n")
		if len(lines) != 1 || lines[0].Text != "a --> b" {
			t.Fatalf("got %+v", lines)
		}
		want := Note{FileLine: 2, Line: 1, Quote: "a --> b", Comment: "use -->"}
		if got := lines[0].Notes[0]; got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("shows a note with no line before it, and other comments, as text", func(t *testing.T) {
		const note = `<!-- note: "x" — y -->`
		got := lineTexts(ParseLines(note + "\n<!-- todo -->"))
		if want := []string{note, "<!-- todo -->"}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("reads notes inside code blocks, as the web UI does", func(t *testing.T) {
		lines := ParseLines("```\nexample\n<!-- note: \"example\" — c -->\n```\n")
		if got := lineTexts(lines); !reflect.DeepEqual(got, []string{"```", "example", "```"}) {
			t.Errorf("got %q", got)
		}
		if len(lines[1].Notes) != 1 {
			t.Errorf("notes %+v", lines[1].Notes)
		}
	})

	t.Run("splits the quote at the first closing quote", func(t *testing.T) {
		lines := ParseLines("a\n<!-- note: \"p\" — q\" — r -->")
		if got := lines[0].Notes[0]; got.Quote != "p" || got.Comment != `q" — r` {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("does not read a line break inside a note", func(t *testing.T) {
		// "." in the web parser stops at a lone CR, so the line is text.
		got := lineTexts(ParseLines("a\n<!-- note: \"x\" — y\rz -->"))
		if len(got) != 2 {
			t.Errorf("got %q", got)
		}
	})

	t.Run("empty text and blank lines", func(t *testing.T) {
		if got := ParseLines(""); len(got) != 0 {
			t.Errorf("empty text: %+v", got)
		}
		if got := lineTexts(ParseLines("a\n\nb")); !reflect.DeepEqual(got, []string{"a", "", "b"}) {
			t.Errorf("got %q", got)
		}
		if got := lineTexts(ParseLines("\n")); !reflect.DeepEqual(got, []string{""}) {
			t.Errorf("got %q", got)
		}
	})
}

func lineTexts(lines []Line) []string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out
}

func TestAddNoteThenDelete(t *testing.T) {
	const original = "# Pay\n\nuse stripe\nlast\n"
	added, err := AddNote(original, 3, "stripe", "or adyen?")
	if err != nil {
		t.Fatal(err)
	}
	if want := "# Pay\n\nuse stripe\n<!-- note: \"stripe\" — or adyen? -->\nlast\n"; added != want {
		t.Errorf("added %q, want %q", added, want)
	}
	for _, line := range []int{3, 0, 99} {
		if _, err := DeleteNote(added, line); !errors.Is(err, ErrNoNote) {
			t.Errorf("delete line %d: %v", line, err)
		}
	}
	got, err := DeleteNote(added, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got != original {
		t.Errorf("after delete %q", got)
	}
}

func TestAddNote(t *testing.T) {
	const original = "# Pay\n\nuse stripe\nlast\n"
	t.Run("after the last line", func(t *testing.T) {
		got, err := AddNote(original, 4, "last", "c")
		if err != nil {
			t.Fatal(err)
		}
		if want := original + "<!-- note: \"last\" — c -->\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("after the last line without a final line break", func(t *testing.T) {
		got, err := AddNote("a", 1, "a", "c")
		if err != nil {
			t.Fatal(err)
		}
		if want := "a\n<!-- note: \"a\" — c -->"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("in a CRLF file the note is read back", func(t *testing.T) {
		got, err := AddNote("a\r\nb\r\n", 1, "a", "c")
		if err != nil {
			t.Fatal(err)
		}
		lines := ParseLines(got)
		if len(lines) != 2 || len(lines[0].Notes) != 1 || lines[0].Text != "a" {
			t.Errorf("got %+v from %q", lines, got)
		}
	})
	t.Run("a second note goes after the first", func(t *testing.T) {
		one, _ := AddNote(original, 3, "stripe", "one")
		two, err := AddNote(one, 3, "use", "two")
		if err != nil {
			t.Fatal(err)
		}
		if n := ParseLines(two)[2].Notes; len(n) != 2 || n[0].Comment != "two" || n[1].Comment != "one" {
			t.Errorf("notes %+v", n)
		}
	})
	for name, tc := range map[string]struct {
		text, quote, comment string
		line                 int
		want                 error
	}{
		"line zero":          {original, "q", "c", 0, ErrNoteLine},
		"line after the end": {original, "q", "c", 5, ErrNoteLine},
		"negative line":      {original, "q", "c", -1, ErrNoteLine},
		"empty text":         {"", "q", "c", 1, ErrNoteLine},
		"no quote":           {original, "", "c", 1, ErrNoteText},
		"blank comment":      {original, "q", " \n", 1, ErrNoteText},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			if got, err := AddNote(tc.text, tc.line, tc.quote, tc.comment); !errors.Is(err, tc.want) || got != "" {
				t.Errorf("got %q, %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestDeleteNote(t *testing.T) {
	t.Run("a note in a CRLF file", func(t *testing.T) {
		got, err := DeleteNote("a\r\n<!-- note: \"a\" — c -->\r\nb\r\n", 2)
		if err != nil {
			t.Fatal(err)
		}
		if want := "a\r\nb\r\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("only the named note of several", func(t *testing.T) {
		text := "x y\n<!-- note: \"x\" — one -->\n<!-- note: \"y\" — two -->\n"
		got, err := DeleteNote(text, 2)
		if err != nil {
			t.Fatal(err)
		}
		if want := "x y\n<!-- note: \"y\" — two -->\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("rejects a line that is not a note", func(t *testing.T) {
		for _, line := range []int{1, 2, 3} {
			text := "a\n<!-- todo -->\n"
			if _, err := DeleteNote(text, line); !errors.Is(err, ErrNoNote) {
				t.Errorf("line %d: %v", line, err)
			}
		}
	})
}

func TestFormatNote(t *testing.T) {
	t.Run("stays one comment", func(t *testing.T) {
		got, err := FormatNote("A --> B\nC", "why\r\nnot --> D?")
		if err != nil {
			t.Fatal(err)
		}
		if want := `<!-- note: "A --&gt; B C" — why not --&gt; D? -->`; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if !IsNoteLine(got) {
			t.Error("the note would not be recognised for deletion")
		}
		if strings.Count(got, "-->") != 1 {
			t.Errorf("comment ends early: %q", got)
		}
	})
	t.Run("round trips through ParseLines", func(t *testing.T) {
		note, err := FormatNote("a --> b", "use --> here")
		if err != nil {
			t.Fatal(err)
		}
		n := ParseLines("a --> b\n" + note)[0].Notes
		if len(n) != 1 || n[0].Quote != "a --> b" || n[0].Comment != "use --> here" {
			t.Errorf("notes %+v", n)
		}
	})
	t.Run("requires both parts", func(t *testing.T) {
		for _, tc := range [][2]string{{"", "c"}, {"q", ""}, {" ", "c"}, {"q", "\n\t"}} {
			if _, err := FormatNote(tc[0], tc[1]); !errors.Is(err, ErrNoteText) {
				t.Errorf("%q: %v", tc, err)
			}
		}
	})
}

func TestIsNoteLine(t *testing.T) {
	for line, want := range map[string]bool{
		`<!-- note: "q" — c -->`:     true,
		"<!-- note: \"q\" — c -->\r": true,
		`<!-- todo -->`:              false,
		`NOTE: "q" — c`:              false,
		``:                           false,
	} {
		if got := IsNoteLine(line); got != want {
			t.Errorf("%q: got %v, want %v", line, got, want)
		}
	}
}
