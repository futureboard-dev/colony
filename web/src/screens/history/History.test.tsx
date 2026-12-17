import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EventsProvider } from "../../app/events";
import { matchRoute } from "../../app/router";
import { routes } from "../../app/routes";
import type { Session } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { makeState, makeTask } from "../../test/fixtures";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { History, PAGE } from "./History";
import { makeSession, makeStep } from "./testData";
import { POLL_MS } from "./usePolled";

const SESSIONS = [
  makeSession({
    id: "loop-1",
    task_id: "T-1",
    started_at: "2026-12-12T08:00:00Z",
    finished_at: "2026-12-12T08:30:00Z",
  }),
  makeSession({
    id: "retry-gate-1",
    type: "retry-gate",
    task_id: "T-2",
    status: "failed",
    started_at: "2026-12-12T09:00:00Z",
    finished_at: "2026-12-12T09:01:00Z",
  }),
];

function show(sessions: Session[] = SESSIONS, answers: Answers = {}) {
  const calls = stubApi({ "GET /api/sessions": { sessions }, ...answers });
  render(
    <EventsProvider>
      <History />
    </EventsProvider>,
  );
  TestEventSource.latest.send("state", makeState([makeTask({ id: "T-1", state: "done" })]));
  return calls;
}
const rows = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getByRole("button").textContent);
const choose = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

beforeEach(() => TestEventSource.install());

it("opens for /history", () => {
  expect(matchRoute(routes, "/history")?.route.component).toBe(History);
});

describe("table", () => {
  it("filters by type, status and task, and sorts", async () => {
    show();
    await screen.findByText("loop-1");
    expect(rows()).toEqual(["retry-gate-1", "loop-1"]);
    choose("sort", "duration");
    expect(rows()).toEqual(["loop-1", "retry-gate-1"]);
    choose("type", "loop");
    expect(rows()).toEqual(["loop-1"]);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("(1 of 2)");
    choose("status", "failed");
    expect(screen.getByText("no sessions match the filter")).toBeTruthy();
    choose("type", "");
    expect(rows()).toEqual(["retry-gate-1"]);
    choose("status", "");
    choose("task", "T-1");
    expect(rows()).toEqual(["loop-1"]);
  });

  it("still names a deleted task", async () => {
    show();
    const task = makeTask({ id: "T-2", description: "old work", deleted_at: "2026-12-12T10:00:00Z" });
    TestEventSource.latest.send("state", makeState([], { deleted_tasks: [task] }));
    expect(await screen.findByRole("option", { name: "T-2 · old work" })).toBeTruthy();
  });

  it("names the tasks in the filter and links to them", async () => {
    show();
    const link = await screen.findByRole("link", { name: "T-1" });
    expect(link.getAttribute("href")).toBe("#/task/T-1");
    const options = within(screen.getByLabelText("task")).getAllByRole("option");
    expect(options.map((o) => o.textContent)).toEqual([
      "all",
      "T-1 · rate limit middleware",
      "T-2", // deleted since
    ]);
  });

  it("shows long lists in pages", async () => {
    show(Array.from({ length: PAGE + 3 }, (_, i) => makeSession({ id: `loop-${i}` })));
    await screen.findByText("loop-0");
    expect(rows()).toHaveLength(PAGE);
    fireEvent.click(screen.getByRole("button", { name: "load more (3)" }));
    expect(rows()).toHaveLength(PAGE + 3);
  });

  it("says when there are none", async () => {
    show([]);
    expect(await screen.findByText("no sessions yet")).toBeTruthy();
  });

  it("shows an error", async () => {
    show([], { "GET /api/sessions": refuse(500, "database is locked") });
    expect(await screen.findByText("database is locked")).toBeTruthy();
  });
});

describe("step timeline", () => {
  const STEPS = "GET /api/sessions/loop-1/steps";
  const steps = [
    makeStep({ id: 1, duration_ms: 120_000 }),
    makeStep({ id: 2, step_num: 2, role: "gate", decision: "REJECTED", output: "lint failed" }),
  ];
  async function select() {
    fireEvent.click(await screen.findByRole("button", { name: "loop-1" }));
  }

  it("shows the steps of the selected session and opens their output", async () => {
    show(SESSIONS, { [STEPS]: { steps } });
    await select();
    // Only among the steps: a session is called retry-gate-1.
    const timeline = within(await screen.findByRole("region", { name: "steps" }));
    const gate = await timeline.findByRole("button", { name: /gate/ });
    expect(gate.textContent).toContain("✗ REJECTED");
    expect(gate.querySelector(".badge.alarm")).toBeTruthy();
    expect(screen.getByRole("button", { name: /builder/ }).textContent).toContain("✓ APPROVED2m00s");
    expect(screen.queryByText("lint failed")).toBeNull();
    fireEvent.click(gate);
    expect(screen.getByText("lint failed")).toBeTruthy();
    expect(gate.getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(gate);
    expect(screen.queryByText("lint failed")).toBeNull();
  });

  it("goes away with its session", async () => {
    show(SESSIONS, { [STEPS]: { steps } });
    await select();
    expect(await screen.findByRole("region", { name: "steps" })).toBeTruthy();
    choose("type", "retry-gate");
    expect(screen.queryByRole("region", { name: "steps" })).toBeNull();
  });

  it("says when a step has no output", async () => {
    show(SESSIONS, { [STEPS]: { steps: [makeStep()] } });
    await select();
    fireEvent.click(await screen.findByRole("button", { name: /builder/ }));
    expect(screen.getByText("no output recorded")).toBeTruthy();
  });

  it("says when there are no steps", async () => {
    show(SESSIONS, { [STEPS]: { steps: [] } });
    await select();
    expect(await screen.findByText("no steps recorded")).toBeTruthy();
  });

  it("shows an error", async () => {
    show(SESSIONS, { [STEPS]: refuse(404, "session not found") });
    await select();
    expect(await screen.findByText("session not found")).toBeTruthy();
  });
});

it("polls the sessions, but the steps only while the session runs", async () => {
  vi.useFakeTimers();
  const live = makeSession({ id: "loop-2", status: "running" });
  const calls = show([...SESSIONS, live], {
    "GET /api/sessions/loop-1/steps": { steps: [] },
    "GET /api/sessions/loop-2/steps": { steps: [] },
  });
  const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
  const count = (path: string) => calls.filter((c) => c.path === path).length;
  await wait(0);
  fireEvent.click(screen.getByRole("button", { name: "loop-1" }));
  await wait(POLL_MS);
  expect(count("/api/sessions")).toBe(2);
  expect(count("/api/sessions/loop-1/steps")).toBe(1);
  fireEvent.click(screen.getByRole("button", { name: "loop-2" }));
  await wait(POLL_MS);
  expect(count("/api/sessions/loop-2/steps")).toBe(2);
});
