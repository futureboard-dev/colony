import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { EventsProvider } from "../../app/events";
import { routes } from "../../app/routes";
import { TestEventSource } from "../../test/eventSource";
import { blockedTask, makeState, makeTask } from "../../test/fixtures";
import { Inbox } from "./Inbox";
import { refuse, stubApi } from "./testApi";

function show() {
  render(
    <EventsProvider>
      <Inbox />
    </EventsProvider>,
  );
  return screen.getByLabelText<HTMLInputElement>("Command");
}
function submit(input: HTMLInputElement, value: string) {
  fireEvent.change(input, { target: { value } });
  fireEvent.submit(input);
}
const lines = () =>
  [...document.querySelectorAll(".log-tail .line")].map((l) => l.textContent);

beforeEach(() => {
  TestEventSource.install();
  localStorage.clear();
});

it("is the home screen", () => {
  expect(routes[0]).toMatchObject({ path: "/inbox", component: Inbox });
});

it("shows the state once it arrives", () => {
  stubApi();
  show();
  expect(screen.queryByText("needs you")).toBeNull();
  TestEventSource.latest.send("state", makeState([blockedTask]));
  expect(screen.getByRole("article")).toBeTruthy();
  expect(screen.getByRole("link", { name: /T-039 .* blocked/ })).toBeTruthy();
});

describe("loop controls", () => {
  it("starts the loop for queued tasks with l", async () => {
    const calls = stubApi({
      "GET /api/loop/args": { args: ["loop", "--parallel", "2"] },
      "POST /api/loop/start": { argv: [] },
    });
    show();
    const tasks = [makeTask({ state: "needs-fix" }), makeTask({ id: "T-041" }), blockedTask];
    TestEventSource.latest.send("state", makeState(tasks, { loop: { label: "idle", pid: 0 } }));
    expect(screen.getByText("2 queued, waiting for the loop to start")).toBeTruthy();
    await screen.findByText("colony loop --parallel 2");
    fireEvent.keyDown(document.body, { key: "l" });
    await screen.findByText("start requested");
    expect(calls.at(-1)).toEqual({
      method: "POST",
      path: "/api/loop/start",
      body: { fields: { parallel: "2" } },
    });
  });

  it("stops the loop by button only, as s skips a card", async () => {
    const calls = stubApi({ "GET /api/loop/args": { args: ["loop"] }, "POST /api/loop/stop": {} });
    show();
    TestEventSource.latest.send("state", makeState([blockedTask]));
    fireEvent.keyDown(document.body, { key: "s" });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: "stop after current" }));
    expect(await screen.findByText("stopping after the current task")).toBeTruthy();
  });
});

describe("log tail", () => {
  it("shows every line, newest last, without blank ones", () => {
    stubApi();
    show();
    expect(screen.getByText("no output yet")).toBeTruthy();
    ["1", "2", "", "3", "4", "5", "6", "\x1b[0m"].forEach((line, i) =>
      TestEventSource.latest.send("log", { line }, i + 1),
    );
    expect(lines()).toEqual(["1", "2", "3", "4", "5", "6"].map((n) => `build  ${n}`));
  });

  it("says when the stream is down", () => {
    stubApi();
    show();
    TestEventSource.latest.fail("lost");
    expect(screen.getByText("offline")).toBeTruthy();
  });
});

