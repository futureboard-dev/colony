import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EventsProvider } from "../../app/events";
import type { Task } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { blockedTask, makeState, makeTask } from "../../test/fixtures";
import { makeJob } from "../specs/testData";
import { NeedsYou } from "./NeedsYou";
import { SKIPPED_KEY } from "./skipped";
import { refuse, stubApi } from "./testApi";

const FIX = "POST /api/tasks/T-039/fix";
const DIAGNOSIS = "GET /api/tasks/T-039/diagnosis";
const blocked = makeTask({
  ...blockedTask,
  last_feedback: 'Gate "go" failed: lint failed: exit status 1.',
  updated_at: "2026-12-12T09:31:02Z",
});
const later = "2026-12-12T09:40:00Z";

const show = (...tasks: Task[]) => {
  const view = render(<NeedsYou state={makeState(tasks)} />, { wrapper: EventsProvider });
  return {
    update: (...next: Task[]) => view.rerender(<NeedsYou state={makeState(next)} />),
    unmount: view.unmount,
  };
};
const card = () => document.getElementById("task-T-039")!;
const press = (key: string, target: Element = card(), init = {}) =>
  fireEvent.keyDown(target, { key, ...init });
const button = (name: RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });

beforeEach(() => {
  sessionStorage.clear();
  TestEventSource.install();
});

describe("blocked card", () => {
  it("shows the task, and can be focused by the panic strip", () => {
    show(blocked);
    expect(screen.getByRole("heading").textContent).toContain("needs you (1)");
    expect(card().textContent).toContain("✗ BLOCKED");
    expect(card().textContent).toContain("token store migration");
    expect(card().textContent).toContain("gate:lint · cycle 3");
    expect(card().tabIndex).toBe(-1);
    expect(within(card()).getByRole("link").getAttribute("href")).toBe("#/task/T-039");
  });

  it.each([
    ["a click", () => fireEvent.click(button(/^f · requeue fix/))],
    ["the f key", () => press("f")],
  ])("requeues it on %s", async (_, trigger) => {
    const calls = stubApi({ [FIX]: {} });
    show(blocked);
    trigger();
    await screen.findByText(/back in the queue/);
    expect(calls).toEqual([
      { method: "POST", path: "/api/tasks/T-039/fix", body: { mode: "retry" } },
    ]);
  });

  it("sends once, and unlocks when the task is blocked again", async () => {
    const calls = stubApi({ [FIX]: {} });
    const { update } = show(blocked);
    press("f");
    press("f");
    await screen.findByText(/back in the queue/);
    press("f");
    expect(calls).toHaveLength(1);
    expect(button(/^f/).disabled).toBe(true);
    update({ ...blocked, updated_at: later });
    expect(button(/^f/).disabled).toBe(false);
    expect(screen.queryByText(/back in the queue/)).toBeNull();
  });

  it("sends a hint", async () => {
    const calls = stubApi({ [FIX]: {} });
    show(blocked);
    expect(press("t"), "the t is not typed into the field").toBe(false);
    const input = screen.getByLabelText("Hint");
    expect(document.activeElement).toBe(input);
    expect(button(/send/).disabled).toBe(true);
    fireEvent.change(input, { target: { value: "  log the rollback error " } });
    fireEvent.submit(input);
    await screen.findByText(/back in the queue/);
    expect(calls[0]?.body).toEqual({ mode: "hint", hint: "log the rollback error" });
    expect(screen.queryByLabelText("Hint")).toBeNull();
  });

  it("ignores shortcuts while typing, and returns to the card on escape", () => {
    const calls = stubApi();
    show(blocked);
    fireEvent.click(button(/^t/));
    const input = screen.getByLabelText("Hint");
    for (const key of ["f", "e", "s"]) press(key, input);
    expect(calls).toEqual([]);
    expect(screen.getByLabelText("Hint")).toBe(input);
    press("Escape", input);
    expect(screen.queryByLabelText("Hint")).toBeNull();
    expect(document.activeElement).toBe(card());
  });

  it("leaves browser shortcuts alone", () => {
    const calls = stubApi();
    show(blocked);
    press("f", card(), { metaKey: true });
    press("t", card(), { ctrlKey: true });
    expect(calls).toEqual([]);
    expect(screen.queryByLabelText("Hint")).toBeNull();
  });

  it("escalates to the chosen tool and model", async () => {
    const calls = stubApi({ [FIX]: {}, "GET /api/tools": { tools: ["claude", "codex"] } });
    show({ ...blocked, block_tool: "codex" });
    press("e");
    const tool = await screen.findByLabelText<HTMLSelectElement>("tool");
    expect(tool.value).toBe("codex");
    expect([...tool.options].map((o) => o.value)).toEqual(["claude", "codex"]);
    fireEvent.change(tool, { target: { value: "claude" } });
    fireEvent.change(screen.getByLabelText("model"), { target: { value: " opus " } });
    fireEvent.click(button(/↵ escalate/));
    await screen.findByText(/back in the queue/);
    expect(calls.at(-1)).toEqual({
      method: "POST",
      path: "/api/tasks/T-039/fix",
      body: { mode: "escalate", tool: "claude", model: "opus" },
    });
  });

  it.each([
    ["no tool is installed", { tools: [] }, "no agent tool is installed"],
    ["the list fails", refuse(500, "list tools: boom"), "list tools: boom"],
  ])("says so when %s", async (_, answer, message) => {
    stubApi({ "GET /api/tools": answer });
    show(blocked);
    press("e");
    expect(await screen.findByText(message)).toBeTruthy();
  });

  it("shows why an action was refused, and allows another try", async () => {
    stubApi({ [FIX]: refuse(409, "task T-039 is running, not blocked") });
    show(blocked);
    press("f");
    expect(await screen.findByText("task T-039 is running, not blocked")).toBeTruthy();
    await waitFor(() => expect(button(/^f/).disabled).toBe(false));
  });
});

