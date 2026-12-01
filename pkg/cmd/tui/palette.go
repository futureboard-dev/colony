package tui

import (
	"fmt"
	"strings"
)

// errRequiredFlag reports a required flag left empty in the palette form.
func errRequiredFlag(name string) error {
	return fmt.Errorf("--%s is required", name)
}

// errRequiredArg reports a required positional argument left empty.
func errRequiredArg(name string) error {
	return fmt.Errorf("<%s> is required", name)
}

// flagKind distinguishes the two input shapes a flag can take.
type flagKind int

const (
	flagString flagKind = iota
	flagBool
)

// cmdFlag declares one flag of a runnable colony subcommand. Name is the flag
// name without dashes; Default seeds the field and doubles as the value that
// is omitted from argv when unchanged.
type cmdFlag struct {
	Name        string
	Kind        flagKind
	Default     string
	Placeholder string
	Required    bool
	Help        string
}

// cmdSpec declares a colony subcommand the palette can build and run.
type cmdSpec struct {
	Name       string   // display name and palette key
	Argv       []string // subcommand path, e.g. {"loop", "schedule", "start"}
	Summary    string
	Positional string // label for a leading positional arg, empty if none
	// PosRequired mirrors cobra.ExactArgs(1): submitting without the positional
	// is rejected in the form rather than by the child process.
	PosRequired bool
	// PosFrom seeds the positional from the queue selection when the palette is
	// opened with a task under the cursor. Nil means no prefill.
	PosFrom func(storageTaskRef) string
	Flags   []cmdFlag
	// Flow names this command for the shared tool/model picker (06's
	// flowPicker, reused here per Rollout Phase 2). Empty means the command
	// runs straight from the form, as before. The chosen tool/model is
	// remembered per flow in .colony/state.json (see pkg/config/state.go).
	Flow string
}

