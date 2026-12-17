package control

import (
	"reflect"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/storage"
)

func TestBuildArgv(t *testing.T) {
	type fields = map[string]string
	cases := []struct {
		name   string
		cmd    string
		fields fields
		args   []string
		want   []string
	}{
		{"loop defaults", "loop", nil, nil, []string{"loop"}},
		{"loop flags", "loop", fields{"parallel": "3", "review": "true", "max-cycles": "3", "once": "false"}, nil,
			[]string{"loop", "--review", "--parallel", "3"}},
		{"craft", "craft", fields{"spec": "a b/TASK.md", "lang": "go", "headless": "true", "provider": "deepseek"}, nil,
			[]string{"craft", "--spec", "a b/TASK.md", "--lang", "go", "--headless"}},
		{"swarm", "swarm", fields{"spec": "TASK.md", "lang": "go", "mode": "full"}, nil,
			[]string{"swarm", "--spec", "TASK.md", "--lang", "go", "--mode", "full"}},
		{"spec-feature", "spec-feature", fields{"file": "req.md"}, []string{"payments"},
			[]string{"spec-feature", "payments", "--file", "req.md"}},
		{"spec-feature continue", "spec-feature", fields{"continue": "true"}, []string{"payments"},
			[]string{"spec-feature", "payments", "--continue"}},
		{"spec-feature split", "spec-feature", fields{"split": "true", "force": "true"}, []string{"payments"},
			[]string{"spec-feature", "payments", "--split", "--force"}},
		{"task add --group", "task add --group", fields{"group": ".colony/specs/payments", "lang": "go"}, nil,
			[]string{"task", "add", "--group", ".colony/specs/payments", "--lang", "go"}},
		{"loop status", "loop status", fields{"state": "open", "json": "true"}, nil,
			[]string{"loop", "status", "--state", "open", "--json"}},
		{"loop run", "loop run", fields{"lang": "go"}, []string{"t-1"}, []string{"loop", "run", "t-1", "--lang", "go"}},
		{"loop retry-review", "loop retry-review", nil, []string{"t-1"}, []string{"loop", "retry-review", "t-1"}},
		{"loop retry-gate", "loop retry-gate", nil, []string{"t-1"}, []string{"loop", "retry-gate", "t-1"}},
		{"loop schedule start", "loop schedule start", fields{"every": "5m"}, nil,
			[]string{"loop", "schedule", "start", "--every", "5m"}},
		{"loop schedule stop", "loop schedule stop", nil, nil, []string{"loop", "schedule", "stop"}},
		{"loop clear keeps default-on yes", "loop clear", fields{"state": "done"}, nil,
			[]string{"loop", "clear", "--state", "done", "--yes"}},
		{"loop clear turns yes off", "loop clear", fields{"all": "true", "yes": "false"}, nil,
			[]string{"loop", "clear", "--all", "--yes=false"}},
		{"gate", "gate", fields{"lang": "go", "no-format": "true"}, nil, []string{"gate", "--lang", "go", "--no-format"}},
		{"task list", "task list", nil, nil, []string{"task", "list"}},
		{"task done", "task done", fields{"worktree-only": "true"}, []string{"colony/t-1"},
			[]string{"task", "done", "colony/t-1", "--worktree-only", "--yes"}},
		{"mission run keeps shell characters in one arg", "mission run",
			fields{"mission": "x.mission.yaml", "input": "a; b && $(c)"}, nil,
			[]string{"mission", "run", "--mission", "x.mission.yaml", "--input", "a; b && $(c)"}},
		{"mission audit", "mission audit", fields{"status": "failed", "show-output": "true"}, nil,
			[]string{"mission", "audit", "--status", "failed", "--show-output"}},
		{"log", "log", fields{"all": "true"}, nil, []string{"log", "--all"}},
		{"init", "init", nil, nil, []string{"init"}},
		{"install", "install", nil, nil, []string{"install"}},
		{"values are trimmed", "loop run", fields{"lang": " go "}, []string{" t-1 "},
			[]string{"loop", "run", "t-1", "--lang", "go"}},
	}

	covered := map[string]bool{}
	for _, tc := range cases {
		covered[tc.cmd] = true
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildArgv(tc.cmd, tc.fields, tc.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("argv = %q, want %q", got, tc.want)
			}
		})
	}
	for _, spec := range Commands {
		if !covered[spec.Name] {
			t.Errorf("no BuildArgv case for command %q", spec.Name)
		}
	}
}

