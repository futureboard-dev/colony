import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { makeState, makeTask } from "../../test/fixtures";
import { makeGroup } from "../running/testData";
import { Hive } from "./Hive";
import css from "./inbox.css?raw";

const hex = (name: RegExp) => screen.getByRole("link", { name }).querySelector(".hex")!;
const ids = () =>
  screen.getAllByRole("link").map((a) => decodeURIComponent(a.getAttribute("href")!.replace(/^#\/\w+\//, "")));

beforeEach(() => void vi.useFakeTimers({ now: Date.parse("2026-12-14T12:00:00Z") }));
afterEach(() => void vi.useRealTimers());

describe("Hive", () => {
  it.each([
    ["done", "done"],
    ["running", "working"],
    ["blocked", "blocked"],
    ["paused", "paused"],
    ["open", "queued"],
    ["needs-fix", "queued"],
  ])("draws a task that is %s as %s", (state, expected) => {
    render(<Hive state={makeState([makeTask({ state })])} />);
    expect(hex(/T-040/).className).toBe(`hex ${expected}`);
  });

  it("blinks only blocked cells and pulses only working ones", () => {
    const animated = [...css.matchAll(/\.hex\.(\w+) \{[^}]*animation: (\w+)/g)];
    expect(animated.map((m) => [m[1], m[2]])).toEqual([
      ["working", "dot"],
      ["blocked", "strobe"],
    ]);
  });

  it("links to the task drawer and names the task for hover and focus", () => {
    render(<Hive state={makeState([makeTask()])} />);
    const cell = screen.getByRole("link", { name: "T-040 · rate limit middleware · queued" });
    expect(cell.getAttribute("href")).toBe("#/task/T-040");
    expect(cell.querySelector(".tip")?.textContent).toBe("T-040 · rate limit middleware");
  });

  it.each([
    ["running", "#/agent/T-040"],
    ["paused", "#/agent/T-040"],
    ["blocked", "#/task/T-040"],
    ["done", "#/task/T-040"],
  ])("opens the agent's pane only while there is an agent: %s", (state, href) => {
    render(<Hive state={makeState([makeTask({ state })])} />);
    expect(screen.getByRole("link").getAttribute("href")).toBe(href);
  });

  it("shows every group's tasks, in creation order", () => {
    const at = (day: number) => ({ created_at: `2026-12-0${day}T00:00:00Z` });
    const tasks = [
      makeTask({ id: "3", group_id: "b", ...at(3) }),
      makeTask({ id: "1", group_id: "a", ...at(1) }),
      makeTask({ id: "2", ...at(2) }),
    ];
    render(<Hive state={makeState(tasks, { groups: [makeGroup({ id: "a" }), makeGroup({ id: "b" })] })} />);
    expect(ids()).toEqual(["1", "2", "3"]);
  });

  it("keeps deleted tasks: shipped ones as shipped, others as deleted", () => {
    const deleted_at = "2026-12-12T09:00:00Z";
    const deleted_tasks = [
      makeTask({ id: "shipped", state: "done", deleted_at }),
      makeTask({ id: "dropped", state: "running", deleted_at }),
    ];
    const { container } = render(<Hive state={makeState([], { deleted_tasks })} />);
    expect(hex(/shipped/).className).toBe("hex done");
    expect(hex(/dropped/).className).toBe("hex deleted");
    expect(screen.getByRole("link", { name: /dropped/ }).getAttribute("href")).toBe("#/task/dropped");
    expect(container.querySelector(".legend")!.textContent).toContain("deleted 1");
  });

  it("leaves out finished and deleted tasks after 30 days, but never live ones", () => {
    const old = { created_at: "2026-10-01T00:00:00Z" };
    const inside = "2026-11-14T12:00:00Z"; // exactly 30 days
    const outside = "2026-11-14T11:59:59Z";
    const live = ["open", "running", "blocked", "paused"];
    const tasks = [
      ...live.map((state) => makeTask({ id: state, state, ...old })),
      makeTask({ id: "recent", state: "done", ...old, updated_at: inside }),
      makeTask({ id: "stale", state: "done", ...old, updated_at: outside }),
    ];
    const deleted_tasks = [
      makeTask({ id: "deleted-recent", ...old, deleted_at: inside }),
      makeTask({ id: "deleted-stale", ...old, deleted_at: outside }),
    ];
    render(<Hive state={makeState(tasks, { deleted_tasks })} />);
    expect(ids()).toEqual([...live, "recent", "deleted-recent"]);
  });

  it("shows every task when there is no group, eight to a row", () => {
    const tasks = Array.from({ length: 9 }, (_, i) => makeTask({ id: `${i}` }));
    const { container } = render(<Hive state={makeState(tasks)} />);
    const rows = [...container.querySelectorAll(".row")];
    expect(rows.map((r) => r.children.length)).toEqual([8, 1]);
  });

  it("counts each state, and paused only if there is one", () => {
    const states = ["done", "done", "running", "blocked", "open"];
    const tasks = states.map((state, i) => makeTask({ id: `${i}`, state }));
    const { container, rerender } = render(<Hive state={makeState(tasks)} />);
    const legend = () =>
      [...container.querySelectorAll(".legend > span")].map((s) => s.textContent);
    expect(legend()).toEqual(["■ shipped 2", "■ working 1", "■ blocked 1", "■ queued 1"]);
    rerender(<Hive state={makeState([makeTask({ state: "paused" })])} />);
    expect(legend()).toContain("■ paused 1");
  });
});
