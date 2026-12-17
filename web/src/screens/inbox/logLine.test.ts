import { expect, it } from "vitest";
import { parseLogLine } from "./logLine";

it.each([
  [
    'time=2026-12-12T09:31:02.123+07:00 level=INFO msg="daemon started" pid=7',
    { time: "09:31:02", tag: "loop", tone: "accent", message: '"daemon started" pid=7' },
  ],
  [
    "time=2026-12-12T09:31:02Z level=ERROR msg=boom",
    { time: "09:31:02", tag: "loop", tone: "alarm", message: "boom" },
  ],
  [
    "\x1b[34mloop: committed on branch x\x1b[0m",
    { time: "", tag: "loop", tone: "accent", message: "committed on branch x" },
  ],
  [
    "[04-inbox]   ✗ gate (gate) [REJECTED] (2s)",
    { time: "", tag: "gate", tone: "alarm", message: "04-inbox   ✗ gate (gate) [REJECTED] (2s)" },
  ],
  [
    "loop: integration gate passed",
    { time: "", tag: "gate", tone: "ok", message: "integration gate passed" },
  ],
  [
    'loop: task "x" done → https://github.com/o/r/pull/88',
    { time: "", tag: "pr", tone: "ok", message: 'task "x" done → https://github.com/o/r/pull/88' },
  ],
  [
    'loop: escalation failed for task "x"',
    { time: "", tag: "escal", tone: "review", message: 'escalation failed for task "x"' },
  ],
  ["writing a.go", { time: "", tag: "build", tone: "dim", message: "writing a.go" }],
])("splits %s", (line, want) => {
  expect(parseLogLine(line)).toEqual(want);
});