describe("prompt", () => {
  it("drafts a spec from /spec and opens it", async () => {
    const calls = stubApi({
      "GET /api/specs": { specs: [{ slug: "add-rate-limits" }] },
      "POST /api/jobs": { id: "j1" },
    });
    submit(show(), " /spec Add rate limits ");
    await waitFor(() => expect(window.location.hash).toBe("#/specs/add-rate-limits-2"));
    expect(calls.at(-1)).toEqual({
      method: "POST",
      path: "/api/jobs",
      body: {
        cmd: "spec-feature",
        args: ["add-rate-limits-2"],
        files: [{ name: "requirements.md", content: "Add rate limits" }],
      },
    });
  });

  it("runs a command typed after /", async () => {
    const calls = stubApi();
    submit(show(), "/Loop");
    await waitFor(() => expect(window.location.hash).toBe("#/running"));
    expect(calls).toEqual([]);
  });

  it("opens a task typed by id", async () => {
    const calls = stubApi();
    const input = show();
    TestEventSource.latest.send("state", makeState([blockedTask]));
    submit(input, "t-039");
    await waitFor(() => expect(window.location.hash).toBe("#/task/T-039"));
    expect(calls.filter((c) => c.method !== "GET")).toEqual([]);
  });

  it("says what Enter will do as you type", async () => {
    stubApi();
    const input = show();
    const hint = () => document.querySelector(".inbox-prompt .hint")?.textContent;
    expect(hint()).toMatch(/^ask the AI/);
    fireEvent.change(input, { target: { value: "/loop" } });
    await waitFor(() => expect(hint()).toBe("↵ opens running · process the task queue there"));
    fireEvent.change(input, { target: { value: "/spec add rate limits" } });
    expect(hint()).toBe("↵ drafts a new spec from this text");
    fireEvent.change(input, { target: { value: "add rate limits" } });
    expect(hint()).toMatch(/^↵ asks the AI/);
  });

  it("completes with tab and picks with the arrows", async () => {
    stubApi();
    const input = show();
    fireEvent.change(input, { target: { value: "/sp" } });
    expect(await screen.findAllByRole("option")).toHaveLength(2); // spec, specs
    fireEvent.keyDown(input, { key: "Tab" });
    expect(input.value).toBe("/spec");
    fireEvent.change(input, { target: { value: "/sp" } });
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.keyDown(input, { key: "Enter" });
    await waitFor(() => expect(window.location.hash).toBe("#/specs"));
  });

  it("recalls earlier entries with the up arrow", async () => {
    stubApi();
    const input = show();
    submit(input, "/loop");
    await waitFor(() => expect(window.location.hash).toBe("#/running"));
    submit(input, "/history");
    await waitFor(() => expect(window.location.hash).toBe("#/history"));
    fireEvent.keyDown(input, { key: "ArrowUp" });
    expect(input.value).toBe("/history");
    fireEvent.keyDown(input, { key: "ArrowUp" });
    expect(input.value).toBe("/loop");
    fireEvent.keyDown(input, { key: "ArrowDown" });
    fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(input.value).toBe("");
  });

  describe("asking the AI", () => {
    const answer = { answer: "lint failed on an unused var", cli: "crush", model: "deepseek-chat" };

    it("asks about the only blocked task and shows who answered", async () => {
      const calls = stubApi({ "POST /api/ask": answer });
      const input = show();
      TestEventSource.latest.send("state", makeState([blockedTask]));
      submit(input, "why did it stop");
      expect(await screen.findByText("lint failed on an unused var")).toBeTruthy();
      expect(screen.getByText("crush · deepseek-chat")).toBeTruthy();
      expect(calls.find((c) => c.path === "/api/ask")?.body).toEqual({
        question: "why did it stop",
        task: "T-039",
        history: [],
      });
      expect(input.value).toBe("");
    });

    it("sends earlier turns with a follow-up, then closes on esc", async () => {
      const calls = stubApi({ "POST /api/ask": answer });
      const input = show();
      submit(input, "anything stuck");
      await screen.findByText(answer.answer);
      submit(input, "and then");
      await waitFor(() => expect(calls.filter((c) => c.path === "/api/ask")).toHaveLength(2));
      expect(calls.at(-1)?.body).toEqual({
        question: "and then",
        task: "",
        history: [{ question: "anything stuck", answer: answer.answer }],
      });
      fireEvent.keyDown(input, { key: "Escape" });
      expect(screen.queryByLabelText("AI answers")).toBeNull();
    });

    it("shows why there is no answer", async () => {
      stubApi({ "POST /api/ask": refuse(500, "ask: crush not installed") });
      submit(show(), "why");
      expect(await screen.findByText("ask: crush not installed")).toBeTruthy();
    });

    it("sends an edited answer as the blocked task's hint", async () => {
      const calls = stubApi({ "POST /api/ask": answer, "POST /api/tasks/T-039/fix": blockedTask });
      const input = show();
      TestEventSource.latest.send("state", makeState([blockedTask]));
      submit(input, "why");
      fireEvent.click(await screen.findByRole("button", { name: "send as hint to T-039…" }));
      fireEvent.change(screen.getByLabelText(/hint for T-039/), { target: { value: "remove the unused var" } });
      fireEvent.click(screen.getByRole("button", { name: "send and retry" }));
      expect(await screen.findByText(/T-039 is back in the queue/)).toBeTruthy();
      expect(calls.at(-1)).toEqual({
        method: "POST",
        path: "/api/tasks/T-039/fix",
        body: { mode: "hint", hint: "remove the unused var" },
      });
    });
  });

  it("does nothing on empty text or an unknown command", async () => {
    const calls = stubApi();
    const input = show();
    submit(input, "  ");
    submit(input, "/yo");
    await screen.findByText("no command /yo · tab completes");
    expect(calls).toEqual([]);
    expect(input.value).toBe("/yo");
  });

  it("asks the AI from a slip instead of drafting a spec", async () => {
    const calls = stubApi({ "POST /api/ask": { answer: "hi", cli: "crush", model: "m" } });
    submit(show(), "yo");
    expect(await screen.findByText("hi")).toBeTruthy();
    expect(calls.some((c) => c.path === "/api/jobs")).toBe(false);
  });

  it("keeps the text when the draft cannot start", async () => {
    stubApi({ "GET /api/specs": { specs: [] }, "POST /api/jobs": refuse(409, "busy") });
    const input = show();
    submit(input, "/spec Add rate limits");
    expect(await screen.findByText("busy")).toBeTruthy();
    expect(input.value).toBe("/spec Add rate limits");
    expect(input.readOnly).toBe(false);
  });
});
