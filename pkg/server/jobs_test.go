package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/storage"
)

// startSpecServer starts a server whose project has the spec "pay".
func startSpecServer(t *testing.T) (*testServer, *http.Client) {
	t.Helper()
	ts := startServer(t, nil)
	writeFile(t, filepath.Join(ts.colonyDir, "specs", "pay", specFile), "# Pay\n")
	return ts, ts.login(t)
}

// waitJob polls a job until it has finished.
func (ts *testServer) waitJob(t *testing.T, client *http.Client, id string) jobJSON {
	t.Helper()
	var got jobJSON
	eventually(t, "the job to finish", func() bool {
		ts.getJSON(t, client, "/api/jobs/"+id, http.StatusOK, &got)
		return !got.Running
	})
	return got
}

// childArgv returns the argv the stub printed.
func childArgv(t *testing.T, lines []string) []string {
	t.Helper()
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "argv "); ok {
			var argv []string
			must(t, json.Unmarshal([]byte(rest), &argv))
			return argv
		}
	}
	t.Fatalf("no argv in %q", lines)
	return nil
}

func TestJobArgv(t *testing.T) {
	ts, client := startSpecServer(t)
	type fields = map[string]string
	spec := ".colony/specs/pay/TASK.md"
	for _, tc := range []struct {
		name string
		req  jobRequest
		want []string
	}{
		{"split", jobRequest{Cmd: "spec-feature", Fields: fields{"split": "true"}, Args: []string{"pay"}},
			[]string{"spec-feature", "pay", "--split"}},
		{"split force", jobRequest{Cmd: "spec-feature", Fields: fields{"split": "true", "force": "true"}, Args: []string{"pay"}},
			[]string{"spec-feature", "pay", "--split", "--force"}},
		{"split a file of the spec", jobRequest{Cmd: "spec-feature", Fields: fields{"split": "true", "file": spec}, Args: []string{"pay"}},
			[]string{"spec-feature", "pay", "--file", spec, "--split"}},
		{"continue", jobRequest{Cmd: "spec-feature", Fields: fields{"continue": "true"}, Args: []string{"pay"}},
			[]string{"spec-feature", "pay", "--continue"}},
		{"craft is always headless", jobRequest{Cmd: "craft", Fields: fields{"spec": spec, "lang": "go", "headless": "false"}},
			[]string{"craft", "--spec", spec, "--lang", "go", "--headless"}},
		{"swarm", jobRequest{Cmd: "swarm", Fields: fields{"spec": filepath.Join(ts.opts.Root, spec), "lang": "go", "mode": "full"}},
			[]string{"swarm", "--spec", spec, "--lang", "go", "--mode", "full"}},
		{"task add --group", jobRequest{Cmd: "task add --group", Fields: fields{"group": ".colony/specs/pay", "lang": "go"}},
			[]string{"task", "add", "--group", ".colony/specs/pay", "--lang", "go"}},
		{"shell characters stay in one argument", jobRequest{Cmd: "swarm", Fields: fields{"spec": spec, "lang": "go; echo $(id)"}},
			[]string{"swarm", "--spec", spec, "--lang", "go; echo $(id)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var started jobJSON
			ts.call(t, client, "POST", "/api/jobs", tc.req, http.StatusOK, &started)
			done := ts.waitJob(t, client, started.ID)
			if got := childArgv(t, done.Lines); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("child argv %q, want %q", got, tc.want)
			}
			if !reflect.DeepEqual(started.Argv, tc.want) {
				t.Errorf("reported argv %q, want %q", started.Argv, tc.want)
			}
		})
	}
}

