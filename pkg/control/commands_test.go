package control

import (
	"testing"
)

// specByName finds a palette command for tests.
func specByName(t *testing.T, name string) (int, CommandSpec) {
	t.Helper()
	for i, spec := range Commands {
		if spec.Name == name {
			return i, spec
		}
	}
	t.Fatalf("palette command %q not found", name)
	return 0, CommandSpec{}
}

func TestPaletteFlagsMatchCobraDefinitions(t *testing.T) {
	// Guards against the palette drifting from pkg/cmd. Each entry is the flag
	// set declared by the corresponding cobra command's init().
	want := map[string][]string{
		"loop":              {"once", "watch", "lang", "max-passes", "max-cycles", "idle", "escalate-to", "model", "retry-blocked", "review", "parallel"},
		"swarm":             {"spec", "lang", "mode", "review-depth", "no-format", "no-pr"},
		"spec-feature":      {"file", "provider", "interactive", "continue", "split", "force"},
		"loop status":       {"state", "json"},
		"loop run":          {"lang"},
		"loop retry-review": {},
		"loop retry-gate":   {},
		"gate":              {"lang", "no-format"},
		"task list":         {},
		"task done":         {"worktree-only", "yes"},
		"mission run":       {"mission", "input", "output"},
		"mission audit":     {"session", "decision", "status", "purge", "show-output"},
		"log":               {"all", "live", "session"},
		"init":              {},
		"install":           {},
	}
	for name, flags := range want {
		_, spec := specByName(t, name)
		if len(spec.Flags) != len(flags) {
			t.Errorf("%s: %d flags declared, want %d", name, len(spec.Flags), len(flags))
			continue
		}
		for i, f := range spec.Flags {
			if f.Name != flags[i] {
				t.Errorf("%s flag %d = %q, want %q", name, i, f.Name, flags[i])
			}
		}
	}
}

// TestPaletteHasTaskAddGroupEntry pins that the palette exposes the group
// workflow next to spec-feature, since it's a separate entry point users
// reach for after `spec-feature --split`.
func TestPaletteHasTaskAddGroupEntry(t *testing.T) {
	specIdx, spec := specByName(t, "task add --group")
	if spec.Argv[0] != "task" || spec.Argv[1] != "add" {
		t.Errorf("expected Argv {task, add}, got %v", spec.Argv)
	}

	specFeatureIdx, _ := specByName(t, "spec-feature")
	if specIdx <= specFeatureIdx {
		t.Errorf("expected task add --group to sit after spec-feature in the picker, got indices %d, %d", specFeatureIdx, specIdx)
	}

	var hasGroup, hasLang bool
	for _, f := range spec.Flags {
		switch f.Name {
		case "group":
			hasGroup = f.Required
		case "lang":
			hasLang = f.Required
		}
	}
	if !hasGroup {
		t.Error("expected a required --group flag")
	}
	if !hasLang {
		t.Error("expected a required --lang flag")
	}
}
