import { allTasks } from "../../app/state";
import type { State, Task } from "../../app/types";

/** A task's text in one line. Parts of a group have no description, only a file. */
export function taskTitle(task: Task): string {
  const line = task.description.trim().split("\n")[0];
  return line || partName(task.spec_path) || "untitled";
}

function partName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1).replace(/\.[^.]*$/, "");
}

/** Link to the task drawer. */
export function taskHref(id: string): string {
  return `#/task/${encodeURIComponent(id)}`;
}

/** When the task last changed, for sorting. */
function changedAt(item: { created_at: string; updated_at: string | null }): number {
  return Date.parse(item.updated_at ?? item.created_at);
}

export function newestFirst(tasks: Task[]): Task[] {
  return [...tasks].sort((a, b) => changedAt(b) - changedAt(a));
}

/** "#88" from a pull request URL, or "PR" if it has another form. */
export function prLabel(url: string): string {
  const number = /\/pull\/(\d+)/.exec(url)?.[1];
  return number ? `#${number}` : "PR";
}

/** The right-hand side of a blocked card's header. */
export function blockMeta(task: Task): string {
  const gate = /\b(format|lint|vet|typecheck|test|build) failed\b/.exec(task.last_feedback)?.[1];
  const parts = [gate && `gate:${gate}`, task.cycle_count > 0 && `cycle ${task.cycle_count}`];
  return parts.filter(Boolean).join(" · ");
}

export interface Diagnosis {
  /** Likely cause in plain words; empty if nobody looked into it yet. */
  cause: string;
  nextStep: string;
  /** The raw gate, review or agent output that blocked the task. */
  output: string;
}

const CAUSE = "Likely cause: ";
const NEXT_STEP = "\nNext step: ";

/**
 * Splits a blocked task's feedback into the output and the explanation that
 * blockTask in pkg/cmd/loop.go appends to it.
 */
export function storedDiagnosis(feedback: string): Diagnosis {
  const text = stripAnsi(feedback).trim();
  const at = text.lastIndexOf(CAUSE);
  if (at < 0) return { cause: "", nextStep: "", output: text };
  const output = text.slice(0, at).trim();
  const explanation = text.slice(at + CAUSE.length);
  const next = explanation.lastIndexOf(NEXT_STEP);
  const cause = (next < 0 ? explanation : explanation.slice(0, next)).trim();
  return {
    // For a block it does not recognise, the loop repeats the output here.
    cause: cause === output ? "" : cause,
    nextStep: next < 0 ? "" : explanation.slice(next + NEXT_STEP.length).trim(),
    output,
  };
}

/** Removes terminal colour codes. */
export function stripAnsi(text: string): string {
  return text.replace(/\x1b\[[0-9;]*[A-Za-z]/g, "");
}

export type CellState = "done" | "working" | "blocked" | "paused" | "queued" | "deleted";

export function cellState(task: Task): CellState {
  // A finished task has shipped, whether or not it was deleted afterwards.
  if (task.deleted_at && task.state !== "done") return "deleted";
  switch (task.state) {
    case "done":
    case "blocked":
    case "paused":
      return task.state;
    case "running":
      return "working";
    default:
      return "queued"; // open, or sent back and waiting for the loop
  }
}

/** How many days the hive keeps a finished or deleted task after its last change. */
export const HIVE_DAYS = 30;

/** The hive's tasks in creation order: all live ones and the recent past. */
export function hiveTasks(state: State, now: number): Task[] {
  const oldest = now - HIVE_DAYS * 24 * 60 * 60 * 1000;
  const lastChange = (t: Task) => Math.max(changedAt(t), Date.parse(t.deleted_at ?? t.created_at));
  return allTasks(state)
    .filter((t) => (t.state !== "done" && !t.deleted_at) || lastChange(t) >= oldest)
    .sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at));
}
