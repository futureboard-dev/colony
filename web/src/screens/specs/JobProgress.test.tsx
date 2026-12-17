import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { JobProgress } from "./JobProgress";
import { makeJob } from "./testData";
import type { Job } from "./useJob";

const output = (overrides: Partial<Job>) =>
  render(<JobProgress job={makeJob(overrides)} />).container.querySelector("pre")?.textContent;

describe("JobProgress", () => {
  it("shows the last lines without colours and blank lines", () => {
    const lines = [...Array(10).keys()].map((n) => `\x1b[36mline ${n}\x1b[0m`);
    expect(output({ lines: [...lines, ""] })?.split("\n")).toEqual(
      [2, 3, 4, 5, 6, 7, 8, 9].map((n) => `line ${n}`),
    );
  });

  it("keeps the error instead of the usage printed after it", () => {
    const lines = ["Error: --base cannot be 'main'", "Usage:", "  colony craft [flags]"];
    const ended = { running: false, exit_code: 1, error: "exit status 1" };
    expect(output({ ...ended, lines })).toBe("Error: --base cannot be 'main'");
  });

  it("has no output box after a success", () => {
    expect(output({ running: false, exit_code: 0, lines: ["x"] })).toBeUndefined();
  });
});
