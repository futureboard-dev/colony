import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { EventsProvider } from "../../app/events";
import { matchRoute } from "../../app/router";
import { routes } from "../../app/routes";
import type { Session, State } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { makeState, makeTask } from "../../test/fixtures";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { Running } from "./Running";
import runningCss from "./running.css?raw";
import { makeGroup, makeRun } from "./testData";

const TASKS = [
  makeTask({ id: "T-1", state: "done", group_id: "g1" }),
  makeTask({ id: "T-2", state: "running", group_id: "g1", depends_on: ["T-1"] }),
  makeTask({ id: "T-3", state: "blocked", group_id: "g1", depends_on: ["T-1"] }),
  makeTask({ id: "T-4", state: "paused", group_id: "g1" }),
  makeTask({ id: "T-5", state: "needs-fix", group_id: "g1", depends_on: ["T-2", "T-3"] }),
];
const STATE = makeState(TASKS, { groups: [makeGroup()] });
const ANSWERS: Answers = {
  "GET /api/runs": { runs: [] },
  "GET /api/sessions": { sessions: [] },
  "GET /api/loop/args": { args: ["loop", "--parallel", "2"] },
};
const session = (id: string, task_id: string): Session => ({
  id,
  type: "loop",
  mission_name: `loop-${id}`,
  task_id,
  status: "running",
  started_at: new Date(Date.now() - 60_000).toISOString(),
  finished_at: null,
});

function show(state: State, answers: Answers = {}, group?: string) {
  const calls = stubApi({ ...ANSWERS, ...answers });
  const view = render(
    <EventsProvider>
      <Running params={{ group }} onClose={() => {}} />
    </EventsProvider>,
  );
  TestEventSource.latest.send("state", state);
  return { calls, ...view };
}
const posts = (calls: { method: string; path: string; body?: unknown }[]) =>
  calls.filter((c) => c.method === "POST");

beforeEach(() => TestEventSource.install());

it.each(["/running", "/running/g1"])("opens for %s", (path) => {
  expect(matchRoute(routes, path)?.route.component).toBe(Running);
});

