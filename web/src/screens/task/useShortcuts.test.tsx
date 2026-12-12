import { fireEvent, render, renderHook, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useShortcuts } from "./useShortcuts";

function setup(level: "screen" | "overlay" = "screen") {
  const run = vi.fn();
  const view = renderHook(() => useShortcuts({ r: run, off: undefined }, level));
  return { run, ...view };
}

describe("useShortcuts", () => {
  it("runs the action of a key until it is unmounted", () => {
    const { run, unmount } = setup();
    fireEvent.keyDown(document.body, { key: "r" });
    fireEvent.keyDown(document.body, { key: "q" });
    fireEvent.keyDown(document.body, { key: "off" });
    expect(run).toHaveBeenCalledOnce();
    unmount();
    fireEvent.keyDown(document.body, { key: "r" });
    expect(run).toHaveBeenCalledOnce();
  });

  it.each([{ metaKey: true }, { ctrlKey: true }, { altKey: true }, { repeat: true }])(
    "leaves %j to the browser",
    (init) => {
      const { run } = setup();
      fireEvent.keyDown(document.body, { key: "r", ...init });
      expect(run).not.toHaveBeenCalled();
    },
  );

  it("rests while the user types", () => {
    const { run } = setup();
    render(<input aria-label="field" />);
    fireEvent.keyDown(screen.getByLabelText("field"), { key: "r" });
    expect(run).not.toHaveBeenCalled();
  });

  it.each([
    ["screen", "the drawer", undefined, 0],
    ["overlay", "the drawer", undefined, 1],
    ["overlay", "the prompt", true, 0],
  ] as const)("of the %s, while %s is open", (level, _, modal, times) => {
    const { run } = setup(level);
    render(<div role="dialog" aria-modal={modal} />);
    fireEvent.keyDown(document.body, { key: "r" });
    expect(run).toHaveBeenCalledTimes(times);
  });
});
