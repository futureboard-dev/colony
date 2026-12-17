import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { CommandPrompt } from "./CommandPrompt";

function setup() {
  const commands = ["loop", "craft", "swarm"].map((name) => ({
    name,
    summary: `${name} summary`,
    opens: "specs",
    run: vi.fn(),
  }));
  const onClose = vi.fn();
  const view = render(<CommandPrompt commands={commands} onClose={onClose} />);
  return { ...view, commands, onClose, input: screen.getByRole("combobox") };
}
const names = () => screen.queryAllByRole("option").map((o) => o.firstChild?.textContent);
const selected = () => screen.getByRole("option", { selected: true }).firstChild?.textContent;

describe("CommandPrompt", () => {
  it("focuses the input, lists every command and gives focus back", () => {
    const before = document.body.appendChild(document.createElement("button"));
    before.focus();
    const { input, unmount } = setup();
    expect(document.activeElement).toBe(input);
    expect(names()).toEqual(["loop", "craft", "swarm"]);
    unmount();
    expect(document.activeElement).toBe(before);
    before.remove();
  });

  it("filters by text and runs the choice on enter", () => {
    const { input, commands, onClose } = setup();
    fireEvent.change(input, { target: { value: " SWA" } });
    expect(names()).toEqual(["swarm"]);
    fireEvent.keyDown(input, { key: "Enter" });
    expect(commands[2]!.run).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("moves the selection with the arrows and stops at the ends", () => {
    const { input } = setup();
    fireEvent.keyDown(input, { key: "ArrowUp" });
    expect(selected()).toBe("loop");
    for (let i = 0; i < 5; i++) fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(selected()).toBe("swarm");
  });

  it("does nothing on enter when no command matches", () => {
    const { input, commands, onClose } = setup();
    fireEvent.change(input, { target: { value: "nope" } });
    expect(screen.getByText("no matching command")).toBeTruthy();
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onClose).not.toHaveBeenCalled();
    for (const command of commands) expect(command.run).not.toHaveBeenCalled();
  });

  it("runs a clicked command", () => {
    const { commands } = setup();
    fireEvent.click(screen.getByText("craft"));
    expect(commands[1]!.run).toHaveBeenCalledOnce();
  });

  it("closes on escape and on a click outside, not inside", () => {
    const { input, onClose, container } = setup();
    fireEvent.click(input);
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(input, { key: "Escape" });
    fireEvent.click(container.querySelector(".palette-backdrop")!);
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
