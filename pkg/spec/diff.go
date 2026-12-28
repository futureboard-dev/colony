package spec

import "strings"

// DiffKind says how a line of a diff relates to the two texts.
type DiffKind int

const (
	// DiffSame is a line that is in both texts.
	DiffSame DiffKind = iota
	// DiffAdded is a line that is only in the new text.
	DiffAdded
	// DiffRemoved is a line that is only in the old text.
	DiffRemoved
)

// DiffLine is one line of a diff.
type DiffLine struct {
	Kind DiffKind
	Text string
	// Old and New are the line's position in the old and new text, from 1.
	// Old is 0 for an added line, and New is 0 for a removed one.
	Old, New int
}

// DiffLines compares two texts line by line and returns the lines of both in
// order. A changed line is a removed line followed by an added one. Line
// endings are not compared, so CRLF and LF text with the same lines give no
// difference. The cost is the product of the line counts, which is fine for
// specs of a few hundred lines.
func DiffLines(oldText, newText string) []DiffLine {
	a, b := diffSplit(oldText), diffSplit(newText)

	// Lines that both texts start or end with are the same; leaving them out of
	// the table keeps it small for the usual case of a few changed sections.
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	midA, midB := a[head:len(a)-tail], b[head:len(b)-tail]

	out := make([]DiffLine, 0, len(a)+len(b))
	for i := 0; i < head; i++ {
		out = append(out, DiffLine{Kind: DiffSame, Text: a[i], Old: i + 1, New: i + 1})
	}
	out = append(out, diffMiddle(midA, midB, head, head)...)
	for i := 0; i < tail; i++ {
		oi, ni := len(a)-tail+i, len(b)-tail+i
		out = append(out, DiffLine{Kind: DiffSame, Text: a[oi], Old: oi + 1, New: ni + 1})
	}
	return out
}

// diffMiddle diffs the lines between the shared head and tail with the longest
// common subsequence. offA and offB are the number of lines before them.
func diffMiddle(a, b []string, offA, offB int) []DiffLine {
	n, m := len(a), len(b)
	// lcs[i*(m+1)+j] is the length of the common subsequence of a[i:] and b[j:].
	lcs := make([]int32, (n+1)*(m+1))
	at := func(i, j int) *int32 { return &lcs[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case a[i] == b[j]:
				*at(i, j) = *at(i+1, j+1) + 1
			case *at(i+1, j) >= *at(i, j+1):
				*at(i, j) = *at(i+1, j)
			default:
				*at(i, j) = *at(i, j+1)
			}
		}
	}

	var out []DiffLine
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			out = append(out, DiffLine{Kind: DiffSame, Text: a[i], Old: offA + i + 1, New: offB + j + 1})
			i++
			j++
		case i < n && (j == m || *at(i+1, j) >= *at(i, j+1)):
			out = append(out, DiffLine{Kind: DiffRemoved, Text: a[i], Old: offA + i + 1})
			i++
		default:
			out = append(out, DiffLine{Kind: DiffAdded, Text: b[j], New: offB + j + 1})
			j++
		}
	}
	return out
}

// diffSplit splits a text into lines without their line endings. A final line
// ending does not start another line.
func diffSplit(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}
