package control

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/futureboard-dev/colony/pkg/storage"
)

// errRequiredFlag reports a required flag left empty.
func errRequiredFlag(name string) error {
	return fmt.Errorf("--%s is required", name)
}

// errRequiredArg reports a required positional argument left empty.
func errRequiredArg(name string) error {
	return fmt.Errorf("<%s> is required", name)
}

// FlagKind distinguishes the two input shapes a flag can take.
type FlagKind int

const (
	// FlagString is a flag that takes a value.
	FlagString FlagKind = iota
	// FlagBool is an on/off flag, given as "true" or "false" in form fields.
	FlagBool
)

// FlagSpec declares one flag of a runnable colony subcommand. Name is the flag
// name without dashes; Default seeds the field and doubles as the value that
// is omitted from argv when unchanged.
type FlagSpec struct {
	Name        string
	Kind        FlagKind
	Default     string
	Placeholder string
	Required    bool
	// Interactive marks a flag that takes over the terminal. The TUI can offer
	// it; BuildArgv rejects it, since its callers have no terminal to hand over.
	Interactive bool
	Help        string
}

// CommandSpec declares a colony subcommand a frontend can build and run.
type CommandSpec struct {
	Name       string   // display name and lookup key
	Argv       []string // subcommand path, e.g. {"loop", "schedule", "start"}
	Summary    string
	Positional string // label for a leading positional arg, empty if none
	// PosRequired mirrors cobra.ExactArgs(1): submitting without the positional
	// is rejected in the form rather than by the child process.
	PosRequired bool
	// PosFrom seeds the positional from the selected task. Nil means no prefill.
	PosFrom func(storage.Task) string
	Flags   []FlagSpec
	// Flow names this command for the shared tool/model picker. Empty means the
	// command runs straight from the form. The chosen tool/model is remembered
	// per flow in .colony/state.json (see pkg/config/state.go).
	Flow string
}

