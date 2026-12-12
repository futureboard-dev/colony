import type { State, Task } from "../../app/types";
import { formatDuration } from "../history/sessions";
import type { Lane, Tone } from "../inbox/lanes";

/** One craft or swarm run, as in pkg/server/running.go. */
export interface Run {
  id: string;
  kind: string;
  language: string;
  model: string;
  mode: string;
  branch: string;
  status: string;
  approved: number;
  rejected: number;
  started_at: string;
  finished_at: string | null;
}

/** Something the Running screen can show: a task group or a run. */
export type Board =
  | { kind: "tasks"; id: string; name: string; active: number; tasks: Task[] }
  | { kind: "run"; id: string; name: string; active: number; run: Run };

/** The board of tasks that belong to no group. */
export const UNGROUPED = "ungrouped";

/** Every group with tasks, the unfinished tasks without one, and every run, latest activity first. */
export function boards(state: State, runs: Run[]): Board[] {
  const list: Board[] = runs.map((run) => ({
    kind: "run",
    id: run.id,
    name: `${run.kind} · ${run.id.replace(`${run.kind}-`, "")}`,
    active: Date.parse(run.finished_at ?? run.started_at),
    run,
  }));
  const add = (id: string, name: string, tasks: Task[], since = -Infinity) => {
    if (tasks.length === 0) return;
    const times = tasks.map((t) => Date.parse(t.updated_at ?? t.created_at));
    list.push({ kind: "tasks", id, name, tasks, active: Math.max(since, ...times) });
  };
  for (const group of state.groups) {
    const tasks = state.tasks.filter((t) => t.group_id === group.id);
    add(group.id, group.name, tasks, Date.parse(group.updated_at ?? group.created_at));
  }
  const known = new Set(state.groups.map((g) => g.id));
  add(
    UNGROUPED,
    "tasks without a group",
    state.tasks.filter((t) => !known.has(t.group_id) && t.state !== "done"),
  );
  return list.sort((a, b) => b.active - a.active);
}

/** A run as a lane. It records no steps, so the whole run is one build. */
export function runLane(run: Run): Lane {
  const { id, kind, status, started_at, finished_at } = run;
  return {
    session: { id, type: "mission", mission_name: kind, task_id: "", status, started_at, finished_at },
    steps: finished_at
      ? [
          {
            id: 0,
            session_id: id,
            step_num: 1,
            sub_step: "",
            agent_id: kind,
            role: "builder",
            input_text: "",
            output_json: "",
            decision: "",
            output: "",
            duration_ms: Date.parse(finished_at) - Date.parse(started_at),
            started_at,
            finished_at,
          },
        ]
      : [],
  };
}

/** The right-hand text of a run's lane. */
export function runStatus(run: Run, now: number): { text: string; tone: Tone } {
  const end = run.finished_at ? Date.parse(run.finished_at) : now;
  const time = formatDuration(end - Date.parse(run.started_at));
  const tones: Record<string, Tone> = { running: "accent", complete: "ok", blocked: "alarm" };
  return { text: `${run.status} · ${time}`, tone: tones[run.status] ?? "dim" };
}

/** What is known about a run besides its status. */
export function runFacts(run: Run): string {
  const reviewed = run.approved + run.rejected > 0;
  return [
    run.language,
    run.mode,
    run.model,
    run.branch,
    reviewed && `${run.approved} approved, ${run.rejected} rejected`,
  ]
    .filter(Boolean)
    .join(" · ");
}

/** Turns recorded loop arguments back into the fields that the start endpoint takes. */
export function loopFields(args: string[]): Record<string, string> {
  const fields: Record<string, string> = {};
  let flag = "";
  for (const arg of args.slice(1)) {
    if (arg.startsWith("--")) {
      flag = arg.slice(2);
      fields[flag] = "true"; // unless a value follows
    } else if (flag) {
      fields[flag] = arg;
      flag = "";
    }
  }
  return fields;
}
