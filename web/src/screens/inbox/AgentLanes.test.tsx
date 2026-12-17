import { act, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Session, Step } from "../../app/types";
import { makeState, makeTask } from "../../test/fixtures";
import { AgentLanes } from "./AgentLanes";
import { refuse, stubApi } from "./testApi";
import { BUSY_POLL_MS } from "./useLanes";

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const session = (overrides: Partial<Session> = {}): Session => ({
  id: "loop-a",
  type: "loop",
  mission_name: "loop-token-store",
  task_id: "T-039",
  status: "interrupted",
  started_at: ago(20),
  finished_at: ago(5),
  ...overrides,
});
const build = { role: "builder", decision: "APPROVED", started_at: ago(19), finished_at: ago(5) };
const answers = (sessions: Session[], steps: Partial<Step>[] = [build]) => ({
  "GET /api/sessions": { sessions },
  ...Object.fromEntries(sessions.map((s) => [`GET /api/sessions/${s.id}/steps`, { steps }])),
});

describe("AgentLanes", () => {
  it("draws a row that opens the agent's pane", async () => {
    stubApi(answers([session({ status: "running", finished_at: null })]));
    render(<AgentLanes state={makeState([makeTask({ id: "T-039", state: "running" })])} />);
    const row = await screen.findByRole("link");
    expect(row.textContent).toContain("token-store");
    expect(row.textContent).toContain("T-039 · at the gate");
    expect(row.getAttribute("href")).toBe("#/agent/T-039");
    expect(row.querySelector(".build")?.textContent).toMatch(/^█+$/);
  });

  it("ends the track of a paused task with the pause sign", async () => {
    stubApi(answers([session()]));
    render(<AgentLanes state={makeState([makeTask({ id: "T-039", state: "paused" })])} />);
    const row = await screen.findByRole("link");
    expect(row.querySelector(".track")?.textContent).toMatch(/^·*█+‖·+$/);
    expect(row.querySelector(".status.paused")?.textContent).toBe("T-039 · ‖ paused");
  });

  it("says when no agent ran, and shows errors", async () => {
    stubApi(answers([]));
    const { unmount } = render(<AgentLanes state={makeState()} />);
    expect(await screen.findByText(/no agent ran/)).toBeTruthy();
    unmount();
    stubApi({ "GET /api/sessions": refuse(500, "database is locked") });
    render(<AgentLanes state={makeState()} />);
    expect(await screen.findByText("database is locked")).toBeTruthy();
  });

  it("polls while an agent runs, but not the steps of finished sessions", async () => {
    vi.useFakeTimers();
    const live = session({ id: "loop-b", status: "running", finished_at: null });
    const calls = stubApi(answers([live, session()]));
    render(<AgentLanes state={makeState([makeTask({ state: "running" })])} />);
    await act(() => vi.advanceTimersByTimeAsync(BUSY_POLL_MS));
    const count = (path: string) => calls.filter((c) => c.path === path).length;
    expect(count("/api/sessions")).toBe(2);
    expect(count("/api/sessions/loop-b/steps")).toBe(2);
    expect(count("/api/sessions/loop-a/steps")).toBe(1);
  });
});
