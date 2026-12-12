package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Files of a spec directory.
const (
	specFile     = "TASK.md"
	prevSpecFile = "TASK.prev.md"
	planFile     = "PLAN.md"
	partsPattern = "parts/*.md"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	// notePattern matches the lines addNote writes.
	notePattern = regexp.MustCompile(`^<!-- note: ".*" — .* -->\r?$`)
)

// specSummaryJSON is one entry of GET /api/specs.
type specSummaryJSON struct {
	Slug      string    `json:"slug"`
	HasTask   bool      `json:"has_task"`
	HasPlan   bool      `json:"has_plan"`
	Parts     int       `json:"parts"`
	UpdatedAt time.Time `json:"updated_at"`
}

// specJSON is the body of GET /api/specs/{slug}. A file that does not exist is
// null.
type specJSON struct {
	Slug  string     `json:"slug"`
	Task  *string    `json:"task"`
	Prev  *string    `json:"prev"`
	Plan  *string    `json:"plan"`
	Parts []partJSON `json:"parts"`
}

// partJSON is the front matter of one part file. Error is set, and ID is the
// file's name, if it could not be read.
type partJSON struct {
	ID        string   `json:"id"`
	DependsOn []string `json:"depends_on"`
	Owns      []string `json:"owns"`
	Error     string   `json:"error"`
}

// specsDir is the directory holding one directory per spec.
func (a *actions) specsDir() string {
	return filepath.Join(a.opts.ColonyDir, "specs")
}

// validSlug rejects anything that is not a plain spec directory name.
func validSlug(slug string) error {
	if !slugPattern.MatchString(slug) {
		return failf(http.StatusBadRequest, "invalid spec name %q", slug)
	}
	return nil
}

// openSpec opens a spec's directory. The returned root refuses to follow
// symlinks out of it.
func (a *actions) openSpec(slug string) (*os.Root, error) {
	if err := validSlug(slug); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Join(a.specsDir(), slug))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, failf(http.StatusNotFound, "spec not found")
	}
	if err != nil {
		return nil, fmt.Errorf("open spec: %w", err)
	}
	return root, nil
}

// confineSpecPath checks that a path from a request, absolute or relative to
// the project root, names something that exists inside one spec's directory. It
// returns the path relative to the project root.
func (a *actions) confineSpecPath(p string) (string, error) {
	outside := failf(http.StatusBadRequest, "path %q is not inside .colony/specs/<name>/", p)
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(a.opts.Root, abs)
	}
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(a.specsDir(), abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", outside
	}
	slug, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	if validSlug(slug) != nil {
		return "", outside
	}

	// Compare again with symlinks resolved.
	specDir, err := filepath.EvalSymlinks(filepath.Join(a.specsDir(), slug))
	if err != nil {
		return "", failf(http.StatusBadRequest, "path %q does not exist", p)
	}
	target, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", failf(http.StatusBadRequest, "path %q does not exist", p)
	}
	if inside, err := filepath.Rel(specDir, target); err != nil || !filepath.IsLocal(inside) {
		return "", outside
	}

	fromRoot, err := filepath.Rel(a.opts.Root, abs)
	if err != nil {
		return "", fmt.Errorf("locate spec path: %w", err)
	}
	return fromRoot, nil
}

// listSpecs lists the spec directories by name.
func (a *actions) listSpecs(_ *http.Request) (any, error) {
	entries, err := os.ReadDir(a.specsDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("list specs: %w", err)
	}
	specs := []specSummaryJSON{}
	for _, e := range entries {
		if !e.IsDir() || validSlug(e.Name()) != nil {
			continue
		}
		summary, err := a.summarizeSpec(e.Name())
		if err != nil {
			return nil, err
		}
		specs = append(specs, summary)
	}
	return map[string][]specSummaryJSON{"specs": specs}, nil
}

// summarizeSpec describes a spec without reading its files. UpdatedAt is the
// latest change to the directory, TASK.md or PLAN.md.
func (a *actions) summarizeSpec(slug string) (specSummaryJSON, error) {
	root, err := a.openSpec(slug)
	if err != nil {
		return specSummaryJSON{}, err
	}
	defer func() { _ = root.Close() }()
	summary := specSummaryJSON{Slug: slug}
	stat := func(name string) bool {
		info, err := root.Stat(name)
		if err != nil {
			return false
		}
		if info.ModTime().After(summary.UpdatedAt) {
			summary.UpdatedAt = info.ModTime()
		}
		return true
	}
	stat(".")
	summary.HasTask = stat(specFile)
	summary.HasPlan = stat(planFile)
	parts, err := fs.Glob(root.FS(), partsPattern)
	if err != nil {
		return specSummaryJSON{}, fmt.Errorf("list parts: %w", err)
	}
	summary.Parts = len(parts)
	return summary, nil
}

// getSpec returns a spec's documents and the dependency data of its parts.
func (a *actions) getSpec(r *http.Request) (any, error) {
	slug := r.PathValue("slug")
	root, err := a.openSpec(slug)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	body := specJSON{Slug: slug, Parts: []partJSON{}}
	for name, dst := range map[string]**string{specFile: &body.Task, prevSpecFile: &body.Prev, planFile: &body.Plan} {
		data, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read spec: %w", err)
		}
		text := string(data)
		*dst = &text
	}
	names, err := fs.Glob(root.FS(), partsPattern)
	if err != nil {
		return nil, fmt.Errorf("list parts: %w", err)
	}
	for _, name := range names {
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read part: %w", err)
		}
		part, err := parsePart(string(data))
		if err != nil {
			// One hand-edited file must not hide the rest of the spec.
			part = partJSON{ID: strings.TrimSuffix(path.Base(name), ".md"), DependsOn: []string{}, Owns: []string{}, Error: err.Error()}
		}
		body.Parts = append(body.Parts, part)
	}
	return body, nil
}

