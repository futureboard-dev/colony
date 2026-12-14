import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EventsProvider } from "../../app/events";
import { matchRoute } from "../../app/router";
import { routes } from "../../app/routes";
import { Shell } from "../../app/Shell";
import type { Task } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { makeState, makeTask } from "../../test/fixtures";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { AgentPane } from "./AgentPane";
import css from "./agents.css?raw";
import { agentHref, openAgent } from "./openAgent";
import { AGENT_LOG_LIMIT } from "./useAgentLog";

const ID = "T-040";
const LOG = `GET /api/agents/${ID}/log`;
const STOP = `/api/tasks/${ID}/stop`;
const CONTINUE = `/api/tasks/${ID}/continue`;

const replay = (lines: string[], last_seq = lines.length) => ({ task: ID, lines, last_seq });
const sendState = (task: Partial<Task>) =>
  TestEventSource.latest.send("state", makeState([makeTask(task)]));
const sendLine = (seq: number, line: string, task = ID) =>
  TestEventSource.latest.send("agent", { task, line, seq });

async function show(task: Partial<Task> = { state: "running" }, answers: Answers = {}) {
  const table: Answers = {
    [LOG]: replay(["compiling"]),
    "GET /api/agents": { agents: [] },
    [`POST ${STOP}`]: {},
    [`POST ${CONTINUE}`]: {},
    ...answers,
  };
  const calls = stubApi(table);
  const onClose = vi.fn();
  const view = render(
    <EventsProvider>
      <AgentPane params={{ id: ID }} onClose={onClose} />
    </EventsProvider>,
  );
  TestEventSource.latest.open();
  sendState(task);
  await act(async () => {}); // lets the requests finish
  return { ...view, table, calls, onClose, posts: () => calls.filter((c) => c.method === "POST") };
}

const output = () => screen.getByRole("log", { name: "agent output" });
const rows = () => [...output().querySelectorAll(".line")].map((row) => row.getAttribute("title"));
const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
const input = () => screen.getByRole<HTMLInputElement>("textbox", { name: "Message to the agent" });
const press = (key: string, target: Element = document.body) => fireEvent.keyDown(target, { key });

beforeEach(() => TestEventSource.install());

describe("opening", () => {
  it("is an overlay at /agent/<task>", () => {
    const route = matchRoute(routes, `/agent/${ID}`)?.route;
    expect(route?.component).toBe(AgentPane);
    expect(route?.overlay).toBe(true);
  });

  it("has a link and a helper, which escape the id", () => {
    expect(agentHref("a/b")).toBe("#/agent/a%2Fb");
    openAgent("a/b");
    expect(window.location.hash).toBe("#/agent/a%2Fb");
  });
});

describe("log", () => {
  it("shows the replay, then only the lines of its own task", async () => {
    await show();
    sendLine(2, "mine");
    sendLine(2, "another agent's", "T-041");
    expect(rows()).toEqual(["compiling", "mine"]);
  });

  it("joins lines that arrive during the replay without gap or repeat", async () => {
    let answer: (body: unknown) => void = () => {};
    await show(undefined, { [LOG]: new Promise((resolve) => (answer = resolve)) });
    sendLine(2, "two");
    sendLine(3, "three");
    sendLine(1, "another agent's", "T-041");
    expect(rows()).toEqual([]);
    await act(async () => answer(replay(["one", "two"])));
    await waitFor(() => expect(rows()).toEqual(["one", "two", "three"]));
  });

  it("loads the log again after the connection was lost", async () => {
    const { table } = await show();
    table[LOG] = replay(["compiling", "missed"]);
    TestEventSource.latest.fail("lost");
    expect(rows()).toEqual(["compiling"]);
    TestEventSource.latest.open();
    await waitFor(() => expect(rows()).toEqual(["compiling", "missed"]));
    sendLine(3, "next");
    expect(rows()).toEqual(["compiling", "missed", "next"]);
  });

  it("drops the oldest lines beyond the limit", async () => {
    const lines = Array.from({ length: AGENT_LOG_LIMIT }, (_, i) => `line ${i + 1}`);
    await show(undefined, { [LOG]: replay(lines) });
    sendLine(AGENT_LOG_LIMIT + 1, "newest");
    expect(rows()).toHaveLength(AGENT_LOG_LIMIT);
    expect(rows()[0]).toBe("line 2");
    expect(rows().at(-1)).toBe("newest");
  });

  it("uses the rows of the log tail, without blank ones", async () => {
    await show(undefined, { [LOG]: replay(["\u001b[31mgate:lint failed\u001b[0m", "  "]) });
    expect(rows()).toEqual(["gate:lint failed"]);
    expect(output().querySelector(".alarm")?.textContent).toBe("gate  ");
  });

  it("says when there is no output, or why it is missing", async () => {
    const { unmount } = await show(undefined, { [LOG]: replay([]) });
    expect(screen.getByText("no output from this agent yet")).toBeTruthy();
    unmount();
    await show(undefined, { [LOG]: refuse(404, "task not found") });
    expect(screen.getByRole("status").textContent).toBe("task not found");
  });
});

