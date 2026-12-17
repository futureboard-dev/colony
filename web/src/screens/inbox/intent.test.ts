import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Command } from "../../app/commands";
import { blockedTask, makeTask } from "../../test/fixtures";
import { hintFor, intentOf, loadHistory, remember, suggestionsFor } from "./intent";

const command = (name: string, opens: string, summary = "go to screen"): Command => ({
  name,
  opens,
  summary,
  run: vi.fn(),
});
const commands = [
  command("spec", "specs", "write or revise a spec"),
  command("loop", "running", "process the task queue"),
  command("specs", "specs"),
];
const tasks = [blockedTask, makeTask({ id: "T-040", description: "rate limits", state: "open" })];

describe("intentOf", () => {
  it("finds a command, then a task id, ignoring case and spaces", () => {
    expect(intentOf("  ", commands, tasks)).toEqual({ kind: "empty" });
    expect(intentOf(" Loop ", commands, tasks)).toMatchObject({ command: { name: "loop" } });
    expect(intentOf("t-039", commands, tasks)).toMatchObject({ task: { id: "T-039" } });
  });

  it("drafts a spec from anything else", () => {
    expect(intentOf("lo", commands, tasks)).toEqual({ kind: "draft" });
    expect(intentOf("add rate limits", commands, tasks)).toEqual({ kind: "draft" });
  });
});

describe("hintFor", () => {
  it("names the screen a command opens and what to do there", () => {
    expect(hintFor(intentOf("loop", commands, tasks))).toBe(
      "↵ opens running · process the task queue there",
    );
    expect(hintFor(intentOf("specs", commands, tasks))).toBe("↵ opens specs");
  });

  it("describes a task and a draft", () => {
    expect(hintFor(intentOf("T-039", commands, tasks))).toBe(
      "↵ opens T-039 · token store migration (blocked)",
    );
    expect(hintFor({ kind: "draft" })).toBe("↵ drafts a new spec from this text");
  });
});

describe("suggestionsFor", () => {
  it("completes commands and task ids from a prefix", () => {
    expect(suggestionsFor("sp", commands, tasks).map((s) => s.value)).toEqual(["spec", "specs"]);
    expect(suggestionsFor("t-0", commands, tasks)).toEqual([
      { value: "T-039", detail: "blocked · token store migration" },
      { value: "T-040", detail: "open · rate limits" },
    ]);
  });

  it("stays quiet for empty text, free text and a whole name", () => {
    expect(suggestionsFor("", commands, tasks)).toEqual([]);
    expect(suggestionsFor("spec the thing", commands, tasks)).toEqual([]);
    expect(suggestionsFor("loop", commands, tasks)).toEqual([]);
  });
});

describe("history", () => {
  beforeEach(() => localStorage.clear());

  it("keeps entries oldest first and moves a repeat to the end", () => {
    remember("loop");
    remember("T-039");
    expect(remember("loop")).toEqual(["T-039", "loop"]);
    expect(loadHistory()).toEqual(["T-039", "loop"]);
  });

  it("starts empty when the saved value is unreadable", () => {
    localStorage.setItem("colony.prompt.history", "{not json");
    expect(loadHistory()).toEqual([]);
  });
});
