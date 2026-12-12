import { fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { EventsProvider } from "../../app/events";
import { matchRoute } from "../../app/router";
import { routes } from "../../app/routes";
import { TestEventSource } from "../../test/eventSource";
import { refuse, stubApi, type Answers } from "../inbox/testApi";
import { Specs } from "./Specs";
import { makeJob, makeSpec, PREV } from "./testData";
import type { SpecSummary } from "./types";
import { useSpecCount } from "./useSpecs";

const summary = (slug: string, overrides: Partial<SpecSummary> = {}): SpecSummary => ({
  slug,
  has_task: true,
  has_plan: false,
  parts: 0,
  updated_at: "2026-12-12T14:23:05.123+07:00",
  ...overrides,
});

function show(answers: Answers, slug?: string) {
  const calls = stubApi(answers);
  render(
    <EventsProvider>
      <Specs params={{ slug }} onClose={() => {}} />
    </EventsProvider>,
  );
  return calls;
}
const rows = () =>
  screen.getAllByRole("listitem").map((li) => [...li.children].map((c) => c.textContent));

beforeEach(() => {
  TestEventSource.install();
  sessionStorage.clear();
});

describe("route", () => {
  it.each(["/specs", "/specs/auth"])("opens for %s", (path) => {
    expect(matchRoute(routes, path)?.route.component).toBe(Specs);
  });

  it("opens the studio for a slug", async () => {
    show({ "GET /api/specs/rate-limiting": makeSpec() }, "rate-limiting");
    expect(await screen.findByText("TASK.md")).toBeTruthy();
  });
});

it("counts the specs for the nav, and again after a job", async () => {
  const answers: Answers = { "GET /api/specs": { specs: [summary("a")] } };
  stubApi(answers);
  const { result } = renderHook(useSpecCount, { wrapper: EventsProvider });
  expect(result.current).toBeUndefined();
  await waitFor(() => expect(result.current).toBe(1));
  answers["GET /api/specs"] = { specs: [summary("a"), summary("b")] };
  TestEventSource.latest.send("job", { id: "j", exit_code: 0, error: "" });
  await waitFor(() => expect(result.current).toBe(2));
});

describe("list", () => {
  it("shows revision, parts and queue state", async () => {
    show({
      "GET /api/specs": {
        specs: [
          summary("auth", { parts: 4 }),
          summary("broken"),
          summary("parts-only", { has_task: false, parts: 1 }),
        ],
      },
      "GET /api/specs/auth": makeSpec({ prev: PREV }),
      "GET /api/specs/broken": refuse(500, "internal error"),
    });
    await screen.findByText("auth");
    expect(rows()).toEqual([
      ["auth", "rev 02+", "4 parts", "not queued", "2026-12-12 14:23"],
      ["broken", "rev ?", "not split", "not queued", "2026-12-12 14:23"],
      ["parts-only", "no TASK.md", "1 part", "not queued", "2026-12-12 14:23"],
    ]);
  });

  it("says if there are none, or why they cannot be listed", async () => {
    show({ "GET /api/specs": { specs: [] } });
    expect(await screen.findByText("no specs yet")).toBeTruthy();
  });

  it("shows an error", async () => {
    show({ "GET /api/specs": refuse(500, "internal error") });
    expect(await screen.findByText("internal error")).toBeTruthy();
  });
});

describe("new spec", () => {
  const LIST = { "GET /api/specs": { specs: [summary("rate-limit-the-api")] } };
  const argv = ["spec-feature", "limits"];
  const slug = () => screen.getByLabelText<HTMLInputElement>("name");
  const type = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } });

  async function open(answers: Answers) {
    const calls = show({ ...LIST, ...answers });
    await screen.findByText("rate-limit-the-api");
    fireEvent.click(screen.getByRole("button", { name: "+ new spec" }));
    return calls;
  }

  it("names the spec after its text until the name is edited", async () => {
    await open({});
    type("what to build", "Rate limit the API");
    expect(slug().value).toBe("rate-limit-the-api-2");
    type("name", "limits");
    type("what to build", "Something else");
    expect(slug().value).toBe("limits");
  });

  it("drafts from text and dropped files, then opens the spec", async () => {
    const running = makeJob({ argv });
    const calls = await open({ "POST /api/jobs": running, "GET /api/jobs/j1": running });
    type("what to build", "Rate limit");
    type("name", "limits");
    type("provider", "anthropic");
    fireEvent.drop(screen.getByRole("form"), {
      dataTransfer: { files: [new File(["more"], "more.md")] },
    });
    await screen.findByText("more.md");
    fireEvent.click(screen.getByRole("button", { name: "❯ draft" }));
    await screen.findByText("colony spec-feature limits");
    expect(calls.find((c) => c.method === "POST")?.body).toEqual({
      cmd: "spec-feature",
      args: ["limits"],
      fields: { provider: "anthropic" },
      files: [
        { name: "requirements.md", content: "Rate limit" },
        { name: "more.md", content: "more" },
      ],
    });
    TestEventSource.latest.send("job", { id: "j1", exit_code: 0, error: "" });
    await waitFor(() => expect(window.location.hash).toBe("#/specs/limits"));
  });

  it("keeps the text if the draft fails", async () => {
    const running = makeJob({ argv });
    await open({ "POST /api/jobs": running, "GET /api/jobs/j1": running });
    type("what to build", "Rate limit");
    fireEvent.click(screen.getByRole("button", { name: "❯ draft" }));
    await screen.findByText("colony spec-feature limits");
    TestEventSource.latest.send("job", { id: "j1", exit_code: 1, error: "exit status 1" });
    expect(screen.getByText(/failed: exit status 1/)).toBeTruthy();
    expect(screen.getByLabelText<HTMLTextAreaElement>("what to build").value).toBe("Rate limit");
    expect(window.location.hash).toBe("");
  });

  it("needs text or a file, and rejects one that is not text", async () => {
    await open({});
    const draft = screen.getByRole<HTMLButtonElement>("button", { name: "❯ draft" });
    expect(draft.disabled).toBe(true);
    const input = screen.getByLabelText("Requirement files");
    fireEvent.change(input, { target: { files: [new File([new Uint8Array([0xff])], "a.pdf")] } });
    expect(await screen.findByText("a.pdf is not a text file")).toBeTruthy();
    fireEvent.change(input, { target: { files: [new File(["x"], "Login flow.md")] } });
    await screen.findByText("Login flow.md");
    expect(slug().value).toBe("login-flow");
    expect(draft.disabled).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Remove Login flow.md" }));
    expect(draft.disabled).toBe(true);
  });
});