describe("follow", () => {
  it("scrolls to new lines until f or the button turns it off", async () => {
    await show();
    let height = 500;
    Object.defineProperty(output(), "scrollHeight", { get: () => height });
    sendLine(2, "two");
    expect(output().scrollTop).toBe(500);

    press("f");
    expect(button("f · follow").getAttribute("aria-pressed")).toBe("false");
    height = 600;
    sendLine(3, "three");
    expect(output().scrollTop).toBe(500);

    fireEvent.click(button("f · follow"));
    expect(button("f · follow").getAttribute("aria-pressed")).toBe("true");
    expect(output().scrollTop).toBe(600);
  });
});

describe("header", () => {
  it("names the task, pulses, and counts the time while it runs", async () => {
    const started_at = new Date(Date.now() - 125_000).toISOString();
    const { container } = await show(undefined, {
      "GET /api/agents": { agents: [{ task: "T-041", started_at: null }, { task: ID, started_at }] },
    });
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      "T-040 · rate limit middleware",
    );
    expect(container.querySelector(".working .dot")).toBeTruthy();
    expect(container.querySelector(".elapsed")?.textContent).toMatch(/^2m0[5-9]s$/);
    sendState({ state: "done" });
    expect(container.querySelector(".dot")).toBeNull();
    expect(container.querySelector(".elapsed")).toBeNull();
    expect(container.querySelector(".done")?.textContent).toBe("● done");
  });

  it("shows no time before the session is known", async () => {
    const { container } = await show(undefined, {
      "GET /api/agents": { agents: [{ task: ID, started_at: null }] },
    });
    expect(container.querySelector(".elapsed")).toBeNull();
  });
});

