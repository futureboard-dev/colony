import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Group } from "../../app/types";
import { makeState, makeTask } from "../../test/fixtures";
import { Hive } from "./Hive";
import css from "./inbox.css?raw";

const group = (id: string, updated_at: string | null = null): Group => ({
  id,
  name: `group ${id}`,
  epic_branch: "",
  base_branch: "main",
  lang: "go",
  state: "open",
  pr_url: "",
  created_at: "2026-12-01T00:00:00Z",
  updated_at,
});
const hex = (name: RegExp) => screen.getByRole("link", { name }).querySelector(".hex")!;
const ids = () =>
  screen.getAllByRole("link").map((a) => decodeURIComponent(a.getAttribute("href")!.slice(7)));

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
      ["blocked", "panic"],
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

  it("shows the most recently active group, in creation order", () => {
    const old = makeTask({ id: "old", group_id: "a", updated_at: "2026-12-02T00:00:00Z" });
    const second = makeTask({ id: "2", group_id: "b", created_at: "2026-12-04T00:00:00Z" });
    const first = makeTask({
      id: "1",
      group_id: "b",
      created_at: "2026-12-03T00:00:00Z",
      updated_at: "2026-12-05T00:00:00Z",
    });
    const groups = [group("a"), group("b"), group("empty", "2026-12-09T00:00:00Z")];
    render(<Hive state={makeState([second, old, first], { groups })} />);
    expect(ids()).toEqual(["1", "2"]);
    expect(screen.getByRole("heading").textContent).toContain("hive · group b");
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