func TestBuildArgvRejects(t *testing.T) {
	type fields = map[string]string
	cases := []struct {
		name    string
		cmd     string
		fields  fields
		args    []string
		wantErr string
	}{
		{"unknown command", "nope", nil, nil, "unknown command"},
		{"unknown flag", "loop", fields{"bogus": "1"}, nil, "unknown flag --bogus"},
		{"flag of another command", "swarm", fields{"lang": "go", "headless": "true"}, nil, "unknown flag --headless"},
		{"interactive craft", "craft", fields{"lang": "go", "interactive": "true"}, nil, "is interactive"},
		{"interactive spec-feature", "spec-feature", fields{"interactive": "true"}, []string{"x"}, "is interactive"},
		{"interactive even when false", "craft", fields{"lang": "go", "interactive": "false"}, nil, "is interactive"},
		{"flag smuggled as positional", "spec-feature", nil, []string{"--interactive"}, "must not start with"},
		{"padded flag smuggled as positional", "spec-feature", nil, []string{" --interactive"}, "must not start with"},
		{"extra positional", "spec-feature", nil, []string{"x", "--interactive"}, "at most 1"},
		{"positional not accepted", "loop", nil, []string{"status"}, "at most 0"},
		{"missing required flag", "craft", nil, nil, "--lang is required"},
		{"blank required flag", "swarm", fields{"lang": "  "}, nil, "--lang is required"},
		{"missing required positional", "loop run", nil, nil, "<task-id> is required"},
		{"malformed boolean", "loop", fields{"once": "maybe"}, nil, "must be true or false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv, err := BuildArgv(tc.cmd, tc.fields, tc.args)
			if err == nil {
				t.Fatalf("expected an error, got argv %q", argv)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestInteractiveFlagsAreMarked(t *testing.T) {
	for _, spec := range Commands {
		for _, f := range spec.Flags {
			if want := f.Name == "interactive"; f.Interactive != want {
				t.Errorf("%s --%s: Interactive = %v, want %v", spec.Name, f.Name, f.Interactive, want)
			}
		}
	}
}

func TestAssembleAllowsInteractive(t *testing.T) {
	_, spec := specByName(t, "craft")
	argv, err := spec.Assemble(map[string]string{"lang": "go", "interactive": "true"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(argv, " "); got != "craft --lang go --interactive" {
		t.Errorf("argv = %q", got)
	}
	if !reflect.DeepEqual(spec.Argv, []string{"craft"}) {
		t.Errorf("Assemble mutated the spec's Argv: %q", spec.Argv)
	}
}

func TestCommandByName(t *testing.T) {
	if spec, ok := CommandByName("loop schedule start"); !ok || spec.Name != "loop schedule start" {
		t.Errorf("lookup = %q, %v", spec.Name, ok)
	}
	if _, ok := CommandByName("nope"); ok {
		t.Error("unknown command should not be found")
	}
}

func TestPosFromSeedsPositional(t *testing.T) {
	task := storage.Task{ID: "t-1", Branch: "colony/t-1"}
	for name, want := range map[string]string{"loop run": "t-1", "task done": "colony/t-1"} {
		_, spec := specByName(t, name)
		if got := spec.PosFrom(task); got != want {
			t.Errorf("%s: PosFrom = %q, want %q", name, got, want)
		}
	}
}
