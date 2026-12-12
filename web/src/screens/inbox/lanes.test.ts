import { describe, expect, it } from "vitest";
import type { Session, Step } from "../../app/types";
import { makeTask } from "../../test/fixtures";
import {
  CELLS,
  laneName,
  laneStatus,
  segments,
  spanOf,
  timeAxis,
  trackCells,
  visibleSessions,
} from "./lanes";

// Local time, like the axis.
const at = (hours: number, minutes: number, seconds = 0) =>
  new Date(2026, 11, 12, hours, minutes, seconds).getTime();
const iso = (time: number) => new Date(time).toISOString();
const now = at(9, 30);
const span = { start: at(9, 0), end: now };

const session = (overrides: Partial<Session> = {}): Session => ({
  id: "loop-1",
  type: "loop",
  mission_name: "loop-token-store",
  task_id: "T-039",
  status: "completed",
  started_at: iso(at(9, 0)),
  finished_at: iso(at(9, 15)),
  ...overrides,
});
const running = (overrides: Partial<Session> = {}) =>
  session({ status: "running", finished_at: null, ...overrides });
const step = (role: string, decision: string, from: number, to: number): Step => ({
  id: 1,
  session_id: "loop-1",
  step_num: 1,
  sub_step: "",
  agent_id: role,
  role,
  input_text: "",
  output_json: "",
  decision,
  output: "",
  duration_ms: to - from,
  started_at: iso(from),
  finished_at: iso(to),
});
const build = step("builder", "APPROVED", at(9, 0), at(9, 10));

describe("visibleSessions", () => {
  it("lists running ones first, then those finished recently", () => {
    const list = [
      session({ id: "recent" }),
      session({ id: "old", finished_at: iso(at(8, 59)) }),
      running({ id: "long", started_at: iso(at(1, 0)) }),
    ];
    expect(visibleSessions(list, now).map((s) => s.id)).toEqual(["long", "recent"]);
  });
});

describe("spanOf", () => {
  it.each([
    ["at least 30 minutes", at(9, 25), at(9, 0)],
    ["back to the oldest start", at(8, 0), at(8, 0)],
    ["at most 3 hours", at(1, 0), at(6, 30)],
  ])("covers %s", (_, started, start) => {
    const lane = { session: running({ started_at: iso(started) }), steps: [] };
    expect(spanOf([lane], now)).toEqual({ start, end: now });
  });
});

describe("laneName", () => {
  it.each([
    [session(), "token-store"],
    [session({ type: "escalation", mission_name: "escalation-x" }), "escalate"],
    [session({ task_id: "0123456789", mission_name: "loop-0123456789" }), "01234567"],
    [session({ type: "mission", mission_name: "craft", task_id: "" }), "craft"],
  ])("%#", (s, want) => {
    expect(laneName(s)).toBe(want);
  });
});

describe("trackCells", () => {
  it("colours steps by kind and leaves the rest idle", () => {
    const steps = [
      build,
      step("gate", "APPROVED", at(9, 10), at(9, 15)),
      step("review", "REJECTED", at(9, 15), at(9, 20)),
      step("gate", "REJECTED", at(9, 20), at(9, 25)),
    ];
    expect(segments(trackCells({ session: session(), steps }, span))).toEqual([
      { kind: "build", length: 40 },
      { kind: "ok", length: 20 },
      { kind: "review", length: 20 },
      { kind: "fail", length: 20 },
      { kind: null, length: 20 },
    ]);
  });

  it("keeps a gate that failed at once visible", () => {
    const steps = [build, step("gate", "REJECTED", at(9, 5), at(9, 5))];
    expect(trackCells({ session: session(), steps }, span)).toContain("fail");
  });

  it("extends a running session to now, and leaves out steps before the span", () => {
    const steps = [step("gate", "REJECTED", at(7, 0), at(7, 5))];
    const cells = trackCells({ session: running({ started_at: iso(at(9, 15)) }), steps }, span);
    expect(segments(cells)).toEqual([
      { kind: null, length: 60 },
      { kind: "build", length: 60 },
    ]);
  });

  it("shows an escalation in the review colour", () => {
    const lane = { session: session({ type: "escalation" }), steps: [build] };
    expect(trackCells(lane, span)[0]).toBe("review");
  });
});

describe("laneStatus", () => {
  const gate = (decision: string) => step("gate", decision, at(9, 10), at(9, 11));
  it.each([
    ["nothing recorded", [], "building", "accent"],
    ["a build", [build], "at the gate", "accent"],
    ["a failed gate", [build, gate("REJECTED")], "fixing", "accent"],
    ["a passed gate", [build, gate("APPROVED")], "reviewing", "review"],
  ])("of a running session with %s", (_, steps, text, tone) => {
    const lane = { session: running(), steps };
    expect(laneStatus(lane, undefined)).toEqual({ text: `T-039 · ${text}`, tone });
  });

  it("ignores the steps of an earlier run", () => {
    const lane = { session: running({ started_at: iso(at(9, 20)) }), steps: [gate("APPROVED")] };
    expect(laneStatus(lane, undefined).text).toBe("T-039 · building");
  });

  it.each([
    [{ state: "done", pr_url: "https://example.com/pull/1" }, "pr opened", "ok"],
    [{ state: "done" }, "done", "ok"],
    [{ state: "blocked" }, "blocked", "alarm"],
    [{ state: "paused" }, "‖ paused", "paused"],
    [{ state: "needs-fix" }, "completed", "dim"],
  ])("of a finished session whose task is %j", (task, text, tone) => {
    const lane = { session: session(), steps: [] };
    expect(laneStatus(lane, makeTask(task))).toEqual({ text: `T-039 · ${text}`, tone });
  });

  it("has no task id for a mission without a task", () => {
    const lane = { session: session({ task_id: "" }), steps: [] };
    expect(laneStatus(lane, undefined).text).toBe("completed");
  });
});

describe("timeAxis", () => {
  it("puts round times above the matching glyphs and ends with now", () => {
    const axis = timeAxis(span);
    expect(axis).toHaveLength(CELLS);
    expect(axis.indexOf(" 09:00 ")).toBe(0);
    expect(axis.indexOf(" 09:15 ")).toBe(60);
    expect(axis.endsWith("─ now")).toBe(true);
  });

  it("uses wider steps for a longer span", () => {
    const axis = timeAxis({ start: at(6, 30), end: now });
    expect(axis.match(/\d\d:\d\d/g)).toEqual(["07:00", "08:00", "09:00"]);
  });
});
