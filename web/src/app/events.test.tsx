import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { TestEventSource } from "../test/eventSource";
import { makeState, makeTask } from "../test/fixtures";
import { UNAUTHORIZED_MESSAGE } from "./api";
import { EventsProvider, LOG_LIMIT, RETRY_MS, useEvents } from "./events";

const render = () => renderHook(() => useEvents(), { wrapper: EventsProvider });

beforeEach(() => TestEventSource.install());

describe("useEvents", () => {
  it("needs a provider", () => {
    const quiet = vi.spyOn(console, "error").mockImplementation(() => {});
    const handled = (event: Event) => event.preventDefault();
    window.addEventListener("error", handled);
    expect(() => renderHook(() => useEvents())).toThrow("EventsProvider");
    window.removeEventListener("error", handled);
    quiet.mockRestore();
  });

  it("keeps the latest state", () => {
    const { result } = render();
    expect(TestEventSource.latest.url).toBe("/api/events");
    expect(result.current.state).toBeNull();
    TestEventSource.latest.send("state", makeState());
    const next = makeState([makeTask()]);
    TestEventSource.latest.send("state", next);
    expect(result.current.state).toEqual(next);
  });

  it("keeps a bounded log, dropping the oldest lines", () => {
    const { result } = render();
    act(() => {
      for (let id = 1; id <= LOG_LIMIT + 2; id++) {
        TestEventSource.latest.send("log", { line: `line ${id}` }, id);
      }
    });
    expect(result.current.log).toHaveLength(LOG_LIMIT);
    expect(result.current.log[0]).toEqual({ id: 3, line: "line 3" });
    expect(result.current.log.at(-1)).toEqual({ id: LOG_LIMIT + 2, line: `line ${LOG_LIMIT + 2}` });
  });

  it("forwards job and agent events until unsubscribed", () => {
    const { result } = render();
    const onAgent = vi.fn();
    const unsubscribe = result.current.subscribe("agent", onAgent);
    TestEventSource.latest.send("agent", { task: "T-1", line: "hi" });
    TestEventSource.latest.send("job", { id: "j1" });
    expect(onAgent.mock.calls).toEqual([[{ task: "T-1", line: "hi" }]]);
    unsubscribe();
    TestEventSource.latest.send("agent", { task: "T-1", line: "again" });
    expect(onAgent).toHaveBeenCalledTimes(1);
  });

  it("reports a lost connection and keeps the log when the browser resumes it", () => {
    const { result } = render();
    const source = TestEventSource.latest;
    source.open();
    source.send("log", { line: "before" }, 1);
    source.fail("lost");
    expect(result.current.error).toContain("lost");
    source.open();
    source.send("log", { line: "after" }, 2);
    expect(result.current.error).toBeNull();
    expect(result.current.log.map((l) => l.line)).toEqual(["before", "after"]);
    expect(TestEventSource.instances).toHaveLength(1);
  });

  it("explains a refused stream, then retries without repeating the log", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", async () => new Response("{}", { status: 401 }));
    const { result } = render();
    const refused = TestEventSource.latest;
    refused.open();
    refused.send("log", { line: "one" }, 1);
    refused.fail("refused");
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current.error).toBe(UNAUTHORIZED_MESSAGE);

    await act(() => vi.advanceTimersByTimeAsync(RETRY_MS));
    const retried = TestEventSource.latest;
    expect(retried).not.toBe(refused);
    retried.open();
    retried.send("log", { line: "one" }, 1);
    expect(result.current.error).toBeNull();
    expect(result.current.log).toEqual([{ id: 1, line: "one" }]);
  });

  it("closes the stream and stops retrying on unmount", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", async () => new Response("{}", { status: 401 }));
    const { unmount } = render();
    TestEventSource.latest.fail("refused");
    unmount();
    await vi.advanceTimersByTimeAsync(RETRY_MS * 2);
    expect(TestEventSource.instances).toHaveLength(1);
    expect(TestEventSource.latest.readyState).toBe(TestEventSource.CLOSED);
  });
});
