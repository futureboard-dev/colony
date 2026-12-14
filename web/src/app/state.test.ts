import { describe, expect, it } from "vitest";
import { blockedTask, makeState, makeTask } from "../test/fixtures";
import { formatUptime, needsYou, shortId, sparkline, throughput24h } from "./state";

it("needsYou lists blocked tasks, then finished tasks with a pull request", () => {
  const ready = makeTask({ id: "T-1", state: "done", pr_url: "https://example.com/pull/1" });
  const merged = makeTask({ id: "T-2", state: "done" });
  const paused = makeTask({ id: "T-3", state: "paused" });
  expect(needsYou(makeState([ready, merged, paused, blockedTask]))).toEqual([blockedTask, ready]);
});

it("throughput24h counts finished tasks per two-hour slot", () => {
  const now = Date.parse("2026-12-12T12:00:00Z");
  const done = (updated_at: string | null) => makeTask({ state: "done", updated_at });
  const state = makeState([
    done("2026-12-12T11:59:00Z"),
    done("2026-12-12T12:00:05Z"), // server clock ahead
    done("2026-12-12T09:00:00Z"),
    done("2026-12-11T12:00:01Z"),
    done("2026-12-11T12:00:00Z"), // exactly 24h: outside
    done(null),
    makeTask({ state: "running", updated_at: "2026-12-12T11:59:00Z" }),
  ], { deleted_tasks: [done("2026-12-12T07:00:00Z")] });
  expect(throughput24h(state, now)).toEqual([1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2]);
});

it("shortId cuts a UUID and leaves a short id alone", () => {
  expect(shortId("87eda40c-87ee-4a51-8cec-bcc24d89f0bc")).toBe("87eda40c");
  expect(shortId("T-039")).toBe("T-039");
});

describe("sparkline", () => {
  it.each([
    [[0, 0, 0], "▁▁▁"],
    [[0, 1, 6], "▁▂▇"],
    [[0, 1], "▁▇"],
  ])("%j", (values, want) => {
    expect(sparkline(values)).toBe(want);
  });
});

describe("formatUptime", () => {
  it.each([
    [0, "00:00:00"],
    [((2 * 60 + 14) * 60 + 7) * 1000 + 999, "02:14:07"],
    [100 * 3600 * 1000, "100:00:00"],
    [-5000, "00:00:00"],
  ])("%d ms", (ms, want) => {
    expect(formatUptime(ms)).toBe(want);
  });
});