// paletteCommands mirrors the cobra definitions in pkg/cmd. Flag names and
// defaults must stay in sync with those files.
var paletteCommands = []cmdSpec{
	{
		Name:    "loop",
		Argv:    []string{"loop"},
		Summary: "Process the task queue",
		Flags: []cmdFlag{
			{Name: "once", Kind: flagBool, Help: "single pass then exit"},
			{Name: "watch", Kind: flagBool, Help: "long-lived daemon"},
			{Name: "lang", Kind: flagString, Placeholder: "unset", Help: "only for tasks with no recorded language"},
			{Name: "max-passes", Kind: flagString, Default: "0", Placeholder: "0", Help: "0 = unlimited"},
			{Name: "max-cycles", Kind: flagString, Default: "3", Placeholder: "3", Help: "inner fix loop cap"},
			{Name: "idle", Kind: flagString, Default: "10", Placeholder: "10", Help: "idle passes before stop"},
			{Name: "escalate-to", Kind: flagString, Placeholder: "model", Help: "escalation model"},
			{Name: "model", Kind: flagString, Placeholder: "model", Help: "override builder/fixer model"},
			{Name: "retry-blocked", Kind: flagBool, Help: "re-queue blocked tasks"},
			{Name: "review", Kind: flagBool, Help: "LLM review gate before done"},
			{Name: "parallel", Kind: flagString, Default: "1", Placeholder: "1", Help: "parts built at once (deps respected)"},
		},
	},
	{
		Name:    "craft",
		Argv:    []string{"craft"},
		Summary: "Build one spec end to end",
		Flow:    "craft",
		Flags: []cmdFlag{
			{Name: "spec", Kind: flagString, Placeholder: "path/to/TASK.md", Help: "spec markdown file"},
			{Name: "lang", Kind: flagString, Required: true, Placeholder: "typescript", Help: "typescript, python, go, none"},
			{Name: "base", Kind: flagString, Placeholder: "branch", Help: "must not be main/master"},
			{Name: "provider", Kind: flagString, Default: "deepseek", Placeholder: "deepseek", Help: "deepseek or anthropic"},
			{Name: "model", Kind: flagString, Placeholder: "model", Help: "override config model"},
			{Name: "resume", Kind: flagString, Placeholder: "worktree path", Help: "re-run gates only"},
			{Name: "continue", Kind: flagString, Placeholder: "worktree path", Help: "continue codegen then gates"},
			{Name: "headless", Kind: flagBool, Help: "run in background"},
			{Name: "no-format", Kind: flagBool, Help: "skip the format gate"},
			{Name: "interactive", Kind: flagBool, Help: "live agent session"},
			{Name: "no-pr", Kind: flagBool, Help: "skip push and PR creation"},
		},
	},
	{
		Name:    "swarm",
		Argv:    []string{"swarm"},
		Summary: "Fan a spec out across subtask agents",
		Flags: []cmdFlag{
			{Name: "spec", Kind: flagString, Placeholder: "path/to/TASK.md", Help: "spec markdown file"},
			{Name: "lang", Kind: flagString, Required: true, Placeholder: "typescript", Help: "typescript, python, go, none"},
			{Name: "mode", Kind: flagString, Default: "standard", Placeholder: "standard", Help: "quick, standard, full"},
			{Name: "review-depth", Kind: flagString, Default: "deep", Placeholder: "deep", Help: "fast or deep"},
			{Name: "no-format", Kind: flagBool, Help: "skip the format gate"},
			{Name: "no-pr", Kind: flagBool, Help: "skip push and PR creation"},
		},
	},
	{
		Name:        "spec-feature",
		Argv:        []string{"spec-feature"},
		Summary:     "Generate a TASK.md spec, or split a spec into parts",
		Positional:  "feature-name",
		PosRequired: true,
		Flags: []cmdFlag{
			{Name: "file", Kind: flagString, Placeholder: "requirements.md", Help: "read requirements from file"},
			{Name: "provider", Kind: flagString, Default: "deepseek", Placeholder: "deepseek", Help: "deepseek or anthropic"},
			{Name: "interactive", Kind: flagBool, Help: "collaborate in a live session"},
			{Name: "continue", Kind: flagBool, Help: "revise existing TASK.md"},
			{Name: "split", Kind: flagBool, Help: "split into parts + PLAN.md (--file: split that spec as-is)"},
			{Name: "force", Kind: flagBool, Help: "overwrite an existing parts/ directory"},
		},
	},
	{
		Name:    "task add --group",
		Argv:    []string{"task", "add"},
		Summary: "Enqueue a split spec directory as a dependency-ordered group",
		Flags: []cmdFlag{
			{Name: "group", Kind: flagString, Required: true, Placeholder: "path/to/.colony/specs/<name>", Help: "spec directory with parts/ (from spec-feature --split)"},
			{Name: "lang", Kind: flagString, Required: true, Placeholder: "go", Help: "typescript, python, go, none"},
			{Name: "base", Kind: flagString, Placeholder: "branch", Help: "epic branch base (default: repo default branch)"},
		},
	},
	{
		Name:    "loop status",
		Argv:    []string{"loop", "status"},
		Summary: "Queue, feedback, daemon liveness, sessions",
		Flags: []cmdFlag{
			{Name: "state", Kind: flagString, Placeholder: "open", Help: "open, needs-fix, blocked, done"},
			{Name: "json", Kind: flagBool, Help: "structured JSON output"},
		},
	},
	{
		Name:        "loop run",
		Argv:        []string{"loop", "run"},
		Summary:     "Run one task by ID through build→gate→fix",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storageTaskRef) string { return t.ID },
		Flags: []cmdFlag{
			{Name: "lang", Kind: flagString, Placeholder: "unset", Help: "only for tasks with no recorded language"},
		},
	},
	{
		Name:        "loop retry-review",
		Argv:        []string{"loop", "retry-review"},
		Summary:     "Re-run only the review gate on a blocked task",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storageTaskRef) string { return t.ID },
		Flow:        "review",
	},
	{
		Name:        "loop retry-gate",
		Argv:        []string{"loop", "retry-gate"},
		Summary:     "Re-run from the gate step on a blocked task",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storageTaskRef) string { return t.ID },
	},
	{
		Name:    "loop schedule start",
		Argv:    []string{"loop", "schedule", "start"},
		Summary: "Install a cron/launchd schedule",
		Flags: []cmdFlag{
			{Name: "every", Kind: flagString, Default: "10m", Placeholder: "10m", Help: "interval, minimum 1m"},
		},
	},
	{
		Name:    "loop schedule stop",
		Argv:    []string{"loop", "schedule", "stop"},
		Summary: "Remove the installed schedule",
	},
	{
		Name:    "loop clear",
		Argv:    []string{"loop", "clear"},
		Summary: "Remove tasks from the queue",
		Flags: []cmdFlag{
			{Name: "state", Kind: flagString, Placeholder: "open", Help: "remove all tasks in a state"},
			{Name: "all", Kind: flagBool, Help: "remove every task"},
			{Name: "yes", Kind: flagBool, Default: "true", Help: "skip the confirmation prompt"},
		},
	},
	{
		Name:    "gate",
		Argv:    []string{"gate"},
		Summary: "Run quality gates on the current directory",
		Flags: []cmdFlag{
			{Name: "lang", Kind: flagString, Required: true, Placeholder: "go", Help: "go, typescript, python"},
			{Name: "no-format", Kind: flagBool, Help: "skip the format gate"},
		},
	},
	{
		Name:    "task list",
		Argv:    []string{"task", "list"},
		Summary: "List all active agent worktrees",
	},
	{
		Name:        "task done",
		Argv:        []string{"task", "done"},
		Summary:     "Clean up worktree and branch after merge",
		Positional:  "branch",
		PosRequired: true,
		PosFrom:     func(t storageTaskRef) string { return t.Branch },
		Flags: []cmdFlag{
			{Name: "worktree-only", Kind: flagBool, Help: "remove worktree, keep local branch"},
			{Name: "yes", Kind: flagBool, Default: "true", Help: "skip the confirmation prompt"},
		},
	},
	{
		Name:    "mission run",
		Argv:    []string{"mission", "run"},
		Summary: "Execute a *.mission.yaml file",
		Flags: []cmdFlag{
			{Name: "mission", Kind: flagString, Required: true, Placeholder: "path/to/x.mission.yaml", Help: "mission file"},
			{Name: "input", Kind: flagString, Placeholder: "text", Help: "override the mission's input"},
			{Name: "output", Kind: flagString, Placeholder: "path", Help: "write final output to a file"},
		},
	},
	{
		Name:    "mission audit",
		Argv:    []string{"mission", "audit"},
		Summary: "Query mission run history",
		Flags: []cmdFlag{
			{Name: "session", Kind: flagString, Placeholder: "session-id", Help: "filter by session"},
			{Name: "decision", Kind: flagString, Placeholder: "REJECTED", Help: "filter steps by decision"},
			{Name: "status", Kind: flagString, Placeholder: "running", Help: "running, failed, completed"},
			{Name: "purge", Kind: flagBool, Help: "delete matching sessions and steps"},
			{Name: "show-output", Kind: flagBool, Help: "print each agent's output"},
		},
	},
	{
		Name:    "log",
		Argv:    []string{"log"},
		Summary: "Show agent run history",
		Flags: []cmdFlag{
			{Name: "all", Kind: flagBool, Help: "runs across all projects"},
			{Name: "live", Kind: flagBool, Help: "tail live agent activity"},
			{Name: "session", Kind: flagBool, Help: "last session summary"},
		},
	},
	{
		Name:    "init",
		Argv:    []string{"init"},
		Summary: "Create .colony/config.json in this project",
	},
	{
		Name:    "install",
		Argv:    []string{"install"},
		Summary: "Symlink the colony binary into ~/.local/bin",
	},
}

