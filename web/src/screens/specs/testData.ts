import type { Job } from "./useJob";
import type { Part, Spec } from "./types";

export const PREV = [
  "# Feature: Rate limiting",
  "",
  "## Acceptance",
  "- Global limit across all routes",
  '<!-- note: "Global limit" — make it per route -->',
  "- burst allowance TBD",
  "",
].join("\n");

/** Line 6 of the file is a note, so "## Gates" is line 6 on screen but 7 in the file. */
export const TASK = [
  "# Feature: Rate limiting",
  "",
  "## Acceptance",
  "- Limits configured per route",
  "- burst allowance TBD",
  '<!-- note: "burst allowance" — burst = 2× limit -->',
  "## Gates",
  "- go test ./pkg/limit/...",
  "",
].join("\n");

export function makePart(id: string, depends_on: string[] = [], error = ""): Part {
  return { id, depends_on, owns: [], error };
}

/** The tree of design/spec-studio.html. */
export const PARTS = [
  makePart("01-config-schema"),
  makePart("02-token-bucket", ["01-config-schema"]),
  makePart("03-route-middleware", ["01-config-schema", "02-token-bucket"]),
  makePart("04-tests", ["03-route-middleware"]),
];

export function makeSpec(overrides: Partial<Spec> = {}): Spec {
  return { slug: "rate-limiting", task: TASK, prev: null, plan: null, parts: [], ...overrides };
}

export function makeJob(overrides: Partial<Job> = {}): Job {
  return {
    id: "j1",
    cmd: "spec-feature",
    argv: ["spec-feature", "rate-limiting", "--continue"],
    running: true,
    lines: [],
    last_seq: 0,
    exit_code: null,
    error: "",
    ...overrides,
  };
}
