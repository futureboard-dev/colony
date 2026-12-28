package spec

import (
	"reflect"
	"strings"
	"testing"
)

// diffShape renders a diff as "  text", "+ text" and "- text" lines.
func diffShape(d []DiffLine) []string {
	var out []string
	for _, l := range d {
		prefix := map[DiffKind]string{DiffSame: "  ", DiffAdded: "+ ", DiffRemoved: "- "}[l.Kind]
		out = append(out, prefix+l.Text)
	}
	return out
}

func TestDiffLines(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		want     []string
	}{
		{"identical", "a\nb\nc\n", "a\nb\nc\n", []string{"  a", "  b", "  c"}},
		{"both empty", "", "", nil},
		{"added in the middle", "a\nc\n", "a\nb\nc\n", []string{"  a", "+ b", "  c"}},
		{"added at the end", "a\n", "a\nb\n", []string{"  a", "+ b"}},
		{"added to empty", "", "a\nb\n", []string{"+ a", "+ b"}},
		{"removed from the start", "a\nb\n", "b\n", []string{"- a", "  b"}},
		{"removed everything", "a\nb\n", "", []string{"- a", "- b"}},
		{"changed line", "a\nb\nc\n", "a\nB\nc\n", []string{"  a", "- b", "+ B", "  c"}},
		{"changed block", "a\nb\nc\nd\n", "a\nx\ny\nd\n", []string{"  a", "- b", "- c", "+ x", "+ y", "  d"}},
		{"separate changes", "a\nb\nc\nd\ne\n", "a\nB\nc\nD\ne\n",
			[]string{"  a", "- b", "+ B", "  c", "- d", "+ D", "  e"}},
		{"moved line is removed and added", "a\nb\nc\n", "b\nc\na\n", []string{"- a", "  b", "  c", "+ a"}},
		{"repeated lines", "x\nx\nx\n", "x\nx\n", []string{"  x", "  x", "- x"}},
		{"blank lines count", "a\n\nb\n", "a\nb\n", []string{"  a", "- ", "  b"}},
		{"line endings are ignored", "a\r\nb\r\n", "a\nb\n", []string{"  a", "  b"}},
		{"missing final newline is the same", "a\nb", "a\nb\n", []string{"  a", "  b"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := diffShape(DiffLines(tc.old, tc.new))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("DiffLines(%q, %q) =\n%q\nwant\n%q", tc.old, tc.new, got, tc.want)
			}
		})
	}
}

func TestDiffLinesPositions(t *testing.T) {
	d := DiffLines("a\nb\nc\n", "a\nx\nc\nd\n")
	want := []DiffLine{
		{DiffSame, "a", 1, 1},
		{DiffRemoved, "b", 2, 0},
		{DiffAdded, "x", 0, 2},
		{DiffSame, "c", 3, 3},
		{DiffAdded, "d", 0, 4},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("got %+v, want %+v", d, want)
	}
}

// A diff must reproduce both texts: the old one from the same and removed
// lines, the new one from the same and added lines.
func TestDiffLinesReproducesBothTexts(t *testing.T) {
	old := "# T\n\none\ntwo\nthree\n\n## B\nfour\n"
	new := "# T\n\none\n2\nthree\nthree and a half\n\n## B\n"
	var gotOld, gotNew []string
	for _, l := range DiffLines(old, new) {
		if l.Kind != DiffAdded {
			gotOld = append(gotOld, l.Text)
		}
		if l.Kind != DiffRemoved {
			gotNew = append(gotNew, l.Text)
		}
	}
	if got := strings.Join(gotOld, "\n") + "\n"; got != old {
		t.Errorf("old text = %q, want %q", got, old)
	}
	if got := strings.Join(gotNew, "\n") + "\n"; got != new {
		t.Errorf("new text = %q, want %q", got, new)
	}
}
