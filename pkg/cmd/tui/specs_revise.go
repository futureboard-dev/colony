package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/spec"
)

// specReviseDoneMsg reports that `spec-feature <slug> --continue` ended. Tail
// is the last line it printed, which is where its error is.
type specReviseDoneMsg struct {
	slug string
	err  error
	tail string
}

// reviseOpenSpec revises the open spec from its notes with
// `spec-feature <slug> --continue`, in the view's own runner. It does not go
// through startLoop: a revision does not touch the loop, so it may run while
// the loop does, and it does not take over Live Output.
func (m *Model) reviseOpenSpec() tea.Cmd {
	s := &m.specs
	slug := s.slug
	if s.reviseSlug != "" {
		m.notifier.Push("Already revising "+s.reviseSlug, ToastErr)
		return nil
	}
	// Count from the file, since the screen may be behind.
	text, err := m.readSpecText(slug)
	if err != nil {
		m.notifier.Push("Revise failed: "+err.Error(), ToastErr)
		return nil
	}
	if countNotes(text) == 0 {
		m.notifier.Push("No notes to revise with — add one with n", ToastErr)
		return nil
	}

	bin := s.reviseBin
	if bin == "" {
		bin = colonyBinary()
	}
	drainLines(s.runner)
	label := "spec-feature " + slug + " --continue"
	args := []string{"spec-feature", slug, "--continue"}
	if err := s.runner.Start(bin, or(m.opts.Root, "."), label, args); err != nil {
		m.notifier.Push("Revise failed: "+err.Error(), ToastErr)
		return nil
	}
	s.reviseSlug, s.reviseBefore = slug, text
	m.notifier.Push("Revising "+slug+"…", ToastOK)

	runner := s.runner
	return func() tea.Msg {
		err := runner.Wait()
		return specReviseDoneMsg{slug: slug, err: err, tail: lastLine(drainLines(runner))}
	}
}

// drainLines empties the runner's output buffer and returns what was in it.
func drainLines(r *control.Runner) []string {
	var out []string
	for {
		select {
		case l := <-r.Lines():
			out = append(out, l)
		default:
			return out
		}
	}
}

// lastLine returns the last line that has text.
func lastLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// handleReviseDone ends a revision. On failure the notes stay, since the
// command leaves TASK.md alone when it fails. On success the spec is reloaded
// and compared with TASK.prev.md.
func (m *Model) handleReviseDone(msg specReviseDoneMsg) tea.Cmd {
	s := &m.specs
	before := s.reviseBefore
	s.reviseSlug, s.reviseBefore = "", ""

	if msg.err != nil {
		reason := msg.err.Error()
		if msg.tail != "" {
			reason = msg.tail
		}
		m.notifier.Push("Revision of "+msg.slug+" failed: "+reason, ToastErr)
		m.loadSpecs()
		return nil
	}

	text, err := m.readSpecText(msg.slug)
	if err != nil {
		m.notifier.Push("Revision of "+msg.slug+" ended, but reading it failed: "+err.Error(), ToastErr)
		m.loadSpecs()
		return nil
	}
	if text == before {
		m.notifier.Push("Revision of "+msg.slug+" changed nothing", ToastOK)
		m.loadSpecs()
		return nil
	}
	prev, err := m.readSpecFile(msg.slug, specPrevFile)
	if err != nil {
		prev = before
	}
	s.diff = &specDiff{slug: msg.slug, text: text, lines: spec.DiffLines(prev, text)}
	added, removed := 0, 0
	for _, d := range s.diff.lines {
		switch d.Kind {
		case spec.DiffAdded:
			added++
		case spec.DiffRemoved:
			removed++
		}
	}
	m.loadSpecs()
	m.notifier.Push("Revised "+msg.slug+": +"+itoa(added)+" -"+itoa(removed)+" lines", ToastOK)
	return nil
}
