import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { EventsProvider } from "../../app/events";
import { TestEventSource } from "../../test/eventSource";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { Studio } from "./Studio";
import { makeJob, makeSpec, PARTS, PREV, TASK } from "./testData";

const SPEC = "GET /api/specs/rate-limiting";
const NOTES = "/api/specs/rate-limiting/notes";

function show(answers: Answers) {
  const calls = stubApi(answers);
  render(
    <EventsProvider>
      <Studio slug="rate-limiting" />
    </EventsProvider>,
  );
  return calls;
}
const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });
const jobAnswers = { "POST /api/jobs": makeJob(), "GET /api/jobs/j1": makeJob() };

beforeEach(() => {
  TestEventSource.install();
  sessionStorage.clear();
});

describe("header", () => {
  const stages = () =>
    [...document.querySelectorAll(".stages button")].map((b) => b.textContent!.trim());

  it("asks for annotations until the spec is split", async () => {
    show({ [SPEC]: makeSpec() });
    await screen.findByText("TASK.md");
    expect(stages()).toEqual(["✓ draft", "● annotate", "○ split", "○ launch"]);
    expect(screen.getByText(/rev 01/)).toBeTruthy();
  });

  it("goes on to launch once it is split and no note is open", async () => {
    show({ [SPEC]: makeSpec({ task: "# a\n", parts: PARTS }) });
    await screen.findByText("TASK.md");
    expect(stages()).toEqual(["✓ draft", "✓ annotate", "✓ split", "● launch"]);
  });
});

describe("notes", () => {
  it("lists and deletes them", async () => {
    const calls = show({ [SPEC]: makeSpec(), [`DELETE ${NOTES}/6`]: { task: TASK } });
    expect(await screen.findByText(/L5 · "burst allowance"/)).toBeTruthy();
    fireEvent.click(button(/^Delete note on line 5/));
    await waitFor(() => expect(calls.filter((c) => c.path === SPEC.slice(4))).toHaveLength(2));
    expect(calls).toContainEqual({ method: "DELETE", path: `${NOTES}/6` });
  });

  it("shows why a note could not be changed", async () => {
    show({ [SPEC]: makeSpec(), [`DELETE ${NOTES}/6`]: refuse(409, "a job is running") });
    fireEvent.click(await screen.findByText("[delete]"));
    expect(await screen.findByText("a job is running")).toBeTruthy();
  });

  it("counts the ones the last revision resolved", async () => {
    show({ [SPEC]: makeSpec({ prev: PREV }) });
    await screen.findByText("TASK.md");
    expect(document.querySelector(".resolved")?.textContent).toBe("✓ 1 resolved in the last revision");
  });
});

describe("revise", () => {
  it("runs the job, shows its output and reloads the spec at the end", async () => {
    const answers: Answers = { [SPEC]: makeSpec(), ...jobAnswers };
    const calls = show(answers);
    await screen.findByText("TASK.md");
    fireEvent.click(button("⟳ revise with 1 note"));
    await screen.findByText("colony spec-feature rate-limiting --continue");
    expect(calls).toContainEqual({
      method: "POST",
      path: "/api/jobs",
      body: {
        cmd: "spec-feature",
        args: ["rate-limiting"],
        fields: { continue: "true", provider: "deepseek" },
      },
    });
    expect(button("⟳ revise with 1 note").disabled).toBe(true);
    TestEventSource.latest.send("job", { id: "j1", line: "\x1b[36mRevising\x1b[0m", seq: 1 });
    expect(screen.getByText("Revising")).toBeTruthy();

    answers[SPEC] = makeSpec({ task: "# revised\n", prev: TASK });
    TestEventSource.latest.send("job", { id: "j1", exit_code: 0, error: "" });
    expect(await screen.findByText("# revised")).toBeTruthy();
    expect(button("⟳ revise with 0 notes").disabled).toBe(true);
  });
});

