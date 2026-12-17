import type { Group } from "../../app/types";
import type { Run } from "./boards";

export function makeGroup(overrides: Partial<Group> = {}): Group {
  return {
    id: "g1",
    name: "rate-limiting",
    epic_branch: "feature/rate-limiting",
    base_branch: "main",
    lang: "go",
    state: "open",
    pr_url: "",
    created_at: "2026-12-12T08:00:00Z",
    updated_at: null,
    ...overrides,
  };
}

/** A craft run in progress. */
export function makeRun(overrides: Partial<Run> = {}): Run {
  return {
    id: "craft-1",
    kind: "craft",
    language: "go",
    model: "",
    mode: "",
    branch: "",
    status: "running",
    approved: 0,
    rejected: 0,
    started_at: "2026-12-12T07:00:00Z",
    finished_at: null,
    ...overrides,
  };
}
