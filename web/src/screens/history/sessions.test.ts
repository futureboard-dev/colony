import { describe, expect, it } from "vitest";
import {
  applySessions,
  decisionBadge,
  formatDuration,
  formatTime,
  sessionBadge,
  sessionDuration,
  stepOutput,
  type SessionsFilter,
} from "./sessions";
import { makeSession, makeStep } from "./testData";

const at = (time: string) => `2026-12-12T${time}:00Z`;
const now = Date.parse(at("12:00"));
const SESSIONS = [
  makeSession({ id: "loop-1", task_id: "T-1", started_at: at("08:00"), finished_at: at("08:30") }),
  makeSession({ id: "loop-2", task_id: "T-2", status: "running", started_at: at("10:00") }),
  makeSession({
    id: "retry-gate-1",
    type: "retry-gate",
    task_id: "T-1",
    status: "failed",
    started_at: at("09:00"),
    finished_at: at("09:01"),
  }),
  makeSession({ id: "m1", type: "mission", started_at: at("11:00"), finished_at: at("11:10") }),
];

describe("applySessions", () => {
  const ids = (filter: Partial<SessionsFilter>) =>
    applySessions(SESSIONS, { type: "", status: "", taskId: "", sort: "started", ...filter }, now).map(
      (s) => s.id,
    );
  it.each<[Partial<SessionsFilter>, string[]]>([
    [{}, ["m1", "loop-2", "retry-gate-1", "loop-1"]],
    [{ type: "loop" }, ["loop-2", "loop-1"]],
    [{ status: "failed" }, ["retry-gate-1"]],
    [{ taskId: "T-1" }, ["retry-gate-1", "loop-1"]],
    [{ taskId: "T-1", type: "loop" }, ["loop-1"]],
    [{ taskId: "T" }, []], // exact, not a prefix
    [{ sort: "duration" }, ["loop-2", "loop-1", "m1", "retry-gate-1"]],
    [{ sort: "status" }, ["m1", "loop-1", "retry-gate-1", "loop-2"]],
  ])("%j", (filter, want) => {
    expect(ids(filter)).toEqual(want);
  });

  it("leaves its input as it is", () => {
    const before = [...SESSIONS];
    ids({ sort: "duration" });
    expect(SESSIONS).toEqual(before);
  });
});

it("measures a running session up to now", () => {
  expect(sessionDuration(SESSIONS[1]!, now)).toBe(2 * 60 * 60_000);
});

it.each([
  [0, "—"],
  [-5, "—"],
  [400, "<1s"],
  [45_000, "45s"],
  [123_000, "2m03s"],
  [65 * 60_000, "1h05m"],
])("formats %d ms as %s", (ms, want) => {
  expect(formatDuration(ms)).toBe(want);
});

it("formats times in local time", () => {
  expect(formatTime(new Date(2026, 0, 2, 3, 4).toISOString())).toBe("2026-01-02 03:04");
});

it.each([
  ["completed", "ok"],
  ["failed", "alarm"],
  ["running", "accent"],
  ["interrupted", "dim"],
])("session badge of %s", (status, tone) => {
  expect(sessionBadge(status).tone).toBe(tone);
});

it.each([
  ["APPROVED", "✓", "ok"],
  ["REJECTED", "✗", "alarm"],
  ["CLARIFICATION", "·", "dim"],
])("decision badge of %s", (decision, icon, tone) => {
  expect(decisionBadge(decision)).toEqual({ icon, tone });
});

describe("stepOutput", () => {
  const json = (envelope: unknown) => ({ output_json: JSON.stringify(envelope) });
  it.each([
    ["the stored output first", { output: "\u001b[31mlint failed\u001b[0m\n", ...json({ output: "x" }) }, "lint failed"],
    ["feedback and output of the envelope", json({ feedback: "fix it", output: "text" }), "fix it\n\ntext"],
    ["a structured output", json({ feedback: "", output: { a: 1 } }), '{\n  "a": 1\n}'],
    ["an empty envelope", json({ feedback: "", output: null }), ""],
    ["plain text", { output_json: "not json" }, "not json"],
    ["nothing", {}, ""],
  ])("uses %s", (_, step, want) => {
    expect(stepOutput(makeStep(step))).toBe(want);
  });
});
