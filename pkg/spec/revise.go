package spec

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Revise merges a model's reply into a spec and returns the revised text. It
// applies the structural rules of ParseSectionReply and ApplySectionOps, and
// two rules on notes: a section that holds a note must be replaced or deleted,
// and no note may remain in the result. A note that needs no change is resolved
// by returning its section without the note. On error the result is "".
func Revise(original, reply string) (string, error) {
	ops, err := ParseSectionReply(reply)
	if err != nil {
		return "", err
	}

	handled := map[string]bool{}
	for _, op := range ops {
		if op.Kind == SectionReplace || op.Kind == SectionDelete {
			handled[op.ID] = true
		}
	}
	for i, sec := range SplitSections(original) {
		id := SectionID(i)
		if !handled[id] && sectionHasNote(sec) {
			return "", fmt.Errorf("section %s holds a note but the reply neither replaces nor deletes it", id)
		}
	}

	revised, err := ApplySectionOps(original, ops)
	if err != nil {
		return "", err
	}
	if sectionHasNote(revised) {
		return "", errors.New("the revised spec still holds a note: the reply must return sections without their notes")
	}
	return revised, nil
}

// sectionHasNote reports whether text holds a note line, in the form FormatNote
// writes or in the form ParseLines reads.
func sectionHasNote(text string) bool {
	if slices.ContainsFunc(strings.Split(text, "\n"), IsNoteLine) {
		return true
	}
	for _, l := range ParseLines(text) {
		if len(l.Notes) > 0 {
			return true
		}
	}
	return false
}
