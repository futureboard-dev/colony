import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { EventsProvider } from "../../app/events";
import type { State } from "../../app/types";
import { TestEventSource } from "../../test/eventSource";
import { makeState, makeTask } from "../../test/fixtures";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { Launch } from "./Launch";
import { makeJob } from "./testData";

const DIR = ".colony/specs/rate-limiting";

function show(answers: Answers = {}, { parts = 4, hasTask = true, state = makeState([makeTask()]) } = {}) {
  const calls = stubApi(answers);
  render(
    <EventsProvider>
      <Launch slug="rate-limiting" hasTask={hasTask} parts={parts} disabled={false} />
    </EventsProvider>,
  );
  TestEventSource.latest.send("state", state);
  return { posts: () => calls.filter((c) => c.method === "POST") };
}
const go = () => screen.getByRole<HTMLButtonElement>("button", { name: "❯ launch" });
const pick = (name: RegExp) => fireEvent.click(screen.getByRole("radio", { name }));
const atRunning = () => waitFor(() => expect(window.location.hash).toBe("#/running"));

const job = (cmd: string) => {
  const started = makeJob({ cmd, argv: [cmd] });
  return { "POST /api/jobs": started, "GET /api/jobs/j1": started };
};

/** Ends job j1 once the page knows it. */
async function exit(code: number) {
  await waitFor(() => expect(document.querySelector(".job")).toBeTruthy());
  TestEventSource.latest.send("job", { id: "j1", exit_code: code, error: code ? "exit status 1" : "" });
}

beforeEach(() => TestEventSource.install());

it.each([/queue \+ loop/, /craft/, /swarm/])("never offers --interactive for %s", (mode) => {
  show();
  pick(mode);
  fireEvent.click(screen.getByText("[edit flags]"));
  expect(screen.getByLabelText("--lang")).toBeTruthy();
  expect(document.body.textContent).not.toContain("interactive");
});

describe("queue + loop", () => {
  it("queues the parts, then starts the loop with the edited flags", async () => {
    const { posts } = show({ ...job("task add --group"), "POST /api/loop/start": { argv: ["loop"] } });
    fireEvent.click(screen.getByText("[edit flags]"));
    fireEvent.change(screen.getByLabelText("--parallel"), { target: { value: "2" } });
    fireEvent.click(screen.getByLabelText("--review"));
    expect(document.querySelector(".flags-line")?.textContent).toContain(
      "--lang go --parallel 2 --review",
    );
    fireEvent.click(go());
    await exit(0);
    await atRunning();
    expect(posts()).toEqual([
      {
        method: "POST",
        path: "/api/jobs",
        body: { cmd: "task add --group", fields: { group: DIR, lang: "go" } },
      },
      {
        method: "POST",
        path: "/api/loop/start",
        body: { fields: { parallel: "2", review: "true" } },
      },
    ]);
  });

  it("stays and does not start the loop if queueing failed", async () => {
    const { posts } = show(job("task add --group"));
    fireEvent.click(go());
    await exit(1);
    expect(screen.getByText(/failed: exit status 1/)).toBeTruthy();
    expect(posts()).toHaveLength(1);
    expect(window.location.hash).toBe("");
  });

  it("leaves the parts to a loop that is already running", async () => {
    show({ ...job("task add --group"), "POST /api/loop/start": refuse(409, "already running") });
    fireEvent.click(go());
    await exit(0);
    await atRunning();
  });

  it("queues TASK.md as one task if the spec is not split", async () => {
    const { posts } = show(
      { "POST /api/tasks": { task: makeTask() }, "POST /api/loop/start": { argv: ["loop"] } },
      { parts: 0 },
    );
    fireEvent.click(screen.getByText("[edit flags]"));
    fireEvent.change(screen.getByLabelText("--base"), { target: { value: "develop" } });
    fireEvent.click(go());
    await atRunning();
    expect(posts()).toEqual([
      {
        method: "POST",
        path: "/api/tasks",
        body: {
          description: "rate-limiting",
          spec_path: `${DIR}/TASK.md`,
          lang: "go",
          base: "develop",
        },
      },
      { method: "POST", path: "/api/loop/start", body: { fields: {} } },
    ]);
  });

  it("does not start the loop if the whole spec could not be queued", async () => {
    const { posts } = show({ "POST /api/tasks": refuse(400, "lang is required") }, { parts: 0 });
    fireEvent.click(go());
    expect(await screen.findByText("lang is required")).toBeTruthy();
    expect(posts()).toHaveLength(1);
    expect(go().disabled).toBe(false);
  });

  it("does not queue a whole spec twice", async () => {
    const task = makeTask({ spec_path: `/p/${DIR}/TASK.md` });
    const { posts } = show(
      { "POST /api/loop/start": { argv: ["loop"] } },
      { parts: 0, state: makeState([task]) },
    );
    fireEvent.click(go());
    await atRunning();
    expect(posts().map((c) => c.path)).toEqual(["/api/loop/start"]);
  });

  it("only starts the loop for a spec that is queued", async () => {
    const group: State["groups"][number] = {
      id: "g",
      name: "rate-limiting",
      epic_branch: "",
      base_branch: "",
      lang: "go",
      state: "open",
      pr_url: "",
      created_at: "2026-12-12T08:00:00Z",
      updated_at: null,
    };
    const state = makeState([makeTask({ group_id: "g" })], { groups: [group] });
    const { posts } = show({ "POST /api/loop/start": refuse(500, "no binary") }, { state });
    await act(async () => void fireEvent.click(go()));
    expect(posts().map((c) => c.path)).toEqual(["/api/loop/start"]);
    expect(await screen.findByText("no binary")).toBeTruthy();
    expect(window.location.hash).toBe("");
  });
});

describe("craft and swarm", () => {
  it("goes to Running once craft has detached", async () => {
    const { posts } = show(job("craft"));
    pick(/craft/);
    fireEvent.click(go());
    await exit(0);
    await atRunning();
    expect(posts()[0]!.body).toEqual({
      cmd: "craft",
      fields: { spec: `${DIR}/TASK.md`, lang: "go" },
    });
  });

  it("goes to Running as soon as swarm has started", async () => {
    const { posts } = show(job("swarm"));
    pick(/swarm/);
    fireEvent.click(go());
    await atRunning();
    expect(posts()[0]!.body).toEqual({
      cmd: "swarm",
      fields: { spec: `${DIR}/TASK.md`, lang: "go" },
    });
  });

  it("shows why the server refused", async () => {
    show({ "POST /api/jobs": refuse(400, "--lang is required") });
    pick(/swarm/);
    fireEvent.click(go());
    expect(await screen.findByText("--lang is required")).toBeTruthy();
  });
});

describe("what is missing", () => {
  it("needs parts or TASK.md for the queue", () => {
    show({}, { parts: 0, hasTask: false });
    expect(go().disabled).toBe(true);
    expect(screen.getByText("this spec has no TASK.md")).toBeTruthy();
  });

  it("needs TASK.md for craft, but not for a split spec in the queue", () => {
    show({}, { hasTask: false });
    expect(go().disabled).toBe(false);
    pick(/craft/);
    expect(go().disabled).toBe(true);
  });

  it("needs a language if no task suggests one", () => {
    show({}, { state: makeState() });
    expect(screen.getByText("set --lang first")).toBeTruthy();
    fireEvent.click(screen.getByText("[edit flags]"));
    fireEvent.change(screen.getByLabelText("--lang"), { target: { value: "python" } });
    expect(go().disabled).toBe(false);
  });
});