describe("stop", () => {
  it.each([
    ["the button", () => fireEvent.click(button("esc · stop"))],
    ["esc", () => press("Escape")],
  ])("by %s asks once, and waits until the task is paused", async (_, stop) => {
    const { posts, onClose } = await show();
    stop();
    expect(button("stopping…").disabled).toBe(true);
    await act(async () => {});
    press("Escape"); // impatient
    sendState({ state: "running", cycle_count: 1 });
    expect(button("stopping…")).toBeTruthy();
    expect(posts()).toEqual([{ method: "POST", path: STOP }]);
    sendState({ state: "paused" });
    expect(screen.queryByRole("button", { name: /stop/ })).toBeNull();
    expect(screen.getByText("‖ paused")).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("shows why it failed and can be tried again", async () => {
    await show(undefined, { [`POST ${STOP}`]: refuse(409, "task is done, not running") });
    fireEvent.click(button("esc · stop"));
    expect(await screen.findByText("task is done, not running")).toBeTruthy();
    expect(button("esc · stop").disabled).toBe(false);
  });

  it.each(["paused", "open", "done", "blocked"])("is not offered for a task that is %s", async (state) => {
    const { posts, onClose } = await show({ state });
    expect(screen.queryByRole("button", { name: /stop/ })).toBeNull();
    press("Escape");
    expect(posts()).toEqual([]);
    expect(onClose).not.toHaveBeenCalled();
  });
});

describe("continue", () => {
  it("sends the message and leaves the paused view once the task is queued", async () => {
    const { posts } = await show({ state: "paused" });
    expect(screen.getByText(/paused by you · worktree kept/)).toBeTruthy();
    press("c");
    expect(document.activeElement).toBe(input());
    fireEvent.change(input(), { target: { value: " use the fake clock " } });
    fireEvent.submit(input().form!);
    await act(async () => {});
    expect(posts()).toEqual([
      { method: "POST", path: CONTINUE, body: { message: "use the fake clock" } },
    ]);
    expect(button("continuing…").disabled).toBe(true);
    sendState({ state: "open" });
    expect(screen.queryByRole("textbox")).toBeNull();
    sendState({ state: "running" });
    expect(button("esc · stop").disabled).toBe(false);
  });

  it("works without a message", async () => {
    const { posts } = await show({ state: "paused" });
    fireEvent.click(button("↵ continue"));
    await act(async () => {});
    expect(posts()).toEqual([{ method: "POST", path: CONTINUE, body: { message: "" } }]);
  });

  it("keeps the message when it fails", async () => {
    await show({ state: "paused" }, { [`POST ${CONTINUE}`]: refuse(500, "database is locked") });
    fireEvent.change(input(), { target: { value: "try again" } });
    fireEvent.submit(input().form!);
    expect(await screen.findByText("database is locked")).toBeTruthy();
    expect(input().value).toBe("try again");
    expect(button("↵ continue").disabled).toBe(false);
  });

  it("is only offered while paused", async () => {
    await show();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button", { name: /continue/ })).toBeNull();
  });
});

describe("keys", () => {
  it("do nothing while typing, except that esc leaves the field", async () => {
    const { posts, onClose } = await show({ state: "paused" });
    input().focus();
    for (const key of ["q", "f", "c"]) press(key, input());
    expect(onClose).not.toHaveBeenCalled();
    expect(button("f · follow").getAttribute("aria-pressed")).toBe("true");
    press("Escape", input());
    expect(document.activeElement).toBe(screen.getByRole("dialog"));
    expect(posts()).toEqual([]);
  });

  it("do not stop the agent from another text field", async () => {
    const { posts } = await show();
    const field = document.body.appendChild(document.createElement("input"));
    press("Escape", field);
    field.remove();
    expect(posts()).toEqual([]);
  });

  it("closes by q and by button", async () => {
    const { onClose } = await show();
    press("q");
    fireEvent.click(button("q · close"));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

describe("paused", () => {
  it("never blinks and never raises the panic strip", async () => {
    stubApi({
      [LOG]: replay(["compiling"]),
      "GET /api/sessions": { sessions: [] },
      "GET /api/specs": { specs: [] },
    });
    window.location.hash = agentHref(ID);
    const { container } = render(
      <EventsProvider>
        <Shell routes={routes} commands={[]} />
      </EventsProvider>,
    );
    TestEventSource.latest.open();
    sendState({ state: "paused" });
    await act(async () => {});
    const pane = screen.getByRole("dialog", { name: "agent T-040" });
    expect(pane.textContent).toContain("‖ paused");
    // Not by role: Testing Library also takes the pane's own header for a banner.
    expect(container.querySelector(".status-line")!.textContent).toContain("1 paused");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(container.querySelector(".panic")).toBeNull();
    expect(pane.querySelector(".dot, .cur")).toBeNull();
  });

  it("has no animation of its own in the styles", () => {
    expect(css).toContain(".agent-pane .paused");
    expect(css).not.toMatch(/animation|@keyframes/);
  });
});
