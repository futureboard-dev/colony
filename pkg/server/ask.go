package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futureboard-dev/colony/pkg/config"
	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/handoff"
	"github.com/futureboard-dev/colony/pkg/llm"
	"github.com/futureboard-dev/colony/pkg/module"
	"github.com/futureboard-dev/colony/pkg/prompt"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// askCommand is the command scope of config.json that picks the model for
// questions: "commands": {"ask": {"llm": {...}}}. Without one, the global llm
// answers.
const askCommand = "ask"

const (
	// Byte budgets for the context sent with a question. Together they stay
	// far below the argv limit the prompt is passed through.
	askLoopLogBytes  = 24 * 1024
	askAgentLogBytes = 24 * 1024
	askDiffBytes     = 48 * 1024
	askAnswerBytes   = 8 * 1024 // per earlier answer resent with a follow-up
	// askTimeout bounds one answer; reading a worktree can take minutes.
	askTimeout = 10 * time.Minute
)

// ansi matches terminal color codes, which only cost the model tokens.
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

type askTurnJSON struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type askRequest struct {
	Question string `json:"question"`
	// Task is the id of the task asked about; empty asks about the loop log.
	Task    string        `json:"task"`
	History []askTurnJSON `json:"history"`
}

type askJSON struct {
	Answer string `json:"answer"`
	// CLI and Model say who answered, which differs from the configured one
	// after a quota fallback.
	CLI   string `json:"cli"`
	Model string `json:"model"`
}

// ask answers a question about the loop's work with an agent that can read
// the task's worktree but change nothing. It ends early when the client
// disconnects.
func (a *actions) ask(r *http.Request) (any, error) {
	var req askRequest
	if err := readJSON(r, &req); err != nil {
		return nil, err
	}
	if req.Question = strings.TrimSpace(req.Question); req.Question == "" {
		return nil, failf(http.StatusBadRequest, "question is required")
	}
	in, workdir, err := a.askInput(req)
	if err != nil {
		return nil, err
	}
	text, err := prompt.Ask(in)
	if err != nil {
		return nil, fmt.Errorf("render ask prompt: %w", err)
	}
	cfg, err := config.Load(a.opts.Root)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), askTimeout)
	defer cancel()
	answer, used, err := llm.New(cfg.CommandRole(askCommand, askCommand)).RunReadOnly(ctx, workdir, text)
	if err != nil {
		return nil, fmt.Errorf("ask: %w", err)
	}
	return askJSON{Answer: strings.TrimSpace(answer), CLI: llm.New(used).CLI(), Model: used.Model}, nil
}

// askInput gathers the context of a question and picks the directory the
// agent reads: the task's worktree when it exists, else the project root.
func (a *actions) askInput(req askRequest) (prompt.AskInput, string, error) {
	in := prompt.AskInput{
		Question: req.Question,
		LoopLog:  readTail(filepath.Join(a.opts.ColonyDir, control.LoopLogFile), askLoopLogBytes),
	}
	for _, turn := range req.History {
		in.History = append(in.History, prompt.AskTurn{
			Question: turn.Question,
			Answer:   handoff.Bound(turn.Answer, askAnswerBytes),
		})
	}
	workdir := a.opts.Root
	if req.Task == "" {
		return in, workdir, nil
	}
	t, err := a.findTask(req.Task)
	if err != nil {
		return in, "", err
	}
	in.Task = &prompt.AskTask{
		ID: t.ID, Description: t.Description, State: t.State, Branch: t.Branch,
		LastFeedback: t.LastFeedback, ReviewFeedback: t.ReviewFeedback, CycleCount: t.CycleCount,
	}
	lines, _ := a.agents.replay(t.ID)
	in.AgentLog = tail(ansi.ReplaceAllString(strings.Join(lines, "\n"), ""), askAgentLogBytes)
	if t.Branch == "" {
		return in, workdir, nil
	}
	worktree := module.WorktreePath(module.ProjectName(a.opts.Root), t.Branch)
	if info, err := os.Stat(worktree); err == nil && info.IsDir() {
		workdir, in.Worktree = worktree, true
	}
	in.Base, in.Diff = a.branchDiff(t, workdir, in.Worktree)
	return in, workdir, nil
}

// branchDiff shows what the task's branch changed against its base: in the
// worktree, uncommitted work and new files included. It is empty when git
// cannot tell, which leaves the agent to read the files.
func (a *actions) branchDiff(t storage.Task, dir string, inWorktree bool) (base, diff string) {
	base = t.BaseBranch
	candidates := []string{"origin/" + base, base}
	if base == "" {
		candidates = []string{"origin/main", "main", "origin/master", "master"}
	}
	ref := ""
	for _, c := range candidates {
		if _, err := gitOutput(dir, "rev-parse", "--verify", "--quiet", c+"^{commit}"); err == nil {
			ref = c
			break
		}
	}
	if ref == "" {
		return base, ""
	}
	base = strings.TrimPrefix(ref, "origin/")
	if !inWorktree {
		out, _ := gitOutput(dir, "diff", ref+"..."+t.Branch)
		return base, handoff.Bound(out, askDiffBytes)
	}
	mergeBase, err := gitOutput(dir, "merge-base", "HEAD", ref)
	if err != nil {
		return base, ""
	}
	out, _ := gitOutput(dir, "diff", strings.TrimSpace(mergeBase))
	if untracked, _ := gitOutput(dir, "ls-files", "--others", "--exclude-standard"); untracked != "" {
		out += "\nNew files not yet added to git:\n" + untracked
	}
	return base, handoff.Bound(out, askDiffBytes)
}

func gitOutput(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return string(out), err
}

// readTail returns the last limit bytes of a file, from a line start, without
// color codes. A missing file reads as empty.
func readTail(path string, limit int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	start := max(info.Size()-limit, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, start, info.Size()-start))
	if err != nil {
		return ""
	}
	text := string(data)
	if start > 0 {
		// The first line was cut by the byte offset.
		if _, rest, ok := strings.Cut(text, "\n"); ok {
			text = rest
		}
	}
	return strings.TrimSpace(ansi.ReplaceAllString(text, ""))
}

// tail keeps the last limit bytes of s, from a line start.
func tail(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	s = s[len(s)-limit:]
	if _, rest, ok := strings.Cut(s, "\n"); ok {
		return rest
	}
	return s
}
