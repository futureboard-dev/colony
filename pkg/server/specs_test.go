package server

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/futureboard-dev/colony/pkg/spec"
)

// writeFile writes a file, creating its directory.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}

// readFile returns a file's content.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func TestListSpecs(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	var got map[string][]specSummaryJSON

	ts.getJSON(t, client, "/api/specs", http.StatusOK, &got)
	if got["specs"] == nil || len(got["specs"]) != 0 {
		t.Errorf("without a specs directory: %+v", got)
	}

	specs := filepath.Join(ts.colonyDir, "specs")
	writeFile(t, filepath.Join(specs, "pay", specFile), "x")
	writeFile(t, filepath.Join(specs, "pay", planFile), "x")
	writeFile(t, filepath.Join(specs, "pay", "parts", "01-a.md"), "x")
	writeFile(t, filepath.Join(specs, "Not A Slug", specFile), "x")
	writeFile(t, filepath.Join(specs, "file.md"), "x")
	must(t, os.Mkdir(filepath.Join(specs, "empty"), 0o755))
	ts.getJSON(t, client, "/api/specs", http.StatusOK, &got)
	list := got["specs"]
	if len(list) != 2 || list[0].Slug != "empty" || list[1].Slug != "pay" {
		t.Fatalf("got %+v", list)
	}
	if list[0].HasTask || list[0].HasPlan || list[0].Parts != 0 {
		t.Errorf("empty spec %+v", list[0])
	}
	if !list[1].HasTask || !list[1].HasPlan || list[1].Parts != 1 || list[1].UpdatedAt.IsZero() {
		t.Errorf("pay spec %+v", list[1])
	}
}

