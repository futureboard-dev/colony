package tui

import (
	"strconv"
	"strings"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// paletteState holds the palette's selection and in-progress form.
type paletteState struct {
	// picking is true while choosing a command, false while filling its form.
	picking  bool
	cursor   int
	spec     int    // index into control.Commands once picking is done
	posValue string // positional argument value
	values   []string
	bools    []bool
	focus    int
	scroll   int
	err      string

	// fixPicker, when non-nil, is the shared tool/model picker shown before
	// running a command whose CommandSpec names a Flow (Rollout Phase 2). fixFlow
	// is that command's flow name, used to remember the choice.
	fixPicker *flowPicker
	fixFlow   string
}

// openPalette resets the palette to the command chooser.
func (m *Model) openPalette() {
	m.modal = ModalPalette
	m.palette = paletteState{picking: true}
}

// selectPaletteCommand moves from the chooser into the selected command's form.
func (m *Model) selectPaletteCommand(idx int) {
	if idx < 0 || idx >= len(control.Commands) {
		return
	}
	spec := control.Commands[idx]
	p := paletteState{picking: false, spec: idx}
	if spec.PosFrom != nil {
		if sel, ok := m.selectedTask(); ok {
			p.posValue = spec.PosFrom(storage.Task{ID: sel.ID, Branch: sel.Branch})
		}
	}
	p.values = make([]string, len(spec.Flags))
	p.bools = make([]bool, len(spec.Flags))
	for i, f := range spec.Flags {
		if f.Kind == control.FlagBool {
			p.bools[i] = f.Default == "true"
			continue
		}
		p.values[i] = f.Default
	}
	m.palette = p
}

// openPaletteAt opens the palette straight on the named command's form with
// the cursor on one of its flags, for shortcuts like Loop Control's parallel run.
func (m *Model) openPaletteAt(name, flag string) {
	for i, spec := range control.Commands {
		if spec.Name != name {
			continue
		}
		m.modal = ModalPalette
		m.selectPaletteCommand(i)
		for j, f := range spec.Flags {
			if f.Name == flag {
				m.palette.focus = j
				if spec.Positional != "" {
					m.palette.focus++
				}
			}
		}
		return
	}
}

// paletteFieldCount counts the focusable rows in the form: the optional
// positional argument plus every flag.
func (p *paletteState) fieldCount(spec control.CommandSpec) int {
	n := len(spec.Flags)
	if spec.Positional != "" {
		n++
	}
	return n
}

// flagIndex maps a focus row to a flag index, reporting false for the
// positional row.
func (p *paletteState) flagIndex(spec control.CommandSpec, focus int) (int, bool) {
	if spec.Positional == "" {
		return focus, focus < len(spec.Flags)
	}
	if focus == 0 {
		return 0, false
	}
	return focus - 1, focus-1 < len(spec.Flags)
}

// buildArgv assembles the command line from the form. It returns an error when
// a required flag is empty.
func (p *paletteState) buildArgv(spec control.CommandSpec) ([]string, error) {
	fields := make(map[string]string, len(spec.Flags))
	for i, f := range spec.Flags {
		if f.Kind == control.FlagBool {
			fields[f.Name] = strconv.FormatBool(p.bools[i])
		} else {
			fields[f.Name] = p.values[i]
		}
	}
	return spec.Assemble(fields, p.posValue)
}

// commandLine renders the argv preview shown under the form.
func (p *paletteState) commandLine(spec control.CommandSpec) string {
	argv, err := p.buildArgv(spec)
	if err != nil {
		// Preview the command as typed; the error surfaces on submit.
		argv = append([]string{}, spec.Argv...)
	}
	return "colony " + strings.Join(argv, " ")
}
