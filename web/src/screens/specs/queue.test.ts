import { describe, expect, it } from "vitest";
import type { Group } from "../../app/types";
import { makeState, makeTask } from "../../test/fixtures";
import { latestLang, queueStatus } from "./queue";

const group = (id: string, name: string, created_at = "2026-12-12T08:00:00Z"): Group => ({
  id,
  name,
  created_at,
  epic_branch: `feature/${name}`,
  base_branch: "main",
  lang: "go",
  state: "open",
  pr_url: "",
  updated_at: null,
});

describe("queueStatus", () => {
  it("is not queued without a group of that name, or if its tasks are gone", () => {
    const none = { label: "not queued", active: false };
    expect(queueStatus(null, "auth")).toEqual(none);
    expect(queueStatus(makeState([makeTask({ group_id: "g" })]), "auth")).toEqual(none);
    expect(queueStatus(makeState([], { groups: [group("g", "auth")] }), "auth")).toEqual(none);
  });

  it("counts the finished tasks", () => {
    const tasks = [makeTask({ group_id: "g", state: "done" }), makeTask({ group_id: "g" })];
    const state = makeState(tasks, { groups: [group("g", "auth")] });
    expect(queueStatus(state, "auth")).toEqual({ label: "queued · 1/2 done", active: true });
  });

  it("goes by the newest group", () => {
    const groups = [group("old", "auth"), group("new", "auth", "2026-12-12T09:00:00Z")];
    const tasks = [makeTask({ group_id: "old" }), makeTask({ group_id: "new", state: "done" })];
    expect(queueStatus(makeState(tasks, { groups }), "auth").label).toBe("built");
  });
});

describe("latestLang", () => {
  it("is that of the newest task that has one", () => {
    const tasks = [
      makeTask({ lang: "go", created_at: "2026-12-12T08:00:00Z" }),
      makeTask({ lang: "python", created_at: "2026-12-12T09:00:00Z" }),
      makeTask({ lang: "", created_at: "2026-12-12T10:00:00Z" }),
    ];
    expect(latestLang(makeState(tasks))).toBe("python");
    expect(latestLang(null)).toBe("");
  });
});
