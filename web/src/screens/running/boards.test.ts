import { describe, expect, it } from "vitest";
import type { Group } from "../../app/types";
import { makeState, makeTask } from "../../test/fixtures";
import { segments, trackCells } from "../inbox/lanes";
import { boards, loopFields, runFacts, runLane, runStatus, UNGROUPED } from "./boards";
import { makeGroup, makeRun } from "./testData";

const at = (time: string) => `2026-12-12T${time}:00Z`;

describe("boards", () => {
  const names = (groups: Group[], tasks = [makeTask()], runs = [makeRun()]) =>
    boards(makeState(tasks, { groups }), runs).map((b) => b.id);

  it("lists groups and runs, latest activity first", () => {
    const groups = [makeGroup({ id: "old" }), makeGroup({ id: "new" }), makeGroup({ id: "empty" })];
    const tasks = [
      makeTask({ id: "a", group_id: "old", updated_at: at("08:30") }),
      makeTask({ id: "b", group_id: "new", updated_at: at("11:00") }),
    ];
    expect(names(groups, tasks, [makeRun({ started_at: at("10:00") })])).toEqual([
      "new",
      "craft-1",
      "old",
    ]);
  });

  it("collects the unfinished tasks without a known group", () => {
    const tasks = [
      makeTask({ id: "a" }),
      makeTask({ id: "b", group_id: "deleted" }),
      makeTask({ id: "c", state: "done" }),
    ];
    const [board] = boards(makeState(tasks), []);
    expect(board?.id).toBe(UNGROUPED);
    expect(board?.kind === "tasks" && board.tasks.map((t) => t.id)).toEqual(["a", "b"]);
  });

  it("is empty in a new project", () => {
    expect(names([], [], [])).toEqual([]);
  });
});

describe("runs", () => {
  const span = { start: Date.parse(at("09:00")), end: Date.parse(at("10:00")) };

  it("fills the lane from the start to now, or to the end", () => {
    const running = makeRun({ started_at: at("09:30") });
    expect(segments(trackCells(runLane(running), span))).toEqual([
      { kind: null, length: 60 },
      { kind: "build", length: 60 },
    ]);
    const finished = { ...running, status: "complete", finished_at: at("09:45") };
    expect(segments(trackCells(runLane(finished), span))).toEqual([
      { kind: null, length: 60 },
      { kind: "build", length: 30 },
      { kind: null, length: 30 },
    ]);
  });

  it.each([
    ["running", null, "running · 30m00s", "accent"],
    ["complete", at("09:45"), "complete · 15m00s", "ok"],
    ["blocked", at("09:45"), "blocked · 15m00s", "alarm"],
    ["other", at("09:45"), "other · 15m00s", "dim"],
  ])("has a status when %s", (status, finished_at, text, tone) => {
    const run = makeRun({ status, finished_at, started_at: at("09:30") });
    expect(runStatus(run, span.end)).toEqual({ text, tone });
  });

  it("lists only the known facts", () => {
    expect(runFacts(makeRun())).toBe("go");
    const run = makeRun({ mode: "full", branch: "agent/x", approved: 2, rejected: 1 });
    expect(runFacts(run)).toBe("go · full · agent/x · 2 approved, 1 rejected");
  });
});

describe("loopFields", () => {
  it.each([
    [["loop"], {}],
    [
      ["loop", "--review", "--parallel", "2", "--watch"],
      { review: "true", parallel: "2", watch: "true" },
    ],
  ])("reads %j", (args, fields) => {
    expect(loopFields(args)).toEqual(fields);
  });
});
