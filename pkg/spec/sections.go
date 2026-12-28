package spec

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SectionOpKind is the kind of one operation in a model reply.
type SectionOpKind string

const (
	SectionReplace     SectionOpKind = "REPLACE"
	SectionInsertAfter SectionOpKind = "INSERT AFTER"
	SectionDelete      SectionOpKind = "DELETE"
)

// SectionOp is one parsed operation. Body is empty for SectionDelete.
type SectionOp struct {
	Kind SectionOpKind
	ID   string
	Body string
}

var (
	// sectionMarkerRe matches any line shaped like one of our markers.
	sectionMarkerRe = regexp.MustCompile(`^<<<[A-Z]+(?: [A-Z]+)*(?: S[0-9]+)?>>>$`)
	sectionIDRe     = regexp.MustCompile(`^S[0-9]+$`)
	sectionHeadRe   = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]|$)`)
	sectionFenceRe  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
)

// SectionID returns the ID of the section at zero-based index i: S01, S02, ...
func SectionID(i int) string {
	return fmt.Sprintf("S%02d", i+1)
}

// sectionLines splits s into lines, each keeping its line ending.
func sectionLines(s string) []string {
	var lines []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

func sectionTrimEOL(line string) string {
	return strings.TrimRight(line, "\r\n")
}

// sectionMarkerText returns the trimmed text of line and whether it is a
// marker line. The source check and the reply parser both use it, so a line
// the parser would read as a marker is always rejected in a source spec.
func sectionMarkerText(line string) (string, bool) {
	text := strings.TrimSpace(sectionTrimEOL(line))
	return text, sectionMarkerRe.MatchString(text)
}

// SplitSections splits a spec at every Markdown heading outside fenced code
// blocks. A section runs from its heading to the next heading of any level;
// text before the first heading is its own section. JoinSections(result)
// returns s unchanged.
func SplitSections(s string) []string {
	var sections []string
	var cur strings.Builder
	fenceChar, fenceLen := byte(0), 0
	for _, line := range sectionLines(s) {
		text := sectionTrimEOL(line)
		if fenceChar != 0 {
			if m := sectionFenceRe.FindStringSubmatch(text); m != nil &&
				m[1][0] == fenceChar && len(m[1]) >= fenceLen && strings.TrimSpace(m[2]) == "" {
				fenceChar, fenceLen = 0, 0
			}
		} else if m := sectionFenceRe.FindStringSubmatch(text); m != nil &&
			(m[1][0] != '`' || !strings.Contains(m[2], "`")) {
			fenceChar, fenceLen = m[1][0], len(m[1])
		} else if sectionHeadRe.MatchString(text) && cur.Len() > 0 {
			sections = append(sections, cur.String())
			cur.Reset()
		}
		cur.WriteString(line)
	}
	if cur.Len() > 0 {
		sections = append(sections, cur.String())
	}
	return sections
}

// JoinSections concatenates sections.
func JoinSections(sections []string) string {
	return strings.Join(sections, "")
}

// sectionCheckMarkers fails if s has a line in marker form, since such a
// line in a returned section could be read as an operation.
func sectionCheckMarkers(s string) error {
	for i, line := range sectionLines(s) {
		if text, ok := sectionMarkerText(line); ok {
			return fmt.Errorf("spec line %d is %q, which looks like a revision marker; change or remove it before revising", i+1, text)
		}
	}
	return nil
}

// MarkSections returns the full spec with a "<<<SECTION S03>>>" line before
// each section.
func MarkSections(s string) (string, error) {
	if err := sectionCheckMarkers(s); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, sec := range SplitSections(s) {
		fmt.Fprintf(&b, "<<<SECTION %s>>>\n", SectionID(i))
		b.WriteString(sec)
	}
	return b.String(), nil
}

