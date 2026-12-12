import type { State } from "../../app/types";

export interface QueueStatus {
  label: string;
  /** Whether some of its tasks are not finished. */
  active: boolean;
}

/** What became of a spec in the task queue, where its group has its name. */
export function queueStatus(state: State | null, slug: string): QueueStatus {
  const group = state?.groups
    .filter((g) => g.name === slug)
    .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))[0];
  const tasks = state?.tasks.filter((t) => group && t.group_id === group.id) ?? [];
  if (tasks.length === 0) return { label: "not queued", active: false };
  const done = tasks.filter((t) => t.state === "done").length;
  if (done === tasks.length) return { label: "built", active: false };
  return { label: `queued · ${done}/${tasks.length} done`, active: true };
}

/** The language of the newest task, as a guess for the next one. */
export function latestLang(state: State | null): string {
  const tasks = [...(state?.tasks ?? [])].sort(
    (a, b) => Date.parse(b.created_at) - Date.parse(a.created_at),
  );
  return tasks.find((t) => t.lang)?.lang ?? "";
}