// Commands mirrors the cobra definitions in pkg/cmd. Flag names and
// defaults must stay in sync with those files.
var Commands = []CommandSpec{
	{
		Name:    "loop",
		Argv:    []string{"loop"},
		Summary: "Process the task queue",
		Flags: []FlagSpec{
			{Name: "once", Kind: FlagBool, Help: "single pass then exit"},
			{Name: "watch", Kind: FlagBool, Help: "long-lived daemon"},
			{Name: "lang", Kind: FlagString, Placeholder: "unset", Help: "only for tasks with no recorded language"},
			{Name: "max-passes", Kind: FlagString, Default: "0", Placeholder: "0", Help: "0 = unlimited"},
			{Name: "max-cycles", Kind: FlagString, Default: "3", Placeholder: "3", Help: "inner fix loop cap"},
			{Name: "idle", Kind: FlagString, Default: "10", Placeholder: "10", Help: "idle passes before stop"},
			{Name: "escalate-to", Kind: FlagString, Placeholder: "model", Help: "escalation model"},
			{Name: "model", Kind: FlagString, Placeholder: "model", Help: "override builder/fixer model"},
			{Name: "retry-blocked", Kind: FlagBool, Help: "re-queue blocked tasks"},
			{Name: "review", Kind: FlagBool, Help: "LLM review gate before done"},
			{Name: "parallel", Kind: FlagString, Default: "1", Placeholder: "1", Help: "parts built at once (deps respected)"},
		},
	},
	{
		Name:    "craft",
		Argv:    []string{"craft"},
		Summary: "Build one spec end to end",
		Flow:    "craft",
		Flags: []FlagSpec{
			{Name: "spec", Kind: FlagString, Placeholder: "path/to/TASK.md", Help: "spec markdown file"},
			{Name: "lang", Kind: FlagString, Required: true, Placeholder: "typescript", Help: "typescript, python, go, none"},
			{Name: "base", Kind: FlagString, Placeholder: "branch", Help: "must not be main/master"},
			{Name: "provider", Kind: FlagString, Default: "deepseek", Placeholder: "deepseek", Help: "deepseek or anthropic"},
			{Name: "model", Kind: FlagString, Placeholder: "model", Help: "override config model"},
			{Name: "resume", Kind: FlagString, Placeholder: "worktree path", Help: "re-run gates only"},
			{Name: "continue", Kind: FlagString, Placeholder: "worktree path", Help: "continue codegen then gates"},
			{Name: "headless", Kind: FlagBool, Help: "run in background"},
			{Name: "no-format", Kind: FlagBool, Help: "skip the format gate"},
			{Name: "interactive", Kind: FlagBool, Interactive: true, Help: "live agent session"},
			{Name: "no-pr", Kind: FlagBool, Help: "skip push and PR creation"},
		},
	},
	{
		Name:    "swarm",
		Argv:    []string{"swarm"},
		Summary: "Fan a spec out across subtask agents",
		Flags: []FlagSpec{
			{Name: "spec", Kind: FlagString, Placeholder: "path/to/TASK.md", Help: "spec markdown file"},
			{Name: "lang", Kind: FlagString, Required: true, Placeholder: "typescript", Help: "typescript, python, go, none"},
			{Name: "mode", Kind: FlagString, Default: "standard", Placeholder: "standard", Help: "quick, standard, full"},
			{Name: "review-depth", Kind: FlagString, Default: "deep", Placeholder: "deep", Help: "fast or deep"},
			{Name: "no-format", Kind: FlagBool, Help: "skip the format gate"},
			{Name: "no-pr", Kind: FlagBool, Help: "skip push and PR creation"},
		},
	},
	{
		Name:        "spec-feature",
		Argv:        []string{"spec-feature"},
		Summary:     "Generate a TASK.md spec, or split a spec into parts",
		Positional:  "feature-name",
		PosRequired: true,
		Flags: []FlagSpec{
			{Name: "file", Kind: FlagString, Placeholder: "requirements.md", Help: "read requirements from file"},
			{Name: "provider", Kind: FlagString, Default: "deepseek", Placeholder: "deepseek", Help: "deepseek or anthropic"},
			{Name: "interactive", Kind: FlagBool, Interactive: true, Help: "collaborate in a live session"},
			{Name: "continue", Kind: FlagBool, Help: "revise existing TASK.md"},
			{Name: "split", Kind: FlagBool, Help: "split into parts + PLAN.md (--file: split that spec as-is)"},
			{Name: "force", Kind: FlagBool, Help: "overwrite an existing parts/ directory"},
		},
	},
	{
		Name:    "task add --group",
		Argv:    []string{"task", "add"},
		Summary: "Enqueue a split spec directory as a dependency-ordered group",
		Flags: []FlagSpec{
			{Name: "group", Kind: FlagString, Required: true, Placeholder: "path/to/.colony/specs/<name>", Help: "spec directory with parts/ (from spec-feature --split)"},
			{Name: "lang", Kind: FlagString, Required: true, Placeholder: "go", Help: "typescript, python, go, none"},
			{Name: "base", Kind: FlagString, Placeholder: "branch", Help: "epic branch base (default: repo default branch)"},
		},
	},
	{
		Name:    "loop status",
		Argv:    []string{"loop", "status"},
		Summary: "Queue, feedback, daemon liveness, sessions",
		Flags: []FlagSpec{
			{Name: "state", Kind: FlagString, Placeholder: "open", Help: "open, needs-fix, blocked, done"},
			{Name: "json", Kind: FlagBool, Help: "structured JSON output"},
		},
	},
	{
		Name:        "loop run",
		Argv:        []string{"loop", "run"},
		Summary:     "Run one task by ID through build→gate→fix",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storage.Task) string { return t.ID },
		Flags: []FlagSpec{
			{Name: "lang", Kind: FlagString, Placeholder: "unset", Help: "only for tasks with no recorded language"},
		},
	},
	{
		Name:        "loop retry-review",
		Argv:        []string{"loop", "retry-review"},
		Summary:     "Re-run only the review gate on a blocked task",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storage.Task) string { return t.ID },
		Flow:        "review",
	},
	{
		Name:        "loop retry-gate",
		Argv:        []string{"loop", "retry-gate"},
		Summary:     "Re-run from the gate step on a blocked task",
		Positional:  "task-id",
		PosRequired: true,
		PosFrom:     func(t storage.Task) string { return t.ID },
	},
	{
		Name:    "loop schedule start",
		Argv:    []string{"loop", "schedule", "start"},
		Summary: "Install a cron/launchd schedule",
		Flags: []FlagSpec{
			{Name: "every", Kind: FlagString, Default: "10m", Placeholder: "10m", Help: "interval, minimum 1m"},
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
		Flags: []FlagSpec{
			{Name: "state", Kind: FlagString, Placeholder: "open", Help: "remove all tasks in a state"},
			{Name: "all", Kind: FlagBool, Help: "remove every task"},
			{Name: "yes", Kind: FlagBool, Default: "true", Help: "skip the confirmation prompt"},
		},
	},
	{
		Name:    "gate",
		Argv:    []string{"gate"},
		Summary: "Run quality gates on the current directory",
		Flags: []FlagSpec{
			{Name: "lang", Kind: FlagString, Required: true, Placeholder: "go", Help: "go, typescript, python"},
			{Name: "no-format", Kind: FlagBool, Help: "skip the format gate"},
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
		PosFrom:     func(t storage.Task) string { return t.Branch },
		Flags: []FlagSpec{
			{Name: "worktree-only", Kind: FlagBool, Help: "remove worktree, keep local branch"},
			{Name: "yes", Kind: FlagBool, Default: "true", Help: "skip the confirmation prompt"},
		},
	},
	{
		Name:    "mission run",
		Argv:    []string{"mission", "run"},
		Summary: "Execute a *.mission.yaml file",
		Flags: []FlagSpec{
			{Name: "mission", Kind: FlagString, Required: true, Placeholder: "path/to/x.mission.yaml", Help: "mission file"},
			{Name: "input", Kind: FlagString, Placeholder: "text", Help: "override the mission's input"},
			{Name: "output", Kind: FlagString, Placeholder: "path", Help: "write final output to a file"},
		},
	},
	{
		Name:    "mission audit",
		Argv:    []string{"mission", "audit"},
		Summary: "Query mission run history",
		Flags: []FlagSpec{
			{Name: "session", Kind: FlagString, Placeholder: "session-id", Help: "filter by session"},
			{Name: "decision", Kind: FlagString, Placeholder: "REJECTED", Help: "filter steps by decision"},
			{Name: "status", Kind: FlagString, Placeholder: "running", Help: "running, failed, completed"},
			{Name: "purge", Kind: FlagBool, Help: "delete matching sessions and steps"},
			{Name: "show-output", Kind: FlagBool, Help: "print each agent's output"},
		},
	},
	{
		Name:    "log",
		Argv:    []string{"log"},
		Summary: "Show agent run history",
		Flags: []FlagSpec{
			{Name: "all", Kind: FlagBool, Help: "runs across all projects"},
			{Name: "live", Kind: FlagBool, Help: "tail live agent activity"},
			{Name: "session", Kind: FlagBool, Help: "last session summary"},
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

// CommandByName looks up a command spec by its Name.
func CommandByName(name string) (CommandSpec, bool) {
	for _, spec := range Commands {
		if spec.Name == name {
			return spec, true
		}
	}
	return CommandSpec{}, false
}

// flag looks up one of the command's flags by name.
func (c CommandSpec) flag(name string) (FlagSpec, bool) {
	for _, f := range c.Flags {
		if f.Name == name {
			return f, true
		}
	}
	return FlagSpec{}, false
}

// BuildArgv builds the colony argv for the command named cmd (a
// CommandSpec.Name) from untrusted form input. fields maps flag names, without
// dashes, to values; an absent flag keeps its default. args holds the
// positional argument, if the command takes one.
//
// It rejects unknown commands and flags, any interactive flag whatever its
// value, surplus positionals, and positionals starting with "-", which the
// child would otherwise parse as a flag.
func BuildArgv(cmd string, fields map[string]string, args []string) ([]string, error) {
	spec, ok := CommandByName(cmd)
	if !ok {
		return nil, fmt.Errorf("unknown command %q", cmd)
	}
	for name := range fields {
		f, ok := spec.flag(name)
		if !ok {
			return nil, fmt.Errorf("unknown flag --%s for %q", name, cmd)
		}
		if f.Interactive {
			return nil, fmt.Errorf("--%s is interactive and cannot be used here", name)
		}
	}

	maxArgs := 0
	if spec.Positional != "" {
		maxArgs = 1
	}
	if len(args) > maxArgs {
		return nil, fmt.Errorf("%q takes at most %d positional argument(s), got %d", cmd, maxArgs, len(args))
	}
	positional := ""
	if len(args) == 1 {
		positional = args[0]
	}
	if strings.HasPrefix(strings.TrimSpace(positional), "-") {
		return nil, fmt.Errorf("<%s> must not start with \"-\"", spec.Positional)
	}
	return spec.Assemble(fields, positional)
}

// Assemble builds the command line, omitting flags left at their default. It
// returns an error when a required flag or positional is empty, or a boolean
// field does not parse. Unlike BuildArgv it allows interactive flags and
// ignores unknown fields, so use it only for input the caller itself produced.
func (c CommandSpec) Assemble(fields map[string]string, positional string) ([]string, error) {
	argv := append([]string{}, c.Argv...)
	if c.Positional != "" {
		v := strings.TrimSpace(positional)
		if v == "" && c.PosRequired {
			return nil, errRequiredArg(c.Positional)
		}
		if v != "" {
			argv = append(argv, v)
		}
	}
	for _, f := range c.Flags {
		raw, ok := fields[f.Name]
		if !ok {
			raw = f.Default
		}
		v := strings.TrimSpace(raw)
		switch f.Kind {
		case FlagBool:
			on := false
			if v != "" {
				var err error
				if on, err = strconv.ParseBool(v); err != nil {
					return nil, fmt.Errorf("--%s must be true or false, got %q", f.Name, v)
				}
			}
			// A default-on bool still goes on argv: the form default (e.g.
			// --yes) can differ from cobra's, and the child has no stdin.
			if on {
				argv = append(argv, "--"+f.Name)
			} else if f.Default == "true" {
				argv = append(argv, "--"+f.Name+"=false")
			}
		default:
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