// paletteState holds the palette's selection and in-progress form.
type paletteState struct {
	// picking is true while choosing a command, false while filling its form.
	picking  bool
	cursor   int
	spec     int    // index into paletteCommands once picking is done
	posValue string // positional argument value
	values   []string
	bools    []bool
	focus    int
	scroll   int
	err      string

	// fixPicker, when non-nil, is the shared tool/model picker shown before
	// running a command whose cmdSpec names a Flow (Rollout Phase 2). fixFlow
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
	if idx < 0 || idx >= len(paletteCommands) {
		return
	}
	spec := paletteCommands[idx]
	p := paletteState{picking: false, spec: idx}
	if spec.PosFrom != nil {
		if sel, ok := m.selectedTask(); ok {
			p.posValue = spec.PosFrom(sel)
		}
	}
	p.values = make([]string, len(spec.Flags))
	p.bools = make([]bool, len(spec.Flags))
	for i, f := range spec.Flags {
		if f.Kind == flagBool {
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
	for i, spec := range paletteCommands {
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
func (p *paletteState) fieldCount(spec cmdSpec) int {
	n := len(spec.Flags)
	if spec.Positional != "" {
		n++
	}
	return n
}

// flagIndex maps a focus row to a flag index, reporting false for the
// positional row.
func (p *paletteState) flagIndex(spec cmdSpec, focus int) (int, bool) {
	if spec.Positional == "" {
		return focus, focus < len(spec.Flags)
	}
	if focus == 0 {
		return 0, false
	}
	return focus - 1, focus-1 < len(spec.Flags)
}

// buildArgv assembles the command line, omitting flags left at their default.
// It returns an error when a required flag is empty.
func (p *paletteState) buildArgv(spec cmdSpec) ([]string, error) {
	argv := append([]string{}, spec.Argv...)
	if spec.Positional != "" {
		v := strings.TrimSpace(p.posValue)
		if v == "" && spec.PosRequired {
			return nil, errRequiredArg(spec.Positional)
		}
		if v != "" {
			argv = append(argv, v)
		}
	}
	for i, f := range spec.Flags {
		switch f.Kind {
		case flagBool:
			// A default-on bool still goes on argv: the palette default (e.g.
			// --yes) can differ from cobra's, and the child has no stdin.
			if p.bools[i] {
				argv = append(argv, "--"+f.Name)
			} else if f.Default == "true" {
				argv = append(argv, "--"+f.Name+"=false")
			}
		default:
			v := strings.TrimSpace(p.values[i])
			if v == "" && f.Required {
				return nil, errRequiredFlag(f.Name)
			}
			if v != "" && v != f.Default {
				argv = append(argv, "--"+f.Name, v)
			}
		}
	}
	return argv, nil
}

// commandLine renders the argv preview shown under the form.
func (p *paletteState) commandLine(spec cmdSpec) string {
	argv, err := p.buildArgv(spec)
	if err != nil {
		// Preview the command as typed; the error surfaces on submit.
		argv = append([]string{}, spec.Argv...)
	}
	return "colony " + strings.Join(argv, " ")
}