func TestJobRejects(t *testing.T) {
	ts, client := startSpecServer(t)
	outside := filepath.Join(t.TempDir(), "secret.md")
	writeFile(t, outside, "secret")
	must(t, os.Symlink(outside, filepath.Join(ts.colonyDir, "specs", "pay", "link.md")))
	type fields = map[string]string
	upload := []uploadJSON{{Name: "req.md", Content: "x"}}
	pay := []string{"pay"}

	for name, req := range map[string]jobRequest{
		"unknown command":          {Cmd: "rm"},
		"command not offered":      {Cmd: "loop clear", Fields: fields{"all": "true"}},
		"interactive spec-feature": {Cmd: "spec-feature", Fields: fields{"interactive": "true"}, Args: pay},
		"interactive craft":        {Cmd: "craft", Fields: fields{"spec": ".colony/specs/pay/TASK.md", "lang": "go", "interactive": "true"}},
		"unknown flag":             {Cmd: "spec-feature", Fields: fields{"bogus": "1"}, Args: pay},
		"flag as argument":         {Cmd: "spec-feature", Args: []string{"--interactive"}},
		"extra argument":           {Cmd: "spec-feature", Args: []string{"pay", "--interactive"}},
		"missing argument":         {Cmd: "spec-feature"},
		"slug traversal":           {Cmd: "spec-feature", Args: []string{"../pay"}},
		"slug the CLI would alter": {Cmd: "spec-feature", Args: []string{"pay--now"}},
		"craft without spec":       {Cmd: "craft", Fields: fields{"lang": "go"}},
		"craft without lang":       {Cmd: "craft", Fields: fields{"spec": ".colony/specs/pay/TASK.md"}},
		"craft outside specs":      {Cmd: "craft", Fields: fields{"spec": "README.md", "lang": "go"}},
		"craft resume elsewhere":   {Cmd: "craft", Fields: fields{"spec": ".colony/specs/pay/TASK.md", "lang": "go", "resume": "/tmp"}},
		"swarm traversal":          {Cmd: "swarm", Fields: fields{"spec": ".colony/specs/pay/../../missions.db", "lang": "go"}},
		"swarm symlink":            {Cmd: "swarm", Fields: fields{"spec": ".colony/specs/pay/link.md", "lang": "go"}},
		"swarm missing file":       {Cmd: "swarm", Fields: fields{"spec": ".colony/specs/pay/none.md", "lang": "go"}},
		"group traversal":          {Cmd: "task add --group", Fields: fields{"group": ".colony/specs/..", "lang": "go"}},
		"second file outside":      {Cmd: "spec-feature", Fields: fields{"file": ".colony/specs/pay/TASK.md," + outside}, Args: pay},
		"quoted file list":         {Cmd: "spec-feature", Fields: fields{"file": `"` + outside + `"`}, Args: pay},
		"upload traversal":         {Cmd: "spec-feature", Args: pay, Files: []uploadJSON{{Name: "../x.md"}}},
		"hidden upload":            {Cmd: "spec-feature", Args: pay, Files: []uploadJSON{{Name: ".env"}}},
		"upload with comma":        {Cmd: "spec-feature", Args: pay, Files: []uploadJSON{{Name: "a,b.md"}}},
		"duplicate upload":         {Cmd: "spec-feature", Args: pay, Files: append(upload, upload...)},
		"upload and file":          {Cmd: "spec-feature", Fields: fields{"file": ".colony/specs/pay/TASK.md"}, Args: pay, Files: upload},
		"upload to continue":       {Cmd: "spec-feature", Fields: fields{"continue": "true"}, Args: pay, Files: upload},
		"upload to swarm":          {Cmd: "swarm", Fields: fields{"spec": ".colony/specs/pay/TASK.md", "lang": "go"}, Files: upload},
	} {
		t.Run(name, func(t *testing.T) {
			ts.call(t, client, "POST", "/api/jobs", req, http.StatusBadRequest, nil)
		})
	}
	t.Run("unknown job", func(t *testing.T) {
		ts.call(t, client, "GET", "/api/jobs/nope", nil, http.StatusNotFound, nil)
	})
	if _, err := os.Stat(filepath.Join(ts.colonyDir, uploadsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a rejected request left uploads behind: %v", err)
	}
}

func TestJobEvents(t *testing.T) {
	ts, client := startSpecServer(t)
	t.Setenv("STUB_EXIT", "2")
	events := openEvents(t, ts, client, "")
	var started jobJSON
	ts.call(t, client, "POST", "/api/jobs",
		jobRequest{Cmd: "spec-feature", Fields: map[string]string{"split": "true"}, Args: []string{"pay"}}, http.StatusOK, &started)

	var lines []string
	deadline := time.After(10 * time.Second)
	for exited := false; !exited; {
		select {
		case ev, open := <-events:
			if !open {
				t.Fatal("event stream ended")
			}
			if ev.name != eventJob {
				continue
			}
			var got struct {
				jobLineJSON
				ExitCode *int   `json:"exit_code"`
				Error    string `json:"error"`
			}
			must(t, json.Unmarshal(ev.data, &got))
			if got.ID != started.ID {
				t.Fatalf("event for job %q", got.ID)
			}
			if got.ExitCode == nil {
				lines = append(lines, got.Line)
				if got.Seq != int64(len(lines)) {
					t.Errorf("line %d has seq %d", len(lines), got.Seq)
				}
				continue
			}
			exited = true
			if *got.ExitCode != 2 || got.Error != "exit status 2" {
				t.Errorf("exit code %d, error %q", *got.ExitCode, got.Error)
			}
		case <-deadline:
			t.Fatal("no exit event")
		}
	}
	if !slices.Contains(lines, "from stderr") || !slices.Contains(lines, "last line") {
		t.Errorf("lines %q", lines)
	}

	replay := ts.waitJob(t, client, started.ID)
	if !slices.Equal(replay.Lines, lines) || replay.LastSeq != int64(len(lines)) {
		t.Errorf("replay %q up to %d, want %q", replay.Lines, replay.LastSeq, lines)
	}
	if replay.ExitCode == nil || *replay.ExitCode != 2 || replay.FinishedAt == nil || replay.Cmd != "spec-feature" {
		t.Errorf("replay %+v", replay)
	}
}

func TestJobRevise(t *testing.T) {
	ts, client := startSpecServer(t)
	dir := filepath.Join(ts.colonyDir, "specs", "pay")
	release := holdStub(t)
	revise := jobRequest{Cmd: "spec-feature", Fields: map[string]string{"continue": "true"}, Args: []string{"pay"}}
	var started jobJSON
	ts.call(t, client, "POST", "/api/jobs", revise, http.StatusOK, &started)

	// The revision saves TASK.prev.md when it succeeds; starting it does not.
	if _, err := os.Stat(filepath.Join(dir, prevSpecFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("previous revision saved before the revision finished: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, specFile)); got != "# Pay\n" {
		t.Errorf("spec changed by starting a revision: %q", got)
	}
	if !started.Running || started.ExitCode != nil {
		t.Errorf("started job %+v", started)
	}
	ts.call(t, client, "POST", "/api/jobs", revise, http.StatusConflict, nil)
	ts.call(t, client, "POST", "/api/specs/pay/notes", noteRequest{Line: 1, Quote: "Pay", Comment: "x"}, http.StatusConflict, nil)
	release()
	ts.waitJob(t, client, started.ID)
	ts.call(t, client, "POST", "/api/specs/pay/notes", noteRequest{Line: 1, Quote: "Pay", Comment: "x"}, http.StatusOK, nil)

	t.Run("unknown spec", func(t *testing.T) {
		missing := revise
		missing.Args = []string{"nope"}
		ts.call(t, client, "POST", "/api/jobs", missing, http.StatusNotFound, nil)
	})
	t.Run("spec without TASK.md", func(t *testing.T) {
		must(t, os.Mkdir(filepath.Join(ts.colonyDir, "specs", "bare"), 0o755))
		bare := revise
		bare.Args = []string{"bare"}
		ts.call(t, client, "POST", "/api/jobs", bare, http.StatusNotFound, nil)
	})
}

func TestJobUploads(t *testing.T) {
	ts, client := startSpecServer(t)
	draft := func(slug string) jobRequest {
		return jobRequest{Cmd: "spec-feature", Args: []string{slug},
			Files: []uploadJSON{{Name: "a b.md", Content: "first"}, {Name: "ข้อกำหนด.md", Content: "second"}}}
	}

	t.Run("readable while running, then kept with the spec", func(t *testing.T) {
		release := holdStub(t)
		var started jobJSON
		ts.call(t, client, "POST", "/api/jobs", draft("new"), http.StatusOK, &started)
		specDir := filepath.Join(ts.colonyDir, "specs", "new")
		if _, err := os.Stat(specDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("spec directory exists before the draft, which makes spec-feature fail: %v", err)
		}
		if len(started.Argv) != 4 || started.Argv[2] != "--file" {
			t.Fatalf("argv %q", started.Argv)
		}
		paths := strings.Split(started.Argv[3], ",")
		if len(paths) != 2 || readFile(t, filepath.Join(ts.opts.Root, paths[0])) != "first" {
			t.Errorf("uploads %q", paths)
		}
		release()
		ts.waitJob(t, client, started.ID)
		if got := readFile(t, filepath.Join(specDir, uploadsDir, "ข้อกำหนด.md")); got != "second" {
			t.Errorf("kept upload %q", got)
		}
		if _, err := os.Stat(filepath.Join(ts.opts.Root, paths[0])); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("temporary upload left behind: %v", err)
		}
	})
	t.Run("dropped when the job fails", func(t *testing.T) {
		t.Setenv("STUB_EXIT", "1")
		var started jobJSON
		ts.call(t, client, "POST", "/api/jobs", draft("failed"), http.StatusOK, &started)
		ts.waitJob(t, client, started.ID)
		if _, err := os.Stat(filepath.Join(ts.colonyDir, "specs", "failed")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("spec directory was created: %v", err)
		}
	})
}

func TestJobStartFailure(t *testing.T) {
	ts, client := startSpecServer(t)
	previous := colonyBinary
	t.Cleanup(func() { colonyBinary = previous })
	colonyBinary = func() string { return filepath.Join(ts.opts.Root, "missing") }
	req := jobRequest{Cmd: "spec-feature", Args: []string{"new"}, Files: []uploadJSON{{Name: "a.md"}}}
	ts.call(t, client, "POST", "/api/jobs", req, http.StatusInternalServerError, nil)
	if left, err := os.ReadDir(filepath.Join(ts.colonyDir, uploadsDir)); err != nil || len(left) != 0 {
		t.Errorf("uploads left behind: %v, %v", left, err)
	}
}

func TestJobRetryReview(t *testing.T) {
	ts := startServer(t, seedTasks(t,
		storage.Task{ID: "built", State: "blocked", Branch: "agent/built"},
		storage.Task{ID: "other", State: "blocked", Branch: "agent/other"},
		storage.Task{ID: "unbuilt", State: "blocked"},
		storage.Task{ID: "open", State: "open", Branch: "agent/open"}))
	client := ts.login(t)
	review := func(id string) jobRequest { return jobRequest{Cmd: retryReviewCmd, Args: []string{id}} }

	for name, tc := range map[string]struct {
		req  jobRequest
		want int
	}{
		"unknown task": {review("nope"), http.StatusNotFound},
		"not blocked":  {review("open"), http.StatusConflict},
		"never built":  {review("unbuilt"), http.StatusConflict},
		"no task":      {jobRequest{Cmd: retryReviewCmd}, http.StatusBadRequest},
		"flag as task": {review("--help"), http.StatusBadRequest},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			ts.call(t, client, "POST", "/api/jobs", tc.req, tc.want, nil)
		})
	}
	t.Run("excludes other reviews and the loop while it runs", func(t *testing.T) {
		release := holdStub(t)
		var started jobJSON
		ts.call(t, client, "POST", "/api/jobs", review("built"), http.StatusOK, &started)
		ts.call(t, client, "POST", "/api/jobs", review("other"), http.StatusConflict, nil)
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusConflict, nil)
		release()
		done := ts.waitJob(t, client, started.ID)
		if got, want := childArgv(t, done.Lines), []string{"loop", "retry-review", "built"}; !slices.Equal(got, want) {
			t.Errorf("child argv %q, want %q", got, want)
		}
	})
	t.Run("refused while the loop runs", func(t *testing.T) {
		release := holdStub(t)
		events := openEvents(t, ts, client, "")
		ts.call(t, client, "POST", "/api/loop/start", nil, http.StatusOK, nil)
		ts.call(t, client, "POST", "/api/jobs", review("built"), http.StatusConflict, nil)
		release()
		waitLogPrefix(t, events, "✓ loop finished")
	})
}
