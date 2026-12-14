import type { State, Task } from "../app/types";

/** A queued task; override what the test is about. */
export function makeTask(overrides: Partial<Task> = {}): Task {
  return {
    id: "T-040",
    description: "rate limit middleware",
    state: "open",
    spec_path: "",
    base_branch: "main",
    gate_overrides: [],
    lang: "go",
    cycle_count: 0,
    last_feedback: "",
    review_feedback: "",
    block_tool: "",
    block_hint: "",
    block_attempts: 0,
    branch: "",
    pr_url: "",
    group_id: "",
    depends_on: [],
    created_at: "2026-12-12T08:00:00Z",
    updated_at: null,
    deleted_at: null,
    ...overrides,
  };
}

export const blockedTask = makeTask({
  id: "T-039",
  description: "token store migration",
  state: "blocked",
  cycle_count: 3,
});

/** A state holding tasks, with the counts the server would derive from them. */
export function makeState(tasks: Task[] = [], overrides: Partial<State> = {}): State {
  return {
    loop: { label: "running", pid: 4242 },
    counts: {
      agents: tasks.filter((t) => t.state === "running").length,
      blocked: tasks.filter((t) => t.state === "blocked").length,
      shipped_24h: tasks.filter((t) => t.state === "done").length,
    },
    tasks,
    deleted_tasks: [],
    groups: [],
    ...overrides,
  };
}