describe("retry review", () => {
  const built = { ...blocked, branch: "agent/t-039" };
  const job = makeJob({ cmd: "loop retry-review", argv: ["loop", "retry-review", "T-039"] });
  const start = "POST /api/jobs";
  const get = "GET /api/jobs/j1";
  const send = (data: unknown) => TestEventSource.latest.send("job", data);

  it.each([
    ["a click", () => fireEvent.click(button(/^v · retry review/))],
    ["the v key", () => press("v")],
  ])("runs on %s, and locks the card until it ends", async (_, trigger) => {
    const calls = stubApi({ [start]: job, [get]: job });
    show(built);
    trigger();
    await screen.findByText("colony loop retry-review T-039");
    expect(calls[0]).toEqual({
      method: "POST",
      path: "/api/jobs",
      body: { cmd: "loop retry-review", args: ["T-039"] },
    });
    send({ id: "j1", line: "retrying review", seq: 1 });
    expect(screen.getByText("retrying review")).toBeTruthy();
    press("f");
    press("v");
    expect(calls.filter((c) => c.method === "POST")).toHaveLength(1);
    send({ id: "j1", exit_code: 0, error: "" });
    expect(screen.getByText(/^review finished/)).toBeTruthy();
    expect(button(/^f/).disabled).toBe(false);
  });

  it("shows a failure and why it was refused", async () => {
    stubApi({ [start]: job, [get]: job });
    show(built);
    press("v");
    await screen.findByText("colony loop retry-review T-039");
    send({ id: "j1", exit_code: 1, error: "exit status 1" });
    expect(screen.getByText(/^failed: exit status 1/)).toBeTruthy();
    stubApi({ [start]: refuse(409, "the loop is already running") });
    press("v");
    expect(await screen.findByText("the loop is already running")).toBeTruthy();
  });

  it("is still followed after leaving the inbox, but only while it runs", async () => {
    stubApi({ [start]: job, [get]: job });
    const first = show(built);
    press("v");
    await screen.findByText("colony loop retry-review T-039");
    first.unmount();
    const second = show(built);
    await screen.findByText("colony loop retry-review T-039");
    expect(button(/^f/).disabled).toBe(true);
    second.unmount();
    const calls = stubApi({ [get]: { ...job, running: false, exit_code: 0 } });
    show(built);
    await waitFor(() => expect(calls).toHaveLength(1));
    await act(async () => {});
    expect(screen.queryByText(/^review finished/)).toBeNull();
  });

  it("is not offered for a task that was never built", () => {
    show(blocked);
    expect(screen.queryByRole("button", { name: /retry review/ })).toBeNull();
  });
});

