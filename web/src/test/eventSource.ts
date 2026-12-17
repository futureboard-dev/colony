import { act } from "@testing-library/react";
import { vi } from "vitest";

/**
 * Stands in for the browser's EventSource, which jsdom does not have. Tests
 * play the server through open, send and fail.
 */
export class TestEventSource extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;
  static instances: TestEventSource[] = [];

  readyState = TestEventSource.CONNECTING;

  constructor(readonly url: string) {
    super();
    TestEventSource.instances.push(this);
  }

  /** Replaces the global EventSource until the test ends. */
  static install(): void {
    TestEventSource.instances = [];
    vi.stubGlobal("EventSource", TestEventSource);
  }

  static get latest(): TestEventSource {
    const source = TestEventSource.instances.at(-1);
    if (!source) throw new Error("no EventSource was opened");
    return source;
  }

  open(): void {
    this.readyState = TestEventSource.OPEN;
    act(() => void this.dispatchEvent(new Event("open")));
  }

  send(name: string, data: unknown, id = 0): void {
    const init = { data: JSON.stringify(data), lastEventId: id ? String(id) : "" };
    act(() => void this.dispatchEvent(new MessageEvent(name, init)));
  }

  /** "lost" is a dropped connection the browser retries, "refused" a bad status. */
  fail(kind: "lost" | "refused"): void {
    this.readyState =
      kind === "lost" ? TestEventSource.CONNECTING : TestEventSource.CLOSED;
    act(() => void this.dispatchEvent(new Event("error")));
  }

  close(): void {
    this.readyState = TestEventSource.CLOSED;
  }
}