// parsePart reads the YAML front matter `spec-feature --split` writes.
func parsePart(content string) (partJSON, error) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	rest, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		return partJSON{}, errors.New("missing front matter")
	}
	header, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return partJSON{}, errors.New("unterminated front matter")
	}
	var fm struct {
		ID        string   `yaml:"id"`
		DependsOn []string `yaml:"depends_on"`
		Owns      []string `yaml:"owns"`
	}
	if err := yaml.Unmarshal([]byte(header), &fm); err != nil {
		return partJSON{}, fmt.Errorf("invalid front matter: %w", err)
	}
	if fm.ID == "" {
		return partJSON{}, errors.New("front matter has no id")
	}
	return partJSON{
		ID:        fm.ID,
		DependsOn: append([]string{}, fm.DependsOn...),
		Owns:      append([]string{}, fm.Owns...),
	}, nil
}

// noteRequest annotates one line. Line counts from 1 in TASK.md as stored,
// including earlier notes.
type noteRequest struct {
	Line    int    `json:"line"`
	Quote   string `json:"quote"`
	Comment string `json:"comment"`
}

// addNote inserts a reviewer's note after a line of TASK.md, in the form the
// revise prompt reads.
func (a *actions) addNote(r *http.Request) (any, error) {
	var req noteRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	note, err := formatNote(req.Quote, req.Comment)
	if err != nil {
		return nil, err
	}
	return a.editSpec(r.PathValue("slug"), func(lines []string) ([]string, error) {
		if req.Line < 1 || req.Line > lineCount(lines) {
			return nil, failf(http.StatusBadRequest, "line %d is not in %s", req.Line, specFile)
		}
		return slices.Insert(lines, req.Line, note), nil
	})
}

// deleteNote removes the note on the given line of TASK.md.
func (a *actions) deleteNote(r *http.Request) (any, error) {
	line, err := strconv.Atoi(r.PathValue("line"))
	if err != nil {
		return nil, failf(http.StatusBadRequest, "invalid line %q", r.PathValue("line"))
	}
	return a.editSpec(r.PathValue("slug"), func(lines []string) ([]string, error) {
		if line < 1 || line > len(lines) || !notePattern.MatchString(lines[line-1]) {
			return nil, failf(http.StatusNotFound, "no note on line %d", line)
		}
		return slices.Delete(lines, line-1, line), nil
	})
}

// formatNote builds the note comment as a single line. "-->" in the text would
// end the comment early, so it is escaped.
func formatNote(quote, comment string) (string, error) {
	clean := func(s string) string {
		return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "-->", "--&gt;")
	}
	quote, comment = clean(quote), clean(comment)
	if quote == "" || comment == "" {
		return "", failf(http.StatusBadRequest, "quote and comment are required")
	}
	return fmt.Sprintf(`<!-- note: "%s" — %s -->`, quote, comment), nil
}

// lineCount counts lines split on "\n", without the empty string that follows
// a final line break.
func lineCount(lines []string) int {
	if lines[len(lines)-1] == "" {
		return len(lines) - 1
	}
	return len(lines)
}

// editSpec rewrites TASK.md through edit and returns the new text. It refuses
// while a job is rewriting the file, since one of the changes would be lost.
func (a *actions) editSpec(slug string, edit func(lines []string) ([]string, error)) (any, error) {
	root, err := a.openSpec(slug)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if a.specBusy(slug) {
		return nil, failf(http.StatusConflict, "a job is running on spec %q", slug)
	}
	a.specMu.Lock()
	defer a.specMu.Unlock()
	data, err := readTask(root)
	if err != nil {
		return nil, err
	}
	lines, err := edit(strings.Split(string(data), "\n"))
	if err != nil {
		return nil, err
	}
	text := strings.Join(lines, "\n")
	if err := root.WriteFile(specFile, []byte(text), 0o644); err != nil {
		return nil, fmt.Errorf("write spec: %w", err)
	}
	return map[string]string{"task": text}, nil
}

// readTask reads TASK.md, or fails with 404.
func readTask(root *os.Root) ([]byte, error) {
	data, err := root.ReadFile(specFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, failf(http.StatusNotFound, "spec has no %s", specFile)
	}
	if err != nil {
		return nil, fmt.Errorf("read spec: %w", err)
	}
	return data, nil
}

// keepPreviousSpec copies TASK.md to TASK.prev.md before a revision, so the
// two can be compared afterwards.
func (a *actions) keepPreviousSpec(slug string) error {
	root, err := a.openSpec(slug)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	a.specMu.Lock()
	defer a.specMu.Unlock()
	data, err := readTask(root)
	if err != nil {
		return err
	}
	if err := root.WriteFile(prevSpecFile, data, 0o644); err != nil {
		return fmt.Errorf("keep previous spec: %w", err)
	}
	return nil
}
