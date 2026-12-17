package prompt

import (
	"strings"
	"testing"
)

func TestBuildContainsLang(t *testing.T) {
	p, err := Build("go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "go") {
		t.Error("Build prompt should contain the language")
	}
	if !strings.Contains(p, "SPEC.md") {
		t.Error("Build prompt should reference SPEC.md")
	}
}

func TestBuildContinueContainsLang(t *testing.T) {
	p, err := BuildContinue("typescript")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "typescript") {
		t.Error("BuildContinue prompt should contain the language")
	}
	if !strings.Contains(p, "interrupted") {
		t.Error("BuildContinue prompt should mention interruption")
	}
}

func TestSpecSplitPrompt(t *testing.T) {
	spec := "# Agent Task Spec\n\n## 1. Foo\n\nDo something unique-marker-xyz."
	p, err := SpecSplit(spec, "src/Db/Scripts/Script0039_Board.sql", "Ports live in Domain/Ports.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "Repository files") || !strings.Contains(p, "Script0039_Board.sql") {
		t.Error("SpecSplit prompt should embed the repository file list")
	}
	if !strings.Contains(p, "Never write a placeholder") {
		t.Error("SpecSplit prompt should forbid placeholder reservations")
	}
	if !strings.Contains(p, "Repository conventions") || !strings.Contains(p, "Ports live in Domain/Ports.") {
		t.Error("SpecSplit prompt should embed the repository conventions")
	}
	noFiles, err := SpecSplit(spec, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(noFiles, "Repository files") {
		t.Error("SpecSplit prompt should omit the file list section when there are no files")
	}
	if strings.Contains(noFiles, "Repository conventions") {
		t.Error("SpecSplit prompt should omit the conventions section when there is no CLAUDE.md")
	}
	if !strings.Contains(p, "unique-marker-xyz") {
		t.Error("SpecSplit prompt should embed the spec content")
	}
	if !strings.Contains(p, "exactly one owner") {
		t.Error("SpecSplit prompt should state that every file has exactly one owner")
	}
	if !strings.Contains(p, "PART 00: contracts") {
		t.Error("SpecSplit prompt should ask for a contracts part when interfaces are shared")
	}
	if !strings.Contains(p, "## PLAN") {
		t.Error("SpecSplit prompt should ask for a PLAN section")
	}
	if !strings.Contains(p, "only earlier") {
		t.Error("SpecSplit prompt should state that dependencies point only to earlier parts")
	}
}

func TestFixContainsGateAndErrors(t *testing.T) {
	p, err := Fix("Type check", "cannot use string as int", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "Type check") {
		t.Error("Fix prompt should contain gate name")
	}
	if !strings.Contains(p, "cannot use string as int") {
		t.Error("Fix prompt should contain error output")
	}
}

// A fixer that cannot run the failing check edits blind; it must get the
// gate's exact commands and be told setup failures are not code to change.
func TestFixListsChecksTheFixerMayRun(t *testing.T) {
	p, err := Fix("typescript", "Unknown option: 'runInBand'", "  - test: `pnpm run test --runInBand`\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- test: `pnpm run test --runInBand`", "Do NOT run git.", "Do not edit\n  package.json"} {
		if !strings.Contains(p, want) {
			t.Errorf("Fix prompt missing %q", want)
		}
	}
	if strings.Contains(p, "or tests") {
		t.Error("Fix prompt should no longer forbid running tests")
	}
}

// The fixer also receives review rejections and runs headless; it must treat
// missing spec items as in scope and never stall asking for confirmation.
func TestFixHandlesReviewFeedbackNonInteractively(t *testing.T) {
	p, err := Fix("typescript", "Spec item 'Proposal Studio' is unimplemented", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Spec item 'Proposal Studio' is unimplemented", "SPEC.md", "non-interactively", "Never ask"} {
		if !strings.Contains(p, want) {
			t.Errorf("Fix prompt missing %q", want)
		}
	}
	if strings.Contains(p, "Fix ONLY these errors") {
		t.Error("Fix prompt should not restrict the fixer to gate errors only")
	}
}

func TestCoordinatorContainsSpec(t *testing.T) {
	spec := "Add a promotional banner to the homepage"
	p, err := Coordinator(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, spec) {
		t.Error("Coordinator prompt should embed the spec")
	}
	if !strings.Contains(p, "SUBTASK") {
		t.Error("Coordinator prompt should instruct on SUBTASK format")
	}
}

func TestScoutContainsSpec(t *testing.T) {
	spec := "Implement search endpoint returning paginated results"
	p, err := Scout(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, spec) {
		t.Error("Scout prompt should embed the spec")
	}
}

func TestReviewContainsSpecAndDiff(t *testing.T) {
	spec := "Add user profile page"
	diff := "+func Profile() { ... }"
	p, err := Review(spec, diff)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, spec) {
		t.Error("Review prompt should embed the spec")
	}
	if !strings.Contains(p, diff) {
		t.Error("Review prompt should embed the diff")
	}
	if !strings.Contains(p, "APPROVED") {
		t.Error("Review prompt should mention APPROVED")
	}
	if !strings.Contains(p, "REJECTED") {
		t.Error("Review prompt should mention REJECTED")
	}
}

func TestSpecFeatureContainsInput(t *testing.T) {
	input := "users log in with email and password"
	p, err := SpecFeature(input)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, input) {
		t.Error("SpecFeature prompt should embed the requirements input")
	}
	if !strings.Contains(p, "Agent Task Spec") {
		t.Error("SpecFeature prompt should reference Agent Task Spec format")
	}
}

func TestSpecFeatureReviseContainsSpec(t *testing.T) {
	existing := "# Agent Task Spec\n\n## 1. Add login\n\n<!-- change to OAuth -->\n\nSome content."
	p, err := SpecFeatureRevise(existing)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, existing) {
		t.Error("SpecFeatureRevise prompt should embed the existing spec")
	}
	if !strings.Contains(p, "feedback comments") {
		t.Error("SpecFeatureRevise prompt should instruct on incorporating comments")
	}
}

func TestAsk(t *testing.T) {
	t.Run("with a task", func(t *testing.T) {
		p, err := Ask(AskInput{
			Question: "why did the gate fail?",
			Task:     &AskTask{ID: "T-039", Description: "token store", State: "blocked", Branch: "feat/tokens", LastFeedback: "lint: unused var", CycleCount: 3},
			Base:     "main",
			Diff:     "+func Store() {}",
			AgentLog: "builder | wrote store.go",
			LoopLog:  "gate fail lint",
			History:  []AskTurn{{Question: "what is it doing?", Answer: "building the store"}},
			Worktree: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"T-039", "token store", "fix cycle 3", "feat/tokens, based on main", "lint: unused var",
			"against main\n+func Store() {}", "builder | wrote store.go", "gate fail lint",
			"what is it doing?", "building the store", "# Question\nwhy did the gate fail?", "the task's worktree", "cannot edit",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("prompt missing %q:\n%s", want, p)
			}
		}
	})

	t.Run("about the log alone", func(t *testing.T) {
		p, err := Ask(AskInput{Question: "anything stuck?"})
		if err != nil {
			t.Fatal(err)
		}
		for _, absent := range []string{"# Task", "# Changes", "worktree"} {
			if strings.Contains(p, absent) {
				t.Errorf("prompt without a task should not mention %q:\n%s", absent, p)
			}
		}
		if !strings.Contains(p, "(empty)") {
			t.Errorf("an empty loop log should say so:\n%s", p)
		}
	})
}
