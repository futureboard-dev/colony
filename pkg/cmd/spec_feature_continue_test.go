package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/config"
	"github.com/futureboard-dev/colony/pkg/llm"
	"github.com/spf13/cobra"
)

const continueSpec = "# Spec\n\n## One\nkeep me\n<!-- note: \"keep me\" — say more -->\n\n## Two\nuntouched\n"

// runContinue runs a revision with the model answering reply. onRun, if set,
// runs while the model "works". It returns the error and the spec directory.
func runContinue(t *testing.T, reply string, onRun func(taskFile string)) (string, error) {
	t.Helper()
	dir := t.TempDir()
	taskFile := filepath.Join(dir, "TASK.md")
	if err := os.WriteFile(taskFile, []byte(continueSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := specFeatureLLM
	specFeatureLLM = func(_ *cobra.Command, _ *llm.Executor, _, p string, out io.Writer) error {
		if !strings.Contains(p, "<<<SECTION S03>>>\n## Two") {
			t.Errorf("prompt has no section markers: %q", p)
		}
		if onRun != nil {
			onRun(taskFile)
		}
		_, err := io.WriteString(out, reply)
		return err
	}
	t.Cleanup(func() { specFeatureLLM = orig })
	resetSpecFeatureFlags()
	_, err := captureStdout(t, func() error {
		return runSpecFeatureContinue(&cobra.Command{}, &config.Config{}, dir, "x", taskFile)
	})
	return dir, err
}

func readOr(t *testing.T, path string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func TestSpecFeatureContinueMergesSections(t *testing.T) {
	dir, err := runContinue(t, "<<<REPLACE S02>>>\n## One\nkept, more\n\n<<<END>>>\n<<<DONE>>>\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Spec\n\n## One\nkept, more\n\n## Two\nuntouched\n"
	if got, _ := readOr(t, filepath.Join(dir, "TASK.md")); got != want {
		t.Errorf("TASK.md %q, want %q", got, want)
	}
	if got, _ := readOr(t, filepath.Join(dir, "TASK.prev.md")); got != continueSpec {
		t.Errorf("TASK.prev.md %q, want the original", got)
	}
	if got, _ := readOr(t, filepath.Join(dir, "TASK.hash")); got != specHash([]byte(want)) {
		t.Errorf("TASK.hash %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "TASK.*.md")); len(left) != 1 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestSpecFeatureContinueFailuresChangeNothing(t *testing.T) {
	cases := map[string]string{
		"no DONE":         "<<<REPLACE S02>>>\n## One\n<<<END>>>\n",
		"unknown id":      "<<<REPLACE S09>>>\nx\n<<<END>>>\n<<<DONE>>>\n",
		"no operations":   "nothing\n<<<DONE>>>\n",
		"note not solved": "<<<REPLACE S03>>>\n## Two\nnew\n<<<END>>>\n<<<DONE>>>\n",
		"note kept":       "<<<REPLACE S02>>>\n## One\n<!-- note: \"a\" — b -->\n<<<END>>>\n<<<DONE>>>\n",
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			dir, err := runContinue(t, reply, nil)
			if err == nil {
				t.Fatal("want an error")
			}
			if got, _ := readOr(t, filepath.Join(dir, "TASK.md")); got != continueSpec {
				t.Errorf("TASK.md changed: %q", got)
			}
			if _, ok := readOr(t, filepath.Join(dir, "TASK.prev.md")); ok {
				t.Error("TASK.prev.md written")
			}
		})
	}
}

func TestSpecFeatureContinueEditDuringModel(t *testing.T) {
	edited := continueSpec + "more\n"
	dir, err := runContinue(t, "<<<REPLACE S02>>>\n## One\nx\n<<<END>>>\n<<<DONE>>>\n", func(taskFile string) {
		if err := os.WriteFile(taskFile, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "changed while") {
		t.Fatalf("error %v", err)
	}
	if got, _ := readOr(t, filepath.Join(dir, "TASK.md")); got != edited {
		t.Errorf("the edit was lost: %q", got)
	}
	if _, ok := readOr(t, filepath.Join(dir, "TASK.prev.md")); ok {
		t.Error("TASK.prev.md written")
	}
}

func TestSpecFeatureContinueKeepsOldPrevOnFailure(t *testing.T) {
	dir := t.TempDir()
	taskFile := filepath.Join(dir, "TASK.md")
	prev := filepath.Join(dir, "TASK.prev.md")
	for f, c := range map[string]string{taskFile: continueSpec, prev: "older\n"} {
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A missing directory makes writing the temp files fail.
	if err := writeRevision(filepath.Join(dir, "sub", "TASK.md"), []byte("a"), []byte("b")); err == nil {
		t.Fatal("want an error for a missing directory")
	}
	if got, _ := readOr(t, prev); got != "older\n" {
		t.Errorf("TASK.prev.md %q", got)
	}
}

func TestSpecFeatureContinueRejectsMarkerInSpec(t *testing.T) {
	dir := t.TempDir()
	taskFile := filepath.Join(dir, "TASK.md")
	body := "# A\n<<<END>>>\n"
	if err := os.WriteFile(taskFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	called := false
	orig := specFeatureLLM
	specFeatureLLM = func(*cobra.Command, *llm.Executor, string, string, io.Writer) error { called = true; return nil }
	t.Cleanup(func() { specFeatureLLM = orig })
	_, err := captureStdout(t, func() error {
		return runSpecFeatureContinue(&cobra.Command{}, &config.Config{}, dir, "x", taskFile)
	})
	if err == nil || called {
		t.Fatalf("error %v, model called %v", err, called)
	}
}
