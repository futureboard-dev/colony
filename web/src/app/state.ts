import type { State, Task } from "./types";

const HOUR_MS = 60 * 60 * 1000;
const SPARK_GLYPHS = "▁▂▃▄▅▆▇";

/** The part of a task id worth showing: ids are UUIDs, cut as in the TUI queue. */
export function shortId(id: string): string {
  return id.slice(0, 8);
}

/** Every task including the deleted ones, for views of the past. */
export function allTasks(state: State): Task[] {
  return [...state.tasks, ...state.deleted_tasks];
}

export function blockedTasks(state: State): Task[] {
  return state.tasks.filter((t) => t.state === "blocked");
}

/** Finished tasks with a pull request to review. */
export function readyTasks(state: State): Task[] {
  return state.tasks.filter((t) => t.state === "done" && t.pr_url !== "");
}

/** The inbox's "needs you" list: blocked tasks, then pull requests. */
export function needsYou(state: State): Task[] {
  return [...blockedTasks(state), ...readyTasks(state)];
}

/** Tasks finished in each two-hour slot of the last 24h, oldest first. */
export function throughput24h(state: State, now: number): number[] {
  const slots = new Array<number>(12).fill(0);
  for (const task of allTasks(state)) {
    if (task.state !== "done" || !task.updated_at) continue;
    // Clamp so that a server clock slightly ahead still counts as now.
    const age = Math.max(0, now - Date.parse(task.updated_at));
    const slot = 11 - Math.floor(age / (2 * HOUR_MS));
    if (slot >= 0) slots[slot]! += 1;
  }
  return slots;
}

/** Draws values as bar glyphs scaled to the largest one. */
export function sparkline(values: number[]): string {
  const max = Math.max(1, ...values);
  const top = SPARK_GLYPHS.length - 1;
  return values.map((v) => SPARK_GLYPHS[Math.ceil((v / max) * top)]).join("");
}

/** Formats a duration as HH:MM:SS; hours may exceed 99. */
export function formatUptime(ms: number): string {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
}