describe("split", () => {
  it("starts at once if there are no parts", async () => {
    const calls = show({ [SPEC]: makeSpec(), ...jobAnswers });
    await screen.findByText("TASK.md");
    fireEvent.click(button("split into parts"));
    await waitFor(() =>
      expect(calls.find((c) => c.method === "POST")?.body).toMatchObject({
        fields: { split: "true", provider: "deepseek" },
      }),
    );
  });

  it("draws the parts and asks before replacing them", async () => {
    const calls = show({ [SPEC]: makeSpec({ parts: PARTS }), ...jobAnswers });
    await screen.findByText("TASK.md");
    const tree = document.querySelector(".split pre")!.textContent;
    expect(tree).toContain(" └──▶ 02 token-bucket");
    expect(tree).toContain("critical path 01 → 02 → 03 → 04 · parallel width 1");

    fireEvent.click(button("[re-split]"));
    fireEvent.click(button("keep"));
    expect(screen.queryByText(/replace 4 parts/)).toBeNull();
    expect(calls.some((c) => c.method === "POST")).toBe(false);

    fireEvent.click(button("[re-split]"));
    fireEvent.click(button("replace"));
    await waitFor(() =>
      expect(calls.find((c) => c.method === "POST")?.body).toMatchObject({
        fields: { split: "true", force: "true" },
      }),
    );
  });

  it("shows a loader instead of the tree while it splits", async () => {
    const splitting = makeJob({ argv: ["spec-feature", "rate-limiting", "--split", "--force"] });
    sessionStorage.setItem("colony.specs.job.rate-limiting", "j1");
    show({ [SPEC]: makeSpec({ parts: PARTS }), "GET /api/jobs/j1": splitting });
    expect(await screen.findByText(/splitting into parts/)).toBeTruthy();
    expect(screen.queryByText(/critical path/)).toBeNull();
  });

  it("keeps the tree while another job runs", async () => {
    sessionStorage.setItem("colony.specs.job.rate-limiting", "j1");
    show({ [SPEC]: makeSpec({ parts: PARTS }), "GET /api/jobs/j1": makeJob() });
    expect(await screen.findByText(/critical path/)).toBeTruthy();
    expect(screen.queryByText(/splitting into parts/)).toBeNull();
  });
});

describe("missing files", () => {
  it("waits for a draft started elsewhere", async () => {
    const answers: Answers = { "GET /api/jobs/j1": makeJob() };
    show(answers);
    expect(await screen.findByText(/no spec named rate-limiting/)).toBeTruthy();
    answers["GET /api/jobs/j1"] = makeJob({ running: false, exit_code: 0 });
    answers[SPEC] = makeSpec();
    TestEventSource.latest.send("job", { id: "j1", exit_code: 0, error: "" });
    expect(await screen.findByText("TASK.md")).toBeTruthy();
  });

  it("shows the parts of a spec without TASK.md", async () => {
    show({ [SPEC]: makeSpec({ task: null, parts: PARTS }) });
    expect(await screen.findByText("this spec has no TASK.md")).toBeTruthy();
    expect(button("[re-split]").disabled).toBe(true);
  });

  it("shows other errors", async () => {
    show({ [SPEC]: refuse(500, "internal error") });
    expect(await screen.findByText("internal error")).toBeTruthy();
  });
});

describe("job output", () => {
  it("stays after a failure and goes away after a success", async () => {
    const running = makeJob({ lines: ["some output"], last_seq: 1 });
    sessionStorage.setItem("colony.specs.job.rate-limiting", "j1");
    show({ [SPEC]: makeSpec(), "GET /api/jobs/j1": { ...running, running: false, exit_code: 0 } });
    expect(await screen.findByText(/finished/)).toBeTruthy();
    expect(screen.queryByText("some output")).toBeNull();
    const failed = { ...running, id: "j2", running: false, exit_code: 1, error: "exit status 1" };
    stubApi({ [SPEC]: makeSpec(), "GET /api/jobs/j2": failed });
    TestEventSource.latest.send("job", { id: "j2", exit_code: 1, error: "exit status 1" });
    expect(await screen.findByText(/failed: exit status 1/)).toBeTruthy();
    expect(screen.getByText("some output")).toBeTruthy();
  });
});