describe("graph", () => {
  it("colours the tasks by state and links to the agent or the task", async () => {
    show(STATE);
    const graph = await screen.findByRole("group", { name: "dependency graph" });
    const nodes = [...graph.querySelectorAll("a")].map((a) => [
      a.getAttribute("class"),
      a.getAttribute("href"),
    ]);
    expect(nodes).toEqual([
      ["node done", "#/task/T-1"],
      ["node working", "#/agent/T-2"],
      ["node blocked", "#/task/T-3"],
      ["node paused", "#/agent/T-4"],
      ["node queued", "#/task/T-5"],
    ]);
    expect(graph.querySelectorAll(".edge")).toHaveLength(4);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toContain("rate-limiting (1/5 done)");
  });

  it("pulses only working nodes, and blinks only blocked ones", () => {
    const animated = [...runningCss.matchAll(/([^{}]+)\{[^}]*animation: (\w+)/g)].map((m) => [
      m[1]!.replace(/\/\*.*\*\//s, "").trim().split(/,\s*/),
      m[2],
    ]);
    expect(animated).toEqual([
      [[".graph .working .box", ".graph .working .label"], "dot"],
      [[".graph .blocked .box", ".graph .blocked .label"], "strobe"],
    ]);
  });
});

describe("lanes", () => {
  it("shows only the agents of the group", async () => {
    const { calls } = show(STATE, {
      "GET /api/sessions": { sessions: [session("mine", "T-2"), session("other", "T-9")] },
      "GET /api/sessions/mine/steps": { steps: [] },
    });
    const lane = await screen.findByRole("link", { name: /mine/ });
    expect(lane.getAttribute("href")).toBe("#/agent/T-2");
    expect(lane.textContent).toContain("T-2 · building");
    expect(screen.queryByText("other")).toBeNull();
    expect(calls.some((c) => c.path.includes("/other/"))).toBe(false);
  });

  it("says when there are none, or why they are missing", async () => {
    const { unmount } = show(STATE);
    expect(await screen.findByText(/no agent worked on this/)).toBeTruthy();
    unmount();
    show(STATE, { "GET /api/sessions": refuse(500, "database is locked") });
    expect(await screen.findByText("database is locked")).toBeTruthy();
  });

  it("is all a run has", async () => {
    const run = makeRun({ status: "complete", finished_at: "2026-12-12T07:20:00Z" });
    const { container } = show(STATE, { "GET /api/runs": { runs: [run] } }, "craft-1");
    expect(await screen.findByText("complete · 20m00s")).toBeTruthy();
    expect(container.querySelector(".lane .build")?.textContent).toMatch(/^█+$/);
    expect(screen.queryByRole("group", { name: "dependency graph" })).toBeNull();
  });
});

describe("picker", () => {
  it("starts at the latest activity and goes to the chosen one", async () => {
    const run = makeRun({ started_at: "2026-12-12T09:00:00Z" });
    show(STATE, { "GET /api/runs": { runs: [run] } });
    const picker = await screen.findByLabelText<HTMLSelectElement>("group");
    expect(picker.value).toBe("craft-1");
    expect(within(picker).getAllByRole("option").map((o) => o.textContent)).toEqual([
      "rate-limiting (1/5 done)",
      "craft · 1 (running)",
    ]);
    fireEvent.change(picker, { target: { value: "g1" } });
    await waitFor(() => expect(window.location.hash).toBe("#/running/g1"));
  });

  it("says when there is nothing, or nothing by that name", async () => {
    const { unmount } = show(makeState());
    expect(await screen.findByText(/nothing queued/)).toBeTruthy();
    unmount();
    show(STATE, {}, "gone");
    expect(await screen.findByText("there is no group or run gone")).toBeTruthy();
  });

  it("shows the groups even if the runs cannot be loaded", async () => {
    show(STATE, { "GET /api/runs": refuse(500, "no such table") });
    expect(await screen.findByText("no such table")).toBeTruthy();
    expect(screen.getByLabelText("group")).toBeTruthy();
  });
});

describe("loop controls", () => {
  const idle: State = { ...STATE, loop: { label: "idle", pid: 0 } };

  it("stops or kills a running loop", async () => {
    const { calls } = show(STATE, { "POST /api/loop/stop": {}, "POST /api/loop/kill": {} });
    fireEvent.click(screen.getByRole("button", { name: "s · stop after current" }));
    expect(await screen.findByText("stopping after the current task")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "K · kill" }));
    expect(await screen.findByText("kill signal sent")).toBeTruthy();
    expect(posts(calls).map((c) => c.path)).toEqual(["/api/loop/stop", "/api/loop/kill"]);
    expect(screen.queryByRole("button", { name: /start/ })).toBeNull();
  });

  it("starts an idle loop with the last arguments", async () => {
    const { calls } = show(idle, { "POST /api/loop/start": { argv: [] } });
    expect(await screen.findByText("colony loop --parallel 2")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "l · start with last args" }));
    expect(await screen.findByText("start requested")).toBeTruthy();
    expect(posts(calls)).toEqual([
      { method: "POST", path: "/api/loop/start", body: { fields: { parallel: "2" } } },
    ]);
    expect(screen.queryByRole("button", { name: /kill/ })).toBeNull();
  });

  it("does not start without knowing the last arguments", async () => {
    show(idle, { "GET /api/loop/args": refuse(500, "internal error") });
    expect(await screen.findByText("internal error")).toBeTruthy();
    const start = screen.getByRole<HTMLButtonElement>("button", { name: /start/ });
    expect(start.disabled).toBe(true);
  });

  it("shows why an action failed", async () => {
    show(STATE, { "POST /api/loop/kill": refuse(409, "no loop.pid file") });
    fireEvent.click(screen.getByRole("button", { name: "K · kill" }));
    expect(await screen.findByText("no loop.pid file")).toBeTruthy();
  });

  it("has shortcuts, but k alone does not kill", async () => {
    const { calls } = show(STATE, { "POST /api/loop/stop": {} });
    fireEvent.keyDown(document.body, { key: "k" });
    fireEvent.keyDown(document.body, { key: "s" });
    await screen.findByText("stopping after the current task");
    expect(posts(calls).map((c) => c.path)).toEqual(["/api/loop/stop"]);
  });
});
