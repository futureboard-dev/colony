import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { buildDoc } from "./doc";
import { Editor } from "./Editor";
import { PREV, TASK } from "./testData";

function show({ prev = null as string | null, disabled = false, saved = true } = {}) {
  const onAnnotate = vi.fn(async () => saved);
  render(
    <Editor
      doc={buildDoc(TASK, prev)}
      revised={prev !== null}
      disabled={disabled}
      onAnnotate={onAnnotate}
    />,
  );
  return onAnnotate;
}

const lines = () => [...document.querySelectorAll(".line")];
const lineWith = (text: string) => lines().find((l) => l.textContent!.includes(text))!;
const textOf = (text: string) => lineWith(text).querySelector(".text")!;
const annotate = () => screen.getByRole<HTMLButtonElement>("button", { name: "a · annotate" });

/** Selects from one text node to another, as a mouse drag does. */
function select(from: Node, start: number, to: Node, end: number) {
  const range = document.createRange();
  range.setStart(from, start);
  range.setEnd(to, end);
  const selection = document.getSelection()!;
  selection.removeAllRanges();
  selection.addRange(range);
  act(() => void document.dispatchEvent(new Event("selectionchange")));
}
function selectText(line: string, quote: string) {
  const node = textOf(line).firstChild!;
  const start = node.textContent!.indexOf(quote);
  select(node, start, node, start + quote.length);
}

describe("notes", () => {
  it("shows a note inline on its line, not as a comment", () => {
    show();
    expect(document.body.textContent).not.toContain("<!--");
    const line = lineWith("burst allowance TBD");
    expect(line.querySelector("u")?.textContent).toBe("burst allowance");
    expect(line.querySelector(".gutter")?.textContent).toBe("◆");
    expect(line.querySelector(".inline-note")?.textContent).toBe("◆ burst = 2× limit");
    expect(screen.getByText("◆ 1 note")).toBeTruthy();
  });
});

describe("diff", () => {
  it("marks added and removed lines in the gutter", () => {
    show({ prev: PREV });
    const marks = lines().map((l) => l.querySelector(".gutter")!.textContent);
    expect(marks).toEqual(["", "", "", "−", "+", "◆", "+", "+"]);
    expect(lineWith("Global limit").className).toContain("removed");
    expect(lineWith("Global limit").querySelector(".number")!.textContent).toBe("");
    expect(document.querySelector(".changes")?.textContent).toBe("+3 −1 since the last revision");
  });

  it("has no marks for the first revision", () => {
    show();
    expect(document.querySelector(".changes, .added, .removed")).toBeNull();
  });
});

describe("annotating", () => {
  it("sends the selected text with its line in the file", async () => {
    const onAnnotate = show();
    selectText("go test", "./pkg/limit/...");
    fireEvent.keyDown(document.body, { key: "a" });
    const input = screen.getByLabelText<HTMLInputElement>("Note");
    expect(document.activeElement).toBe(input);
    fireEvent.change(input, { target: { value: " add -race " } });
    fireEvent.submit(input);
    // Line 7 on screen: the hidden note above it counts in the file.
    const quote = { line: 8, quote: "./pkg/limit/..." };
    expect(onAnnotate).toHaveBeenCalledWith(quote, "add -race");
    await waitFor(() => expect(screen.queryByLabelText("Note")).toBeNull());
  });

  it("works with the button, which needs a selection", () => {
    show();
    expect(annotate().disabled).toBe(true);
    selectText("## Gates", "Gates");
    fireEvent.click(annotate());
    expect(screen.getByText('◆ "Gates"')).toBeTruthy();
  });

  it("leaves numbers, notes and removed lines out of a longer selection", async () => {
    const onAnnotate = show({ prev: PREV });
    const from = textOf("## Acceptance").firstChild!;
    const to = textOf("## Gates").firstChild!;
    select(from, 3, to, 8);
    fireEvent.click(annotate());
    const input = screen.getByLabelText("Note");
    fireEvent.change(input, { target: { value: "x" } });
    fireEvent.submit(input);
    const quote = "Acceptance - Limits configured per route - burst allowance TBD ## Gates";
    expect(onAnnotate).toHaveBeenCalledWith({ line: 7, quote }, "x");
    await waitFor(() => expect(screen.queryByLabelText("Note")).toBeNull());
  });

  it("ignores a selection of removed text only", () => {
    show({ prev: PREV });
    selectText("Global limit", "Global");
    expect(annotate().disabled).toBe(true);
  });

  it("ignores the shortcut with a modifier", () => {
    show();
    selectText("## Gates", "Gates");
    fireEvent.keyDown(document.body, { key: "a", metaKey: true });
    expect(screen.queryByLabelText("Note")).toBeNull();
  });

  it("is off while a job runs", () => {
    show({ disabled: true });
    selectText("## Gates", "Gates");
    fireEvent.keyDown(document.body, { key: "a" });
    expect(screen.queryByLabelText("Note")).toBeNull();
    expect(annotate().disabled).toBe(true);
  });

  it("keeps the text if saving failed, and closes on escape", async () => {
    const onAnnotate = show({ saved: false });
    selectText("## Gates", "Gates");
    fireEvent.click(annotate());
    const input = screen.getByLabelText<HTMLInputElement>("Note");
    fireEvent.change(input, { target: { value: "x" } });
    await act(async () => void fireEvent.submit(input));
    expect(onAnnotate).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText<HTMLInputElement>("Note").value).toBe("x");
    fireEvent.keyDown(input, { key: "Escape" });
    expect(screen.queryByLabelText("Note")).toBeNull();
  });
});
