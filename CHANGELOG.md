# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `colony serve`: a local web dashboard embedded in the binary, bound to
  127.0.0.1 and guarded by a per-start token. Without `--port` it takes the next
  free port when 7777 is in use, so several projects can be served at once.
- Inbox: blocked tasks and pull requests to review, the hive of all tasks, live
  agent lanes, and a warning strip that times how long a task has been halted.
- Blocked tasks can be diagnosed, fixed, given a hint, escalated to another
  tool or model, or skipped from the dashboard.
- Blocked tasks can have only their review run again from the inbox, without
  starting the loop.
- Inbox prompt: plain text asks the AI about the loop or a task, `/` runs a
  command, `/spec <text>` drafts a spec; with completion and history.
- Spec studio: draft, annotate, split and launch a spec as `queue + loop`
  (split, or the whole spec unsplit), `craft` or `swarm`.
- Loop start/stop/kill on the inbox and the running screen.
- Running screen: task lanes and dependency graph.
- History screen and agent pane with live logs, stop and continue.
- `make web` builds the UI from `web/` into `pkg/server/dist/`.

### Changed

- Deleting a task now keeps it, marked deleted: the loop, TUI and CLI skip it,
  while the dashboard's hive and history still show it.

## [0.1.0] - 2026-07-06

Initial public release.

### Added

- MIT license, contributing guide, code of conduct, and security policy.
- GitHub Actions CI running build, vet, lint, and tests.

### Changed

- Module path renamed to `github.com/futureboard-dev/colony`.
- Bumped `golang.org/x/sys` to v0.44.0.

[Unreleased]: https://github.com/futureboard-dev/colony/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/futureboard-dev/colony/releases/tag/v0.1.0
