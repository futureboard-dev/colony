import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { TestEventSource } from "../test/eventSource";
import { blockedTask, makeState, makeTask } from "../test/fixtures";
import { commands } from "./commands";
import { EventsProvider } from "./events";
import { navigate, type Route } from "./router";
import { routes } from "./routes";
import { Shell } from "./Shell";
import type { State } from "./types";

function renderShell(state?: State, table: Route[] = routes) {
  const view = render(
    <EventsProvider>
      <Shell routes={table} commands={commands} />
    </EventsProvider>,
  );
  if (state) TestEventSource.latest.send("state", state);
  return view;
}

async function go(path: string) {
  await act(async () => {
    const changed = new Promise((r) => window.addEventListener("hashchange", r, { once: true }));
    navigate(path);
    await changed;
  });
}

const navText = () =>
  within(screen.getByRole("navigation"))
    .getAllByRole("link")
    .map((a) => a.textContent);

beforeEach(() => TestEventSource.install());

describe("panic strip", () => {
  it("is absent, and nothing blinks, with 0 blocked", () => {
    const { container } = renderShell(makeState([makeTask({ state: "paused" })]));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(container.querySelector(".panic")).toBeNull();
  });

  it("is shown with 1 blocked, and goes away when it is resolved", () => {
    const { container } = renderShell(makeState([blockedTask]));
    expect(screen.getByRole("alert").textContent).toContain(
      "T-039 halted after 3 fix cycles · input required",
    );
    expect(container.querySelectorAll(".panic")).toHaveLength(1);
    TestEventSource.latest.send("state", makeState([{ ...blockedTask, state: "open" }]));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("times the halt of the task it names", () => {
    const halted = { ...blockedTask, updated_at: new Date(Date.now() - 61_000).toISOString() };
    const { container } = renderShell(makeState([halted]));
    expect(container.querySelector(".halt-timer .digits")?.textContent).toMatch(
      /^00:01:0\d\.\d{3}$/,
    );
  });

  it("has no timer when the time of the halt is unknown", () => {
    const { container } = renderShell(makeState([blockedTask]));
    expect(container.querySelector(".halt-timer")).toBeNull();
  });

  it("counts the other blocked tasks", () => {
    const second = makeTask({ id: "T-041", state: "blocked" });
    renderShell(makeState([second, blockedTask]));
    expect(screen.getByRole("alert").textContent).toContain(
      "T-041 halted · 1 more blocked · input required",
    );
  });

  it("jumps from another screen to the task's card in the inbox", async () => {
    const jumped: string[] = [];
    // jsdom has no layout, hence no scrollIntoView.
    Element.prototype.scrollIntoView = function () {
      jumped.push(this.id);
    };
    const table: Route[] = [
      { path: "/inbox", component: () => <article id="task-T-039" tabIndex={-1} /> },
      { path: "/history", component: () => null },
    ];
    window.location.hash = "/history";
    renderShell(makeState([blockedTask]), table);
    fireEvent.click(screen.getByText(/jump to it/));
    await waitFor(() => expect(jumped).toEqual(["task-T-039"]));
    expect(document.activeElement?.id).toBe("task-T-039");
  });
});

describe("tree nav", () => {
  it("lists the screens with counts and marks the home screen", () => {
    const ready = makeTask({ state: "done", pr_url: "https://example.com/pull/1" });
    renderShell(makeState([blockedTask, ready, makeTask({ state: "running" })]));
    expect(navText()).toEqual(["▸ inbox2", "  specs", "  running1", "  history"]);
    expect(screen.getByText("throughput 24h")).toBeTruthy();
  });

  it("has no counts before the first state", () => {
    renderShell();
    expect(navText()).toEqual(["▸ inbox", "  specs", "  running", "  history"]);
  });

  it("marks the screen for a nested path, and inbox for an unknown one", async () => {
    renderShell();
    const current = () => document.querySelector("[aria-current=page]")?.textContent;
    await go("/specs/auth");
    expect(current()).toContain("specs");
    await go("/config");
    expect(current()).toContain("inbox");
  });
});

describe("outlet", () => {
  const table: Route[] = [
    { path: "/inbox", component: () => <p>the inbox</p> },
    { path: "/specs/:slug?", component: ({ params }) => <p>spec {params.slug}</p> },
    {
      path: "/task/:id",
      overlay: true,
      component: ({ params, onClose }) => <button onClick={onClose}>close {params.id}</button>,
    },
  ];

  it("keeps the previous screen under an overlay and returns to it", async () => {
    renderShell(undefined, table);
    await go("/specs/auth");
    await go("/task/T-039");
    expect(screen.getByText("spec auth")).toBeTruthy();
    fireEvent.click(screen.getByText("close T-039"));
    await waitFor(() => expect(screen.queryByText("close T-039")).toBeNull());
    expect(window.location.hash).toBe("#/specs/auth");
  });

  it("puts the home screen under an overlay opened directly", () => {
    window.location.hash = "/task/T-039";
    renderShell(undefined, table);
    expect(screen.getByText("the inbox")).toBeTruthy();
    expect(screen.getByText("close T-039")).toBeTruthy();
  });

  it("shows why the stream is down", () => {
    renderShell();
    TestEventSource.latest.fail("lost");
    expect(screen.getByRole("status").textContent).toContain("connection to colony serve lost");
  });
});

describe("⌘K", () => {
  it.each([{ metaKey: true }, { ctrlKey: true }])("opens the prompt with %j", (modifier) => {
    renderShell();
    fireEvent.keyDown(document.body, { key: "k", ...modifier });
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("goes to the chosen screen and closes", async () => {
    renderShell();
    fireEvent.keyDown(document.body, { key: "k", metaKey: true });
    const input = within(screen.getByRole("dialog")).getByRole("combobox");
    fireEvent.change(input, { target: { value: "history" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await waitFor(() => expect(window.location.hash).toBe("#/history"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("ignores a plain k and keys typed into a field", () => {
    const table: Route[] = [{ path: "/inbox", component: () => <input aria-label="hint" /> }];
    renderShell(undefined, table);
    fireEvent.keyDown(document.body, { key: "k" });
    fireEvent.keyDown(screen.getByLabelText("hint"), { key: "k", metaKey: true });
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

it("every command leads to an existing screen", () => {
  for (const command of commands) {
    command.run();
    const label = window.location.hash.slice(2);
    expect(routes.some((r) => r.nav?.label === label), command.name).toBe(true);
  }
});