func TestGetSpec(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	dir := filepath.Join(ts.colonyDir, "specs", "pay")
	writeFile(t, filepath.Join(dir, specFile), "# Pay\n")

	t.Run("missing files are null", func(t *testing.T) {
		var got specJSON
		ts.getJSON(t, client, "/api/specs/pay", http.StatusOK, &got)
		if got.Task == nil || *got.Task != "# Pay\n" || got.Prev != nil || got.Plan != nil || got.Parts == nil {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("all files", func(t *testing.T) {
		writeFile(t, filepath.Join(dir, prevSpecFile), "# Old\n")
		writeFile(t, filepath.Join(dir, planFile), "# Plan\n")
		writeFile(t, filepath.Join(dir, "parts", "01-a.md"), "---\nid: 01-a\ndepends_on: []\nowns:\n  - pkg/{a,b}/**\n---\nbody\n")
		writeFile(t, filepath.Join(dir, "parts", "02-b.md"), "broken")
		var got specJSON
		ts.getJSON(t, client, "/api/specs/pay", http.StatusOK, &got)
		if got.Prev == nil || *got.Prev != "# Old\n" || got.Plan == nil || *got.Plan != "# Plan\n" {
			t.Errorf("got %+v", got)
		}
		want := []partJSON{
			{ID: "01-a", DependsOn: []string{}, Owns: []string{"pkg/{a,b}/**"}},
			{ID: "02-b", DependsOn: []string{}, Owns: []string{}, Error: "missing front matter"},
		}
		if !reflect.DeepEqual(got.Parts, want) {
			t.Errorf("parts %+v, want %+v", got.Parts, want)
		}
	})
	t.Run("unknown spec", func(t *testing.T) {
		ts.call(t, client, "GET", "/api/specs/nope", nil, http.StatusNotFound, nil)
	})
	t.Run("a symlink out of the directory is not followed", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "secret")
		writeFile(t, outside, "secret")
		linked := filepath.Join(ts.colonyDir, "specs", "linked")
		must(t, os.Mkdir(linked, 0o755))
		must(t, os.Symlink(outside, filepath.Join(linked, specFile)))
		ts.call(t, client, "GET", "/api/specs/linked", nil, http.StatusInternalServerError, nil)
	})
}

func TestSpecSlugRejected(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	for _, slug := range []string{"..%2F..", "..%2Fpay", "Pay", "-pay", "a.b", "pay%0A", strings.Repeat("a", 65)} {
		t.Run(slug, func(t *testing.T) {
			ts.call(t, client, "GET", "/api/specs/"+slug, nil, http.StatusBadRequest, nil)
			ts.call(t, client, "DELETE", "/api/specs/"+slug+"/notes/1", nil, http.StatusBadRequest, nil)
			ts.call(t, client, "POST", "/api/specs/"+slug+"/notes",
				noteRequest{Line: 1, Quote: "a", Comment: "b"}, http.StatusBadRequest, nil)
		})
	}
}

func TestParsePart(t *testing.T) {
	for _, tc := range []struct {
		name, content, wantErr string
		want                   partJSON
	}{
		{name: "full", content: "---\nid: 02-b\ndepends_on: [01-a]\nowns: [x.go]\nsource: ../TASK.md\n---\nbody\n",
			want: partJSON{ID: "02-b", DependsOn: []string{"01-a"}, Owns: []string{"x.go"}}},
		{name: "windows line endings", content: "---\r\nid: 02-b\r\n---\r\nbody\r\n",
			want: partJSON{ID: "02-b", DependsOn: []string{}, Owns: []string{}}},
		{name: "none", content: "body", wantErr: "missing front matter"},
		{name: "unterminated", content: "---\nid: x\n", wantErr: "unterminated"},
		{name: "bad yaml", content: "---\nid: [\n---\n", wantErr: "invalid front matter"},
		{name: "no id", content: "---\nowns: [a]\n---\n", wantErr: "no id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parsePart(tc.content)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %v, want %q", err, tc.wantErr)
				}
				return
			}
			must(t, err)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestNotes(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	task := filepath.Join(ts.colonyDir, "specs", "pay", specFile)
	const original = "# Pay\n\nuse stripe\nlast\n"
	writeFile(t, task, original)
	const notes = "/api/specs/pay/notes"

	t.Run("inserted after the line, then deleted", func(t *testing.T) {
		var got map[string]string
		ts.call(t, client, "POST", notes, noteRequest{Line: 3, Quote: "stripe", Comment: "or adyen?"}, http.StatusOK, &got)
		want := "# Pay\n\nuse stripe\n<!-- note: \"stripe\" — or adyen? -->\nlast\n"
		if stored := readFile(t, task); stored != want || got["task"] != want {
			t.Errorf("stored %q, returned %q, want %q", stored, got["task"], want)
		}
		for _, line := range []string{"3", "0", "99"} {
			ts.call(t, client, "DELETE", notes+"/"+line, nil, http.StatusNotFound, nil)
		}
		ts.call(t, client, "DELETE", notes+"/x", nil, http.StatusBadRequest, nil)
		ts.call(t, client, "DELETE", notes+"/4", nil, http.StatusOK, nil)
		if stored := readFile(t, task); stored != original {
			t.Errorf("after delete %q", stored)
		}
	})
	t.Run("after the last line", func(t *testing.T) {
		ts.call(t, client, "POST", notes, noteRequest{Line: 4, Quote: "last", Comment: "c"}, http.StatusOK, nil)
		if stored, want := readFile(t, task), original+"<!-- note: \"last\" — c -->\n"; stored != want {
			t.Errorf("stored %q, want %q", stored, want)
		}
		writeFile(t, task, original)
	})
	for name, req := range map[string]noteRequest{
		"line zero":          {Line: 0, Quote: "q", Comment: "c"},
		"line after the end": {Line: 5, Quote: "q", Comment: "c"},
		"no quote":           {Line: 1, Comment: "c"},
		"blank comment":      {Line: 1, Quote: "q", Comment: " \n"},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			ts.call(t, client, "POST", notes, req, http.StatusBadRequest, nil)
			if stored := readFile(t, task); stored != original {
				t.Errorf("spec changed to %q", stored)
			}
		})
	}
	t.Run("spec without TASK.md", func(t *testing.T) {
		must(t, os.Mkdir(filepath.Join(ts.colonyDir, "specs", "empty"), 0o755))
		ts.call(t, client, "POST", "/api/specs/empty/notes", noteRequest{Line: 1, Quote: "q", Comment: "c"}, http.StatusNotFound, nil)
	})
}

func TestFormatNoteStaysOneComment(t *testing.T) {
	got, err := spec.FormatNote("A --> B\nC", "why\r\nnot --> D?")
	must(t, err)
	if want := `<!-- note: "A --&gt; B C" — why not --&gt; D? -->`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !spec.IsNoteLine(got) {
		t.Error("the note would not be recognised for deletion")
	}
}