// ParseSectionReply parses the operations in a model reply. Text before the
// first operation and after <<<DONE>>> is ignored.
func ParseSectionReply(reply string) ([]SectionOp, error) {
	var ops []SectionOp
	var open *SectionOp
	var body strings.Builder
	done := false
	for _, line := range sectionLines(reply) {
		text, isMarker := sectionMarkerText(line)
		if open != nil {
			if text == "<<<END>>>" {
				open.Body = body.String()
				ops = append(ops, *open)
				open = nil
				body.Reset()
				continue
			}
			if isMarker {
				if strings.HasPrefix(text, "<<<SECTION ") {
					// An echoed input marker is not content; drop it.
					continue
				}
				return nil, fmt.Errorf("reply block %s %s is not closed with <<<END>>>", open.Kind, open.ID)
			}
			body.WriteString(line)
			continue
		}
		if !isMarker {
			continue
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(text, "<<<"), ">>>")
		switch {
		case inner == "DONE":
			done = true
		case strings.HasPrefix(inner, "REPLACE "):
			op, err := replyOp(SectionReplace, strings.TrimPrefix(inner, "REPLACE "))
			if err != nil {
				return nil, err
			}
			open = &op
		case strings.HasPrefix(inner, "INSERT AFTER "):
			op, err := replyOp(SectionInsertAfter, strings.TrimPrefix(inner, "INSERT AFTER "))
			if err != nil {
				return nil, err
			}
			open = &op
		case strings.HasPrefix(inner, "DELETE "):
			op, err := replyOp(SectionDelete, strings.TrimPrefix(inner, "DELETE "))
			if err != nil {
				return nil, err
			}
			ops = append(ops, op)
		case strings.HasPrefix(inner, "SECTION "):
			// The model echoed an input marker; harmless.
		default:
			return nil, fmt.Errorf("reply has an unexpected marker %q", text)
		}
		if done {
			break
		}
	}
	if open != nil {
		return nil, fmt.Errorf("reply block %s %s is not closed with <<<END>>>", open.Kind, open.ID)
	}
	if !done {
		return nil, errors.New("reply has no <<<DONE>>> line; it may be truncated")
	}
	if len(ops) == 0 {
		return nil, errors.New("reply has no operations")
	}
	return ops, nil
}

func replyOp(kind SectionOpKind, id string) (SectionOp, error) {
	id = strings.TrimSpace(id)
	if !sectionIDRe.MatchString(id) {
		return SectionOp{}, fmt.Errorf("reply operation %s has an invalid section ID %q", kind, id)
	}
	return SectionOp{Kind: kind, ID: id}, nil
}

// ApplySectionOps applies ops to spec in memory. Sections that no operation
// touches are kept byte for byte. Several INSERT AFTER operations on one
// section apply in the order given.
func ApplySectionOps(spec string, ops []SectionOp) (string, error) {
	if err := sectionCheckMarkers(spec); err != nil {
		return "", err
	}
	sections := SplitSections(spec)
	index := make(map[string]int, len(sections))
	for i := range sections {
		index[SectionID(i)] = i
	}
	replaced := map[int]string{}
	deleted := map[int]bool{}
	inserts := map[int][]string{}
	for _, op := range ops {
		i, ok := index[op.ID]
		if !ok {
			return "", fmt.Errorf("reply refers to unknown section %s", op.ID)
		}
		switch op.Kind {
		case SectionReplace, SectionDelete:
			_, wasReplaced := replaced[i]
			if wasReplaced || deleted[i] {
				return "", fmt.Errorf("reply changes section %s more than once", op.ID)
			}
			if op.Kind == SectionReplace {
				replaced[i] = op.Body
			} else {
				deleted[i] = true
			}
		case SectionInsertAfter:
			inserts[i] = append(inserts[i], op.Body)
		default:
			return "", fmt.Errorf("unknown operation %q", op.Kind)
		}
	}
	var out strings.Builder
	for i, sec := range sections {
		if body, ok := replaced[i]; ok {
			sec = body
		} else if deleted[i] {
			sec = ""
		}
		out.WriteString(sec)
		for _, ins := range inserts[i] {
			// A last section may lack a final newline; keep inserted text on its own line.
			if cur := out.String(); cur != "" && !strings.HasSuffix(cur, "\n") && ins != "" {
				out.WriteString("\n")
			}
			out.WriteString(ins)
		}
	}
	return out.String(), nil
}

// MergeSectionReply parses reply and applies it to spec.
func MergeSectionReply(spec, reply string) (string, error) {
	ops, err := ParseSectionReply(reply)
	if err != nil {
		return "", err
	}
	return ApplySectionOps(spec, ops)
}
