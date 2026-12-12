import { describe, expect, it } from "vitest";
import { makeTask } from "../../test/fixtures";
import { blockMeta, prLabel, storedDiagnosis, taskTitle } from "./tasks";

describe("taskTitle", () => {
  it.each([
    [{ description: "first\nsecond" }, "first"],
    [{ description: "", spec_path: "/p/parts/04-inbox.md" }, "04-inbox"],
    [{ description: " ", spec_path: "" }, "untitled"],
  ])("of %j is %s", (task, want) => {
    expect(taskTitle(makeTask(task))).toBe(want);
  });
});

describe("blockMeta", () => {
  it.each([
    ['Gate "go" failed: test failed: exit status 1', 2, "gate:test · cycle 2"],
    ["merge conflict", 1, "cycle 1"],
    ["merge conflict", 0, ""],
  ])("of %s", (last_feedback, cycle_count, want) => {
    expect(blockMeta(makeTask({ last_feedback, cycle_count }))).toBe(want);
  });
});

describe("prLabel", () => {
  it("uses the pull request number if there is one", () => {
    expect(prLabel("https://github.com/o/r/pull/88")).toBe("#88");
    expect(prLabel("https://example.com/review")).toBe("PR");
  });
});

describe("storedDiagnosis", () => {
  it("keeps feedback without an explanation as output, without colours", () => {
    expect(storedDiagnosis("\x1b[31mboom\x1b[0m\n")).toEqual({
      cause: "",
      nextStep: "",
      output: "boom",
    });
  });

  it("uses the latest explanation after repeated blocks", () => {
    const feedback = "x\n\nLikely cause: old\nNext step: a\n\nLikely cause: new\nNext step: b";
    expect(storedDiagnosis(feedback)).toMatchObject({ cause: "new", nextStep: "b" });
  });

  it("drops a cause that only repeats the output", () => {
    expect(storedDiagnosis("boom\n\nLikely cause: boom")).toEqual({
      cause: "",
      nextStep: "",
      output: "boom",
    });
  });
});
