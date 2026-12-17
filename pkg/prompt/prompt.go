package prompt

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"
)

//go:embed build.md
var buildTmpl string

//go:embed build_continue.md
var buildContinueTmpl string

//go:embed fix.md
var fixTmpl string

//go:embed coordinator.md
var coordinatorTmpl string

//go:embed scout.md
var scoutTmpl string

//go:embed review.md
var reviewTmpl string

//go:embed review_loop.md
var reviewLoopTmpl string

//go:embed review_batch.md
var reviewBatchTmpl string

//go:embed review_synthesize.md
var reviewSynthesizeTmpl string

//go:embed spec_feature.md
var specFeatureTmpl string

//go:embed spec_feature_revise.md
var specFeatureReviseTmpl string

//go:embed spec_split.md
var specSplitTmpl string

//go:embed ask.md
var askTmpl string

// ModulePrompts exposes the module-prompts directory as an embedded filesystem.
//
//go:embed module-prompts
var ModulePrompts embed.FS

// LoadModulePrompt reads a module prompt by role name from the embedded FS.
func LoadModulePrompt(role string) (string, error) {
	data, err := ModulePrompts.ReadFile("module-prompts/" + role + ".md")
	if err != nil {
		return "", fmt.Errorf("no module prompt for role %q", role)
	}
	return string(data), nil
}

// RenderLens renders a specific review lens prompt with the provided diff.
func RenderLens(name, diff string) (string, error) {
	tmplStr, err := LoadModulePrompt("review-" + name)
	if err != nil {
		return "", err
	}
	return render(tmplStr, map[string]any{"Diff": diff})
}

// RenderSynthesize renders the synthesizer prompt with the collected reports.
func RenderSynthesize(reports string) (string, error) {
	tmplStr, err := LoadModulePrompt("review-synthesize")
	if err != nil {
		return "", err
	}
	return render(tmplStr, map[string]any{"Reports": reports})
}

func render(tmpl string, data any) (string, error) {
	t, err := template.New("").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func Build(lang string) (string, error) {
	return render(buildTmpl, map[string]any{"Lang": lang})
}

func BuildContinue(lang string) (string, error) {
	return render(buildContinueTmpl, map[string]any{"Lang": lang})
}

// Fix renders the fixer prompt. checks lists the commands the fixer may run
// to verify its change (see module.CheckList); "" omits the section.
func Fix(gate, errors, checks string) (string, error) {
	return render(fixTmpl, map[string]any{"Gate": gate, "Errors": errors, "Checks": strings.TrimRight(checks, "\n")})
}

func Coordinator(spec string) (string, error) {
	return render(coordinatorTmpl, map[string]any{"Spec": spec})
}

func Scout(spec string) (string, error) {
	return render(scoutTmpl, map[string]any{"Spec": spec})
}

func Review(spec, diff string) (string, error) {
	return render(reviewTmpl, map[string]any{"Spec": spec, "Diff": diff})
}

// ReviewLoop returns the loop's envelope-format review prompt. The spec and diff
// are injected under the prompt's # INPUT marker by the caller, so this returns
// the static template unchanged.
func ReviewLoop() string {
	return reviewLoopTmpl
}

// ReviewBatch returns the prompt for reviewing one batch of an oversized diff.
func ReviewBatch() string {
	return reviewBatchTmpl
}

// ReviewSynthesize returns the prompt that combines all-approved batch verdicts.
func ReviewSynthesize() string {
	return reviewSynthesizeTmpl
}

func SpecFeature(input string) (string, error) {
	t, err := template.New("").Delims("[[", "]]").Parse(specFeatureTmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, map[string]any{"Input": input}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// SpecFeatureRevise builds a prompt that asks the LLM to revise an existing
// TASK.md, incorporating any inline feedback comments left by the human.
func SpecFeatureRevise(existingSpec string) (string, error) {
	t, err := template.New("").Delims("[[", "]]").Parse(specFeatureReviseTmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, map[string]any{"Spec": existingSpec}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// SpecSplit builds a prompt that asks the LLM to split a large spec into a
// plan plus short per-part briefs that reference the spec rather than restate it.
// files is the repo's file list (one path per line, may be empty); the split
// has no file tools, so this is how it names real paths and free numbers.
// conventions is the repo's CLAUDE.md (may be empty), so new code is placed
// where the repo's rules say it goes.
func SpecSplit(spec, files, conventions string) (string, error) {
	t, err := template.New("").Delims("[[", "]]").Parse(specSplitTmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, map[string]any{"Spec": spec, "Files": files, "Conventions": conventions}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// AskTask is what an ask prompt shows of the task the question is about.
type AskTask struct {
	ID, Description, State, Branch, LastFeedback, ReviewFeedback string
	CycleCount                                                   int
}

// AskTurn is an earlier question and its answer in the same conversation.
type AskTurn struct{ Question, Answer string }

// AskInput is the context of a question about the loop. Task is nil for a
// question about the loop log alone; Worktree says the agent runs in the
// task's worktree.
type AskInput struct {
	Question string
	Task     *AskTask
	Base     string
	Diff     string
	AgentLog string
	LoopLog  string
	History  []AskTurn
	Worktree bool
}

// Ask renders the prompt answering a question about the loop's work.
func Ask(in AskInput) (string, error) {
	return render(askTmpl, in)
}
