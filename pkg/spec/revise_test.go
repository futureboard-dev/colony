package spec

import (
	"strings"
	"testing"
)

const reviseSpec = "# T\n\n## A\nline\n<!-- note: \"line\" — why -->\n\n## B\nbee\n\n## C\ncee\n"

func TestRevise(t *testing.T) {
	t.Run("untouched sections stay identical", func(t *testing.T) {
		got, err := Revise(reviseSpec, "<<<REPLACE S02>>>\n## A\nnew\n\n<<<END>>>\n<<<DONE>>>")
		if err != nil {
			t.Fatal(err)
		}
		if want := "# T\n\n## A\nnew\n\n## B\nbee\n\n## C\ncee\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	t.Run("deleting the section of a note resolves it", func(t *testing.T) {
		got, err := Revise(reviseSpec, "<<<DELETE S02>>>\n<<<DONE>>>")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, "note") || !strings.Contains(got, "## B") {
			t.Errorf("got %q", got)
		}
	})
	t.Run("spec without notes needs no replace", func(t *testing.T) {
		got, err := Revise("# T\nx\n", "<<<INSERT AFTER S01>>>\n## N\n<<<END>>>\n<<<DONE>>>")
		if err != nil || got != "# T\nx\n## N\n" {
			t.Errorf("got %q, %v", got, err)
		}
	})

	fails := map[string]string{
		"note section not returned": "<<<REPLACE S03>>>\n## B\nx\n<<<END>>>\n<<<DONE>>>",
		"note only inserted after":  "<<<INSERT AFTER S02>>>\n## N\n<<<END>>>\n<<<DONE>>>",
		"note kept in replacement":  "<<<REPLACE S02>>>\n## A\n<!-- note: \"a\" — b -->\n<<<END>>>\n<<<DONE>>>",
		"note inserted":             "<<<REPLACE S02>>>\n## A\n<<<END>>>\n<<<INSERT AFTER S03>>>\n<!-- note: \"a\" — b -->\n<<<END>>>\n<<<DONE>>>",
		"missing DONE":              "<<<REPLACE S02>>>\n## A\n<<<END>>>\n",
		"unknown id":                "<<<REPLACE S02>>>\n## A\n<<<END>>>\n<<<DELETE S09>>>\n<<<DONE>>>",
		"two on one section":        "<<<REPLACE S02>>>\n## A\n<<<END>>>\n<<<DELETE S02>>>\n<<<DONE>>>",
		"unclosed block":            "<<<REPLACE S02>>>\n## A\n<<<DONE>>>",
		"no operations":             "<<<DONE>>>",
	}
	for name, reply := range fails {
		t.Run(name, func(t *testing.T) {
			if got, err := Revise(reviseSpec, reply); err == nil || got != "" {
				t.Errorf("got %q, %v; want an error", got, err)
			}
		})
	}
}

func TestReviseHandWrittenCommentsNotChecked(t *testing.T) {
	spec := "# T\n> a quote\nNOTE: do it\n<!-- plain -->\n"
	got, err := Revise(spec, "<<<INSERT AFTER S01>>>\n## N\n<<<END>>>\n<<<DONE>>>")
	if err != nil || !strings.Contains(got, "> a quote") {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestReviseCRLFNote(t *testing.T) {
	spec := "# T\r\nx\r\n<!-- note: \"x\" — y -->\r\n"
	if _, err := Revise(spec, "<<<INSERT AFTER S01>>>\n## N\n<<<END>>>\n<<<DONE>>>"); err == nil {
		t.Error("a note on a CRLF line was not noticed")
	}
}
