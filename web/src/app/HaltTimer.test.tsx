import { act, render } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { formatPrecise, HaltTimer } from "./HaltTimer";

const SINCE = "2026-12-12T08:00:00.000Z";

function show(reducedMotion: boolean) {
  vi.stubGlobal("matchMedia", () => ({ matches: reducedMotion }));
  const view = render(<HaltTimer since={SINCE} />);
  return { ...view, digits: () => view.container.querySelector(".digits")!.textContent };
}

it.each([
  [0, "00:00:00.000"],
  [867_483, "00:14:27.483"],
  [360_000_007, "100:00:00.007"],
  [-5, "00:00:00.000"],
])("formats %i ms as %s", (ms, want) => {
  expect(formatPrecise(ms)).toBe(want);
});

describe("HaltTimer", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(Date.parse(SINCE) + 867_483);
  });

  it("counts milliseconds between two frames", () => {
    const { digits } = show(false);
    expect(digits()).toBe("00:14:27.483");
    act(() => void vi.advanceTimersByTime(100));
    expect(digits()).toMatch(/^00:14:27\.5[678]\d$/);
  });

  it("ticks once a second, without milliseconds, for reduced motion", () => {
    const { digits } = show(true);
    expect(digits()).toBe("00:14:27");
    act(() => void vi.advanceTimersByTime(999));
    expect(digits()).toBe("00:14:27");
    act(() => void vi.advanceTimersByTime(1));
    expect(digits()).toBe("00:14:28");
  });

  it.each([false, true])("stops when it goes away (reduced motion: %s)", (reduced) => {
    show(reduced).unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});
