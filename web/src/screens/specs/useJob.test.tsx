import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EventsProvider } from "../../app/events";
import { TestEventSource } from "../../test/eventSource";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { makeJob } from "./testData";
import { useJob, type Job } from "./useJob";

const REQUEST = { cmd: "spec-feature", args: ["rate-limiting"] };

function show(answers: Answers, slug?: string) {
  const calls = stubApi(answers);
  const onExit = vi.fn<(job: Job) => void>();
  const view = renderHook(() => useJob(onExit, slug), { wrapper: EventsProvider });
  return { calls, onExit, ...view };
}
const send = (data: unknown) => TestEventSource.latest.send("job", data);

beforeEach(() => {
  TestEventSource.install();
  sessionStorage.clear();
});

describe("useJob", () => {
  it("collects the lines of its job and reports the exit once", async () => {
    const answers = { "POST /api/jobs": makeJob(), "GET /api/jobs/j1": makeJob() };
    const { result, onExit } = show(answers);
    await act(() => result.current.start(REQUEST));
    expect(result.current.busy).toBe(true);
    send({ id: "j1", line: "one", seq: 1 });
    send({ id: "other", line: "not mine", seq: 2 });
    send({ id: "j1", line: "one", seq: 1 });
    send({ id: "j1", line: "two", seq: 2 });
    expect(result.current.job?.lines).toEqual(["one", "two"]);
    send({ id: "j1", exit_code: 1, error: "exit status 1" });
    send({ id: "j1", exit_code: 1, error: "exit status 1" });
    expect(result.current).toMatchObject({ busy: false, job: { exit_code: 1, running: false } });
    expect(onExit).toHaveBeenCalledTimes(1);
  });

  it("catches an exit sent before the start response arrived", async () => {
    const ended = makeJob({ running: false, exit_code: 0, lines: ["x"], last_seq: 1 });
    const { result, onExit } = show({ "POST /api/jobs": makeJob(), "GET /api/jobs/j1": ended });
    await act(() => result.current.start(REQUEST));
    await waitFor(() => expect(onExit).toHaveBeenCalledWith(ended));
  });

  it("fetches the job again after a gap and after a reconnect", async () => {
    const answers: Answers = { "POST /api/jobs": makeJob(), "GET /api/jobs/j1": makeJob() };
    const { result, calls } = show(answers);
    await act(() => result.current.start(REQUEST));
    answers["GET /api/jobs/j1"] = makeJob({ lines: ["a", "b", "c"], last_seq: 3 });
    send({ id: "j1", line: "c", seq: 3 });
    await waitFor(() => expect(result.current.job?.lines).toEqual(["a", "b", "c"]));
    const before = calls.length;
    TestEventSource.latest.fail("lost");
    TestEventSource.latest.open();
    await waitFor(() => expect(calls.length).toBe(before + 1));
  });

  it("ends a job the server no longer knows", async () => {
    const { result, onExit } = show({ "POST /api/jobs": makeJob() });
    await act(() => result.current.start(REQUEST));
    await waitFor(() => expect(result.current.job?.error).toBe("colony serve was restarted"));
    expect(onExit).toHaveBeenCalledTimes(1);
  });

  it("reports why a job could not be started", async () => {
    const { result } = show({ "POST /api/jobs": refuse(409, "a job is already running") });
    await act(async () => expect(await result.current.start(REQUEST)).toBeNull());
    expect(result.current).toMatchObject({ busy: false, job: null, error: "a job is already running" });
  });
});

describe("useJob with a slug", () => {
  it("picks up a job on that spec started elsewhere, and no other", async () => {
    const { result, calls } = show(
      {
        "GET /api/jobs/j1": makeJob({ lines: ["hi"], last_seq: 1 }),
        "GET /api/jobs/j2": makeJob({ id: "j2", argv: ["spec-feature", "auth"] }),
      },
      "rate-limiting",
    );
    send({ id: "j2", line: "x", seq: 1 });
    send({ id: "j2", line: "y", seq: 2 });
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(result.current.job).toBeNull();
    send({ id: "j1", line: "hi", seq: 1 });
    await waitFor(() => expect(result.current.job?.lines).toEqual(["hi"]));
  });

  it("finds its job again after the screen was left", async () => {
    const answers = { "POST /api/jobs": makeJob(), "GET /api/jobs/j1": makeJob() };
    const first = show(answers, "rate-limiting");
    await act(() => first.result.current.start(REQUEST));
    first.unmount();
    const second = show(answers, "rate-limiting");
    await waitFor(() => expect(second.result.current.busy).toBe(true));
  });
});
