import { act, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { blockedTask, makeState, makeTask } from "../test/fixtures";
import { StatusLine } from "./StatusLine";

const bar = () => screen.getByRole("banner").textContent;

describe("StatusLine", () => {
  it("shows only the brand before the first state", () => {
    render(<StatusLine state={null} />);
    expect(bar()).toBe("colony");
  });

  it("shows the counts", () => {
    const tasks = [
      makeTask({ state: "running" }),
      blockedTask,
      makeTask({ state: "paused" }),
      makeTask({ state: "done" }),
    ];
    const { container } = render(<StatusLine state={makeState(tasks)} />);
    expect(bar()).toBe("colony● 1 agent1 blocked1 paused1 shipped/24h");
    expect(container.querySelectorAll(".dot")).toHaveLength(1);
  });

  it("hides zero blocked and paused, and does not pulse without agents", () => {
    const { container } = render(<StatusLine state={makeState()} />);
    expect(bar()).toBe("colony● 0 agents0 shipped/24h");
    expect(container.querySelector(".dot")).toBeNull();
  });

  it("shows the project and a ticking uptime once the server sends them", () => {
    vi.useFakeTimers({ now: Date.parse("2026-12-12T10:14:07Z") });
    const project = { path: "~/colony", branch: "main", started_at: "2026-12-12T08:00:00Z" };
    render(<StatusLine state={makeState([], { project })} />);
    expect(bar()).toContain("~/colony⎇ main");
    expect(bar()).toContain("up 02:14:07");
    act(() => vi.advanceTimersByTime(1000));
    expect(bar()).toContain("up 02:14:08");
  });
});
