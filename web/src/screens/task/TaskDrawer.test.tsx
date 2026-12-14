import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EventsProvider } from "../../app/events";
import { matchRoute } from "../../app/router";
import { routes } from "../../app/routes";
import type { Task } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { makeState, makeTask } from "../../test/fixtures";
import { makeSession } from "../history/testData";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { makeGroup } from "../running/testData";
import { TaskDrawer } from "./TaskDrawer";

const URL = "/api/tasks/T-040";

async function show(task: Partial<Task> = {}, answers: Answers = {}) {
  const table: Answers = {
    [`GET ${URL}`]: { task: makeTask(task), sessions: [makeSession()] },
    ...answers,
  };
  const calls = stubApi(table);
  const onClose = vi.fn();
  render(
    <EventsProvider>
      <TaskDrawer params={{ id: "T-040" }} onClose={onClose} />
    </EventsProvider>,
  );
  await screen.findByRole("heading", { level: 1 });
  return { onClose, table, writes: () => calls.filter((c) => c.method !== "GET") };
}
const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
const press = (key: string) => fireEvent.keyDown(document.body, { key });

beforeEach(() => TestEventSource.install());

it("is an overlay at /task/<id>", () => {
  const route = matchRoute(routes, "/task/T-040")?.route;
  expect(route?.component).toBe(TaskDrawer);
  expect(route?.overlay).toBe(true);
});

describe("content", () => {
  it("shows what is known about the task", async () => {
    await show({
      state: "blocked",
      cycle_count: 3,
      group_id: "g1",
      depends_on: ["T-038"],
      gate_overrides: ["format"],
      pr_url: "https://example.com/pull/88",
      last_feedback: "\u001b[31mlint failed\u001b[0m",
      review_feedback: "name it better",
    });
    TestEventSource.latest.send("state", makeState([], { groups: [makeGroup()] }));
    await screen.findByRole("link", { name: "rate-limiting" });
    const link = (name: string) => screen.getByRole("link", { name }).getAttribute("href");
    expect(link("rate-limiting")).toBe("#/running/g1");
    expect(link("T-038")).toBe("#/task/T-038");
    expect(link("#88")).toBe("https://example.com/pull/88");
    const region = (name: string) => screen.getByRole("region", { name }).textContent;
    expect(region("metadata")).toContain("cycles3");
    expect(region("metadata")).toContain("skips gatesformat");
    expect(region("metadata")).not.toContain("hint");
    expect(region("description")).toContain("rate limit middleware");
    expect(screen.getByText("lint failed")).toBeTruthy();
    expect(region("review feedback")).toContain("name it better");
    expect(region("sessions")).toContain("✓ completed");
    expect(screen.getByText("✗ blocked")).toBeTruthy();
  });

  it("follows changes made elsewhere", async () => {
    const { table } = await show();
    table[`GET ${URL}`] = { task: makeTask({ state: "running" }), sessions: [] };
    TestEventSource.latest.send("state", makeState());
    expect(await screen.findByText("● running")).toBeTruthy();
    expect(screen.getByText("no sessions yet")).toBeTruthy();
  });

  it("says when the task does not exist", async () => {
    stubApi({ [`GET ${URL}`]: refuse(404, "task not found") });
    render(
      <EventsProvider>
        <TaskDrawer params={{ id: "T-040" }} onClose={() => {}} />
      </EventsProvider>,
    );
    expect(await screen.findByText("task not found")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /retry/ })).toBeNull();
  });
});

describe("actions", () => {
  it.each([
    ["r · retry", "r", "retry"],
    ["b · block", "b", "block"],
    ["d · mark done", "d", "done"],
  ])("%s calls its endpoint, by click and by key", async (name, key, action) => {
    const { writes } = await show({ state: "needs-fix" }, { [`POST ${URL}/${action}`]: {} });
    const call = { method: "POST", path: `${URL}/${action}` };
    fireEvent.click(button(name));
    expect(writes()).toEqual([call]);
    await waitFor(() => expect(button(name).disabled).toBe(false));
    press(key);
    expect(writes()).toEqual([call, call]);
    await waitFor(() => expect(button(name).disabled).toBe(false));
  });

  it.each([
    ["open", "r · retry", "r"],
    ["blocked", "b · block", "b"],
    ["done", "d · mark done", "d"],
  ])("does not offer an %s task what it already is", async (state, name, key) => {
    const { writes } = await show({ state });
    expect(button(name).disabled).toBe(true);
    press(key);
    expect(writes()).toEqual([]);
  });

  it("shows the new state, or why it failed", async () => {
    const { table } = await show({}, { [`POST ${URL}/done`]: refuse(500, "database is locked") });
    fireEvent.click(button("d · mark done"));
    expect(await screen.findByText("database is locked")).toBeTruthy();
    table[`POST ${URL}/done`] = {};
    table[`GET ${URL}`] = { task: makeTask({ state: "done" }), sessions: [] };
    fireEvent.click(button("d · mark done"));
    expect(await screen.findByText("✓ done")).toBeTruthy();
    expect(screen.queryByText("database is locked")).toBeNull();
  });
});

describe("delete", () => {
  it("shows a deleted task without actions", async () => {
    const { writes } = await show({ state: "blocked", deleted_at: "2026-12-12T09:00:00Z" });
    expect(screen.getByText(/blocked · deleted/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /retry|block|mark done|delete/ })).toBeNull();
    press("r");
    expect(writes()).toEqual([]);
  });

  it("asks in the page first, and closes when it is done", async () => {
    const confirm = vi.fn();
    vi.stubGlobal("confirm", confirm);
    const { writes, onClose } = await show(
      { branch: "agent/x" },
      { [`DELETE ${URL}`]: { warning: "" } },
    );
    fireEvent.click(button("x · delete…"));
    const question = screen.getByRole("group", { name: "Confirm delete" });
    expect(question.textContent).toContain("the branch agent/x");
    expect(document.activeElement).toBe(button("n · keep"));
    expect(writes()).toEqual([]);
    fireEvent.click(within(question).getByRole("button", { name: "y · delete" }));
    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(writes()).toEqual([{ method: "DELETE", path: URL }]);
    expect(confirm).not.toHaveBeenCalled();
  });

  it.each(["n", "Escape"])("keeps the task on %s", async (key) => {
    const { writes, onClose } = await show();
    press("x");
    press(key);
    expect(screen.queryByRole("group", { name: "Confirm delete" })).toBeNull();
    expect(button("x · delete…")).toBeTruthy();
    press("y"); // means nothing now
    expect(writes()).toEqual([]);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("stays open to show a cleanup warning", async () => {
    const { onClose } = await show({}, { [`DELETE ${URL}`]: { warning: "worktree is dirty" } });
    press("x");
    press("y");
    expect(await screen.findByText(/worktree is dirty/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /retry/ })).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
  });
});

describe("closing", () => {
  it("closes by button and by esc", async () => {
    const { onClose } = await show();
    fireEvent.click(button("esc · close"));
    press("Escape");
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("takes the focus", async () => {
    await show();
    expect(document.activeElement).toBe(screen.getByRole("dialog"));
  });
});