describe("diagnosis", () => {
  it("comes from the stored feedback without a request", () => {
    const calls = stubApi();
    const last_feedback = "lint failed: x\n\nLikely cause: A gate failed.\nNext step: Fix it.";
    show({ ...blocked, last_feedback });
    const text = card().textContent!;
    expect(text.indexOf("# diagnosis")).toBeLessThan(text.indexOf("A gate failed."));
    expect(text.indexOf("# proposed")).toBeLessThan(text.indexOf("Fix it."));
    expect(screen.getByText("lint failed: x")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "run diagnosis" })).toBeNull();
    expect(calls).toEqual([]);
  });

  it("is requested on demand", async () => {
    stubApi({
      [DIAGNOSIS]: { cause: "A gate failed.", next_step: "Fix it.", fixed: false, change: "", error: "" },
    });
    show(blocked);
    expect(screen.queryByText("# proposed")).toBeNull();
    fireEvent.click(button(/run diagnosis/));
    expect(await screen.findByText("A gate failed.")).toBeTruthy();
    expect(screen.getByText("Fix it.")).toBeTruthy();
    expect(screen.getByText(blocked.last_feedback), "keeps the output").toBeTruthy();
  });

  it("survives the change its own attempt makes to the task", async () => {
    let answer = (_: unknown) => {};
    stubApi({ [DIAGNOSIS]: new Promise((resolve) => (answer = resolve)) });
    const { update } = show(blocked);
    fireEvent.click(button(/run diagnosis/));
    update({ ...blocked, block_attempts: 1, updated_at: later });
    expect(button(/diagnosing/).disabled).toBe(true);
    await act(async () =>
      answer({ cause: "", next_step: "", fixed: true, change: "modified a.go", error: "" }),
    );
    expect(await screen.findByText("fixed: modified a.go")).toBeTruthy();
  });

  it("shows an error", async () => {
    stubApi({ [DIAGNOSIS]: refuse(500, "another database") });
    show(blocked);
    fireEvent.click(button(/run diagnosis/));
    expect(await screen.findByText("another database")).toBeTruthy();
  });
});

describe("skip", () => {
  it("hides the card without a request, also after a reload", () => {
    const calls = stubApi();
    const { unmount } = show(blocked);
    press("s");
    expect(card()).toBeNull();
    expect(screen.getByRole("heading").textContent).toContain("(0)");
    unmount();
    show(blocked);
    expect(card()).toBeNull();
    expect(calls).toEqual([]);
  });

  it("ends when the task changes", () => {
    const { update } = show(blocked);
    fireEvent.click(button(/^s · skip/));
    update({ ...blocked, updated_at: later });
    expect(card()).not.toBeNull();
  });

  it("only affects that task", () => {
    show(blocked, { ...blocked, id: "T-041" });
    press("s");
    expect(document.getElementById("task-T-041")).not.toBeNull();
  });

  it.each(["not json", "null", "3"])("ignores a broken store: %s", (stored) => {
    sessionStorage.setItem(SKIPPED_KEY, stored);
    show(blocked);
    expect(card()).not.toBeNull();
  });
});

describe("ready card", () => {
  const ready = (id: string, updated_at: string, pull: number) =>
    makeTask({ id, updated_at, state: "done", pr_url: `https://example.com/o/r/pull/${pull}` });

  it("lists tasks with a pull request after the blocked ones, newest first", () => {
    show(
      ready("T-001", "2026-12-12T08:00:00Z", 81),
      ready("T-002", later, 82),
      makeTask({ id: "T-003", state: "done" }),
      blocked,
    );
    expect(screen.getAllByRole("article").map((a) => a.id)).toEqual([
      "task-T-039",
      "task-T-002",
      "task-T-001",
    ]);
    expect(screen.getByText("#82")).toBeTruthy();
  });

  it("opens the pull request with the link or the d key", () => {
    show(ready("T-002", later, 82));
    const link = screen.getByRole<HTMLAnchorElement>("link", { name: /review diff/ });
    expect(link.href).toBe("https://example.com/o/r/pull/82");
    expect(link.target).toBe("_blank");
    const opened = vi.fn((event: Event) => event.preventDefault());
    link.addEventListener("click", opened);
    const article = screen.getByRole("article");
    press("f", article);
    expect(opened).not.toHaveBeenCalled();
    press("d", article);
    expect(opened).toHaveBeenCalledOnce();
  });
});

it("says when nothing needs the user", () => {
  show(makeTask());
  expect(screen.getByText("nothing needs you")).toBeTruthy();
});
