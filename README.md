# colony

![Colony](docs/images/cover-colony.png)

[![CI](https://github.com/futureboard-dev/colony/actions/workflows/ci.yml/badge.svg)](https://github.com/futureboard-dev/colony/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/futureboard-dev/colony)](https://goreportcard.com/report/github.com/futureboard-dev/colony)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

**Colony is an agentic engineering toolkit.**

It is a CLI-first toolkit that drives an autonomous swarm of role-specialised
agents — coordinator, software engineer, reviewer, scout — through the full
lifecycle of a software task: spec → craft → implementation → review → docs.
Each role is a prompt persona, and each task is a Go subcommand that
orchestrates one or more agents in isolated git worktrees.

**Colony orchestrates; it is not itself the agent.** The actual agent loop —
tool calls, file edits, MCP, retries — is delegated to a coding-agent CLI:

- `provider: anthropic` → the **`claude`** CLI
- any other provider → the **`crush`** CLI

This is the key design choice. Colony owns the multi-step orchestration the
CLIs don't do (swarm planning, multi-lens review, worktree lifecycle, task
state); the CLI owns the hard part (the agent loop). Using `claude` also means
the toolkit runs on a team's existing Claude subscription seats — no per-token
API billing required for the default path.

## Objectives

- **Fullstack coverage.** A single binary that owns every step of building
  software, not just code generation — spec authoring, implementation, review,
  and release docs are all first-class subcommands.
- **Agentic, not chat.** Subcommands compose multi-step agent flows
  (coordinator → engineer → reviewer) in isolated worktrees. A human invokes a
  goal; colony runs the loop until the goal is verified or fails.
- **CLI-delegated execution.** Colony shells out to `claude` / `crush` for the
  agent loop. Swapping the backend is a config change (`provider`), never a
  code change. `claude` preserves Claude subscription usage; `crush` covers
  OpenAI / DeepSeek / OpenRouter / local models via API key.
- **Per-role models.** Different roles can run on different models — e.g.
  cheap Haiku for review lenses, Sonnet for synthesis — set in config, no code.
- **Markdown-first prompts.** Roles and tasks live as `.md` files under
  `pkg/prompt/`, embedded into the binary via `//go:embed`. Prompt iteration is
  a doc edit, not a Go change.
- **Local-first ergonomics.** Project state lives in `.colony/` at the repo
  root. No SaaS, no account, no lock-in. Runs in CI the same way it runs on a
  laptop.

## Layout

```
colony/
├── main.go                    # one-liner: cmd.Execute()
├── go.mod
├── pkg/
│   ├── cmd/                   # one file per subcommand (Cobra convention)
│   │   ├── root.go            # rootCmd, version, init() registers subcommands
│   │   ├── config.go          # loadConfig helper
│   │   ├── install.go         # `colony install` / `uninstall`
│   │   ├── craft.go           # `colony craft`
│   │   ├── swarm.go           # `colony swarm`
│   │   ├── review.go          # `colony review`
│   │   ├── spec_feature.go    # spec authoring
│   │   ├── log.go             # `colony log`
│   │   ├── mission.go         # `colony mission`
│   │   ├── task.go            # `colony task`
│   │   ├── task_done.go       # `colony task done`
│   │   ├── task_list.go       # `colony task list`
│   │   ├── serve.go           # `colony serve`
│   │   ├── tui.go             # `colony tui`
│   │   └── tui/                # TUI views, models, keybinds
│   │
│   ├── llm/                   # CLI delegation layer
│   │   ├── exec.go            # Executor: shells out to claude / crush
│   │   └── stream.go          # parses claude stream-json into a compact view
│   │
│   ├── config/               # .colony/config.json loader
│   │   └── config.go          # Config, LLMConfig, per-role resolution
│   │
│   ├── mission/              # multi-step orchestration graph
│   │   ├── graph.go           # node/edge graph
│   │   ├── runner.go          # executes the graph
│   │   └── registry.go        # node registry
│   │
│   ├── prompt/               # prompts as markdown, embedded via //go:embed
│   │   ├── prompt.go          # Load / Render helpers
│   │   ├── *.md               # role + task prompts (coordinator, build, fix, …)
│   │   └── module-prompts/    # review lenses, architect, estimator, …
│   │
│   ├── module/               # shared helpers (workspace, worktree, gates, io)
│   ├── server/               # web dashboard: HTTP API, events, embedded UI
│   │   └── dist/              # built web UI (committed; embedded via //go:embed)
│   ├── storage/              # sqlite-backed task storage
│   └── output/               # terminal output formatting
│
├── web/                       # web dashboard source (React + Vite); `make web` builds into pkg/server/dist
│
└── .colony/                  # per-project state (created by `colony init`)
    └── config.json
```

## Execution model (`pkg/llm`)

Every agent call goes through `llm.Executor`, which selects a CLI from the
provider and shells out to it. Colony never talks to an LLM API directly.

```go
// pkg/llm/exec.go
type Executor struct {
    cfg config.LLMConfig
}

func New(cfg config.LLMConfig) *Executor { return &Executor{cfg: cfg} }

// anthropic → claude, everything else → crush
func (e *Executor) CLI() string {
    if e.cfg.Provider == "anthropic" {
        return "claude"
    }
    return "crush"
}
```

Three execution modes:

| Method           | Use                                  | claude flags                                   |
| ---------------- | ------------------------------------ | ---------------------------------------------- |
| `RunHeadless`    | pure text gen, no tools (coordinator, scout, reviewer) | `-p --output-format text` + all tools disabled |
| `RunAgent`       | autonomous coding with file tools (build, fix)         | `-p --output-format stream-json --verbose` + Write/Edit/Bash/Read/Glob/Grep |
| `RunInteractive` | hands-on session, blocks until exit  | `--add-dir <workdir>`                          |

For `claude`, `RunAgent` reads the `stream-json` event feed and renders it
through `streamClaude` into a compact one-line-per-action view. `crush` has no
structured stream format, so its output is passed through raw with `--verbose`.

A `Preflight()` check guards the `crush` path against a known tool-calling
regression (charmbracelet/crush#1322); it is a no-op for `anthropic`.

## Config

`.colony/config.json` at the project root, created by `colony init`. The
default provider is `anthropic` (the `claude` CLI), which manages its own auth
and needs no API key in env. Non-anthropic providers require their API key env
var (validated before each run).

```json
{
  "root": "/abs/path/to/project",
  "llm": {
    "provider": "anthropic",
    "model": "claude-sonnet-4-6"
  },
  "roles": {
    "lens_reviewer": {
      "provider": "anthropic",
      "model": "claude-haiku-4-5-20251001"
    }
  }
}
```

- **`llm`** — the default model for every role.
- **`roles`** — per-role overrides. `Config.Role(name)` falls back to `llm`;
  review lenses resolve via `Config.LensRole(lens)` → `<lens>_lens` →
  `lens_reviewer` → `llm`. This is how the review engine runs cheap per-lens
  analysis on Haiku while keeping synthesis on the default model.
- **`gh_user`** — the GitHub account `colony loop` pushes and opens PRs as,
  for repos whose access lives on a different account than your active one.
  Log each account in once with `gh auth login` (`gh auth status` lists them);
  the loop passes that account's token as `GH_TOKEN` to its own `git push` and
  `gh pr create` only, so `gh`'s machine-wide active account is untouched.
  Empty uses the active account.

To use a non-Anthropic provider (billed per-token via crush + API key):

```json
{
  "llm": { "provider": "openai", "model": "gpt-4o", "api_key_env": "OPENAI_API_KEY" }
}
```

> Note: non-anthropic providers go through `crush` and bill per token against
> the API key. The `anthropic` path goes through `claude` and uses your Claude
> subscription. Choose per your billing situation.

## Prompts

Prompts live as plain markdown under `pkg/prompt/` and ship inside the binary
via `//go:embed`. `prompt.go` exposes `Load(name)` / `Render(name, data)`
(rendered with Go's `text/template` so flags and context interpolate). Roles
and task prompts sit at the top level (`coordinator.md`, `build.md`, `fix.md`,
`scout.md`, `review.md`, …); review lenses and other module personas live under
`module-prompts/` (`review-bugs.md`, `review-security.md`, `architect.md`, …).

**Why markdown + embed:**
- Prompts are reviewed and diffed like docs, edited by non-Go contributors.
- `embed.FS` ships them in the single binary — no runtime path lookup.
- Templates keep dynamic data out of the prompt body.

## Adding a new subcommand

1. Create `pkg/cmd/<name>.go` with `var <name>Cmd = &cobra.Command{...}`.
2. Register it in `pkg/cmd/root.go` `init()`.
3. If it talks to a model, load config and construct a fresh
   `llm.New(cfg.Role("<role>"))` inside `RunE` — don't hold a long-lived
   executor.
4. Put shared logic in `pkg/module/`, prompts in `pkg/prompt/`.

## Quick start

### Prerequisites

- Go 1.25+ (see `go.mod`)
- The `claude` CLI (default path) — https://claude.ai/code
- Or, for non-Anthropic providers, the `crush` CLI —
  `brew install charmbracelet/tap/crush` and the matching API key:
  ```bash
  export OPENAI_API_KEY=***   # only for non-anthropic providers
  ```

> **Required, not optional.** Colony delegates the agent loop to `claude` or
> `crush` — at least one must be installed and on your `PATH`, or every
> agent-driven command will fail with a "not installed" error.

### First-time setup

```bash
# 1. Add ~/.local/bin to PATH (one-time)
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc

# 2. Build and symlink into PATH
make install

# 3. Verify
which colony          # → /Users/<you>/.local/bin/colony
colony version
```

> `make install` symlinks `~/.local/bin/colony` → `./colony` in this repo.
> After any code change, run `make build` — the symlink picks it up immediately.
> After a change under `web/`, run `make web` first (needs Node and pnpm).

### Usage

```bash
colony init                                        # create .colony/config.json
colony craft --spec SPEC.md --lang go              # run agent pipeline: spec → code → commit
colony log                                         # summarise git log
colony swarm "add rate limiting to the API"        # run the swarm planner
colony review --branch feat/auth                   # multi-lens AI code review
colony task add "write unit tests for auth"        # create a task
colony task list                                   # list tasks
colony task done <id>                              # mark task complete
colony tui                                         # launch the terminal UI
colony serve                                       # serve the web dashboard
```

### TUI mode (`colony tui`)

A full-screen, keyboard-driven terminal interface for Colony. Read-only by
default; mutations happen behind explicit keybinds.

```bash
colony tui                    # launch with defaults
colony tui --view queue       # start on a specific view
colony tui --refresh 500ms    # faster polling (min 100ms)
colony tui --no-color         # monochrome rendering
colony tui --force            # start even if another TUI instance is detected
```

| Flag        | Default | Description                                              |
| ----------- | ------- | ---------------------------------------------------------|
| `--refresh` | `1s`    | Poll interval (min `100ms`)                               |
| `--no-color`| false   | Force monochrome rendering                                |
| `--force`   | false   | Start even when another TUI instance is detected          |
| `--view`    | ""      | Initial view: `dashboard`, `queue`, `detail`, `sessions`, `live` |

Requires an initialized project (`colony init`). Only one TUI instance may run
against a project at a time, guarded by a lock file (override with `--force`).

### Web dashboard (`colony serve`)

A local web dashboard for the project, served from the colony binary itself (no
Node needed).

![The colony web dashboard, inbox screen](docs/images/web-dashboard.png)

```bash
colony serve                  # listen on 127.0.0.1:7777, or the next free port
colony serve --port 8080      # use exactly this port; an error if it is taken
colony serve --open           # also open it in the browser
```

It prints a URL like `http://127.0.0.1:7777/?token=…`. Open that exact URL: the
token is exchanged for a cookie and is new each time the server starts, so after
a restart use the newly printed one. The server accepts connections from this
machine only.

To serve several projects at once, run `colony serve` in each: the second takes
7778, the third 7779, and so on.

Requires an initialized project (`colony init`). It can run at the same time as
`colony tui`.

The dashboard has four screens, plus two overlays:

| Screen    | What it's for |
| --------- | ------------- |
| `inbox`   | Home. Tasks that need you (blocked tasks, then pull requests to review), the hive of all tasks, the loop controls (`l` starts it), live agent lanes, and the prompt. A blocked task's card runs a diagnosis and offers `f` requeue for the loop to fix, `t` the same with a hint, `e` the same with another tool or model, `v` retry only the review now (needs no loop, and the loop must not be running), `s` skip. |
| `specs`   | Spec studio: draft → annotate → split → launch. Write or revise a spec, leave notes on lines, preview the split, then launch it as `queue + loop` (split parts in dependency order, or the whole spec unsplit), `craft`, or `swarm`. |
| `running` | Loop controls (start with last args, stop after current, kill), task lanes and the dependency graph of a split spec. |
| `history` | Past loop sessions with their step timeline. Deleted tasks stay visible here and in the hive (the loop, TUI and CLI skip them). |
| task drawer | Opened from any task: `r` retry, `b` block, `d` mark done, `x` delete. |
| agent pane  | Live log of one agent: `esc` stop, `c` continue with a message, `f` follow. |

While any task is blocked, a warning strip across the top shows how long it has
been halted and links to it.

**The inbox prompt.** What Enter does depends on what you type; the line under
the prompt says which:

- plain text — ask the AI about the loop. A question is about the task whose id
  it starts with, else the open conversation, else the only active task, else
  the loop log alone.
- a task id — open that task.
- `/<command>` — `spec`, `loop`, `craft`, `swarm`, or a screen name.
- `/spec <text>` — draft a new spec from the text.

Tab completes, ↑ recalls history. `⌘K` (or `Ctrl+K`) opens the same commands
from any screen.

The UI is built from `web/` into `pkg/server/dist/`, which is committed, so a
plain `go build` serves the current UI. See [CONTRIBUTING.md](CONTRIBUTING.md#web-dashboard)
to work on it.

### Code review (`colony review`)

Multi-lens AI code review. Each diff is analysed by four specialised lenses in
parallel, then merged by a synthesiser into a single verdict (`PASS`, `WARN`,
or `FAIL`).

| Lens         | What it looks for                                              |
| ------------ | -------------------------------------------------------------- |
| `bugs`       | logic errors, nil derefs, races, off-by-one, edge cases        |
| `slop`       | AI-generated filler, obvious comments, boilerplate, stubs      |
| `duplication`| copy-paste, near-duplicates, missing abstractions              |
| `security`   | secrets, injection, XSS/CSRF, auth bypass, IDOR                |

```bash
# Review a branch against main
colony review --branch feat/auth --base main

# Review a patch file (or stdin)
colony review --diff changes.patch
git diff main | colony review --diff -

# Pick a subset of lenses
colony review --branch feat/auth --lens bugs,security

# CI mode: JSON to stdout, exit 0/1/2 for PASS/WARN/FAIL
colony review --branch feat/auth --ci

# One-liner summary
colony review --branch feat/auth --summary
```

Reports and raw lens output are persisted under `.colony/logs/reviews/review-<ts>/`:

```
review-20260528-104530/
├── diff.patch
├── raw/
│   ├── bugs.json
│   ├── slop.json
│   ├── duplication.json
│   └── security.json
├── report.json     # synthesised verdict + findings
└── decision.txt    # PASS | WARN | FAIL
```

#### In the swarm (`colony swarm --review-depth`)

The swarm's reviewer step uses the same engine. Toggle cost vs. depth per run:

```bash
colony swarm --spec X.md --lang go                       # deep (default): 5 LLM calls/subtask
colony swarm --spec X.md --lang go --review-depth fast   # fast: 1 LLM call/subtask
```

- `deep` runs all four lenses + synthesiser. `FAIL` blocks the swarm; `PASS`
  and `WARN` approve (a `WARN` is logged as "APPROVED with warnings").
- `fast` runs the legacy single-prompt reviewer — cheap for large swarms where
  the per-subtask diff is small.

### Switching LLM provider

Edit `.colony/config.json` — no code changes needed. Anthropic uses the
`claude` CLI (subscription); any other provider uses `crush` (API key):

```json
{
  "llm": { "provider": "deepseek", "model": "deepseek-chat", "api_key_env": "DEEPSEEK_API_KEY" }
}
```

OpenRouter routes through `crush` too — the `model` field is `<vendor>/<model-id>` per
OpenRouter's naming:

```json
{
  "llm": { "provider": "openrouter", "model": "moonshotai/kimi-k3", "api_key_env": "OPENROUTER_API_KEY" }
}
```

```json
{
  "llm": { "provider": "openrouter", "model": "z-ai/glm-5.2", "api_key_env": "OPENROUTER_API_KEY" }
}
```

### Uninstall

```bash
rm ~/.local/bin/colony
```

## Running the loop

The `colony loop` subcommands manage an autonomous build-gate-fix cycle that
picks tasks from the queue, builds/attempts them, gates the result, and loops
back on failure. A human can stop the loop, inspect status, or schedule it at
the OS level.

### Queueing tasks

The loop processes tasks from a queue stored in `.colony/missions.db`. Enqueue
work with `colony task add` — each call inserts an `open` task that the loop
picks up on its next pass (it selects tasks in state `open` or `needs-fix`).

```bash
# Queue an inline description
colony task add "add rate limiting to the API"

# Queue an authored spec — the loop writes it to SPEC.md inside the task's
# isolated worktree, where the build/fix prompts expect to read it
colony task add --file SPEC.md

# Combine several specs into one task, in the order provided
# (comma-separated paths also work: --file API.md,UI.md)
colony task add --file API.md --file UI.md

# Set the base branch the task's worktree branches from
colony task add --file SPEC.md --base develop

# Skip the format gate for this task
colony task add --file SPEC.md --no-format
```

| Flag          | Default | Description                                  |
| ------------- | ------- | -------------------------------------------- |
| `--file`      | ""      | Spec path(s); multiple files are combined in order |
| `--base`      | ""      | Base branch the worktree branches from       |
| `--no-format` | false   | Skip the format gate for this task           |

`colony task add` prints the new task ID on success. Verify the queue with
`colony loop status`.

> **`colony task add` vs `colony task`.** `task add` enqueues a task for the
> autonomous loop. Plain `colony task "…"` instead creates a worktree and opens
> an **interactive** agent session — it does not touch the loop queue.

A typical spec-to-loop flow:

```bash
colony task add --file SPEC.md   # 1. enqueue the spec
colony loop --once               # 2. process one task and exit (or `colony loop` / `--watch`)
colony loop status               # 3. inspect queue, feedback, and sessions
```

### Loop lifecycle

```bash
# Start the loop (interactive / ad-hoc)
colony loop [--once] [--max-passes 10] [--max-cycles 5]

# Stop the loop gracefully (sentinel-based)
colony loop stop
```

| Flag            | Default | Description                                |
| --------------- | ------- | ------------------------------------------ |
| `--once`        | false   | Run a single pass and exit                 |
| `--max-passes`  | 0       | Stop after N total passes (0 = unlimited)  |
| `--max-cycles`  | 5       | Cap the inner fix loop per task            |
| `--escalate-to` | ""      | Model for escalation role (off by default) |
| `--lang`        | go      | Language for gates                         |
| `--idle`        | 10      | Consecutive idle passes before stopping    |

### Inspecting loop status

```bash
# Show queue, feedback, and recent loop / escalation sessions
colony loop status

# Filter queue by state
colony loop status --state blocked

# Structured JSON output
colony loop status --json
```

The status command displays three sections:

- **Queue** — open, needs-fix, and blocked tasks (omits done tasks unless `--state` filters them in).
- **Feedback** — `last_feedback` text for blocked/needs-fix tasks. When a task hits
  `max-cycles`, the feedback contains the last gate output verbatim (e.g. a
  failing test output), not the generic `max_cycles exceeded` string.
- **Recent Sessions** — the 10 most recent sessions with a `loop-` or
  `escalation-` mission name, newest first. Running sessions show `–` for
  duration.

### OS-level scheduling

Install the loop as a launchd service (macOS) or crontab entry (Linux) so it
runs automatically on an interval:

```bash
# Install / update: run every 10 minutes
colony loop schedule start --every 10m

# Check whether the schedule is active
colony loop schedule status

# Remove the schedule
colony loop schedule stop
```

| Flag      | Default | Description                          |
| --------- | ------- | ------------------------------------ |
| `--every` | `10m`   | Interval between runs (min 1 minute) |

- **macOS (launchd):** Creates `~/Library/LaunchAgents/com.colony.loop.<hash>.plist`.
  The plist includes `RunAtLoad` (starts immediately after install), serialised
  execution via launchd's built-in process management, and stderr/stdout
  redirected to `.colony/logs/loop.{stdout,stderr}.log`.
- **Linux (crontab):** Appends a `*/N * * * *` entry to the user's crontab with
  `flock -n` for overlap prevention. Logs go to `.colony/logs/loop.log`.
- **Start is idempotent:** Re-running `start` updates the interval.
- **Stop is safe:** Calling `stop` when nothing is installed is a clean no-op.

#### Manual crontab / systemd (self-managed)

If you prefer not to use the built-in scheduler, add an entry manually:

```cron
# Run every 10 minutes, overlap-safe
*/10 * * * * /usr/local/bin/colony loop >> /path/to/project/.colony/logs/loop.log 2>&1
```

## Spec Split & Swarm

For a feature too big for one task: split its spec into parts, build the parts
in parallel (each in its own worktree, each waiting only for the parts it
needs), land them one by one on an epic branch, and open a single PR at the end.

### From a big spec to one PR

```bash
# 1. Split the spec. It is copied unchanged to SOURCE.md; the LLM writes a plan
#    and one short brief per part that points into it.
colony spec-feature payments --split --file specs/payments.md --provider anthropic

# 2. Review before anything runs: waves, critical path, who owns which shared
#    file, reserved migration numbers, and notes on what to fix first.
$EDITOR .colony/specs/payments/PLAN.md
$EDITOR .colony/specs/payments/parts/03-api.md     # optional hand edits

#    Not happy with the split? Run it again:
colony spec-feature payments --split --file specs/payments.md --force

# 3. Queue the parts: creates the local branch feature/payments and one task
#    per part, in dependency order.
colony task add --group .colony/specs/payments --lang go

# 4. Build. Up to 3 parts at once; a part starts as soon as everything it
#    depends on has landed.
colony loop --parallel 3

# 5. Watch progress (in another terminal).
colony loop status
```

When the last part lands, the loop pushes `feature/payments` and opens one PR
against the base branch.

No spec yet? Give requirements instead and colony writes `TASK.md` first, then
splits it:

```bash
colony spec-feature payments --split "accept card payments with Stripe"
```

### Commands

| Command | What it does |
| --- | --- |
| `colony spec-feature <name> --split --file <spec>` | Copy `<spec>` to `SOURCE.md` and split it as-is |
| `colony spec-feature <name> --split --file a.md --file b.md` | Join several specs (each under a `## <path>` heading) into `SOURCE.md` and split |
| `colony spec-feature <name> --split "<requirements>"` | Generate `TASK.md` if missing, then split it |
| `colony spec-feature <name> --split` | Split an existing `.colony/specs/<name>/TASK.md` |
| `... --force` | Replace an existing `parts/` directory |
| `... --provider anthropic` | Use Anthropic instead of DeepSeek for the split |
| `colony task add --group <spec-dir> --lang <lang>` | Create `feature/<name>` and queue every part |
| `... --base <branch>` | Branch the epic from `<branch>` (default: the repo's default branch) |
| `colony loop --parallel N` | Build up to N parts at once (default 1) |
| `colony loop status` / `--json` | Queue plus a Groups section: done/total, each part's state, PR URL |
| `colony loop stop` | Stop after the running parts finish |
| `colony loop --retry-blocked --parallel N` | Put blocked parts back in the queue and carry on |

In `colony tui`: Loop Control (`l`) → `[p]` opens the loop form on
`--parallel`, and the command palette (`c`) has `spec-feature` (with
`--split` and `--force`) and `task add --group`.

`--lang` sets the gates (`go`, `typescript`, `python`). Use `none` for a
language colony has no gates for (e.g. C#); parts then land without a build
check, so build the epic branch yourself after the contracts part lands.

### The spec folder

```
.colony/specs/payments/
  SOURCE.md          the spec, unchanged (or TASK.md when colony generated it)
  PLAN.md            waves, critical path, shared files, reservations, notes
  parts/
    00-contracts.md  shared interfaces, stubs, one extension point per part
    01-models.md     frontmatter (id, depends_on, source, owns, reserves) + brief
    ...
  notes/
    00-contracts.md  handoff notes, written when each part lands
```

### How it works

- **Contracts first.** When parts share interfaces, types, config or a file
  every part touches (service registration, routes), the split adds a
  `00-contracts` part with stubs and one extension point per part. Other parts
  depend on 00 instead of on each other, which is what lets them run in
  parallel.
- **One owner per file, numbers reserved up front.** Each part lists its files
  (`owns`) and its migration numbers or similar (`reserves`). Two parts
  claiming the same file or number is a warning in the output and in PLAN.md.
- **Briefs, not rewrites.** Parts point into the source spec (sections, test
  IDs) instead of copying it, so a long spec loses no detail. A part's agent
  gets its brief, `PLAN.md`, the notes of the parts it depends on, and the full
  source spec.
- **Handoff notes.** Each agent writes `PART_NOTES.md` in its worktree: what it
  built, the exact names of its interfaces, and anything that differs from the
  plan. The file is in `.git/info/exclude`, so it is never committed, but the
  reviewer still sees it; when the part lands it moves to `notes/<id>.md` for
  the parts that depend on it.
- **Hand edits.** Edit part files before `task add --group`: it re-reads their
  frontmatter and rejects a cycle or a missing dependency before queueing
  anything. After queueing, brief edits still reach the agent, but dependency
  changes need a re-queue.
- **Waiting on dependencies.** A part runs only after every part it depends on
  is `done`, which means it has landed on the epic branch. The loop doesn't
  count itself idle while parts are running, so it never gives up on a long
  part's dependents.
- **The epic branch** (`feature/<name>`) stays local until every part is done.
  Each part starts from it, and merges it again before landing to pick up
  siblings that landed in the meantime.
- **Landing** squashes a part to one commit on the epic tip with an atomic
  `git update-ref` compare-and-swap. If a sibling landed first, the part merges
  the new tip, re-runs its gates and tries again (3 attempts), then is marked
  `blocked`. Before merging, the part's work is committed; a merge conflict
  goes to the fixer agent, and only conflicts it leaves unresolved mark the
  part `blocked`.
- **Parallel workers** prefix their output with `[<part-id>]`. If the loop is
  killed, parts left `running` are reset to `needs-fix` on the next start and
  continue in their existing worktrees.
- **Blocked parts** hold up only the parts that depend on them; `loop status`
  shows those as `waiting on <id> (blocked)`. Fix the cause, then run
  `colony loop --retry-blocked --parallel N`.

For systemd:

```
# /etc/systemd/system/colony-loop.service
[Unit]
Description=colony autonomous loop

[Service]
Type=simple
WorkingDirectory=/path/to/project
ExecStart=/usr/local/bin/colony loop
Restart=always

[Install]
WantedBy=default.target
```

### Codex CLI and quota fallback

Set `"cli": "codex"` explicitly to use Codex's own login instead of Crush:

```json
{
  "llm": { "provider": "openai", "cli": "codex", "model": "" },
  "commands": {
    "loop": {
      "roles": { "review": { "provider": "openai", "cli": "codex", "model": "" } }
    }
  }
}
```

Run `codex login` first. An empty model uses the Codex CLI default. Role and
command entries replace the entire LLM entry, so update existing overrides too.

Each LLM entry can optionally declare an ordered `fallbacks` list:

```json
{
  "provider": "anthropic",
  "model": "claude-sonnet-5",
  "fallbacks": [{ "provider": "openai", "cli": "codex", "model": "" }]
}
```

Non-interactive agent and headless runs try each listed fallback once when a
failed run reports a usage, session, quota, or rate limit. Ordinary failures and
cancellation stop immediately. Nested fallback lists are ignored. Each role
needs its own fallback list if it overrides the default LLM. Interactive sessions
do not switch automatically. Fallbacks keep the working directory and partial
edits, and receive the original prompt; CLI conversation history is not transferred.
Headless callers receive only the successful attempt's output. Switches are
reported on stderr. This is per run; parallel tasks may each hit the primary limit.

After updating a project's config, resume blocked tasks in their existing
worktrees with `colony loop --retry-blocked`, or target one task with
`colony loop run <task-id>`.
