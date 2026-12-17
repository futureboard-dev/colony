import { useState } from "react";
import type { Task } from "../../app/types";

export const SKIPPED_KEY = "colony.inbox.skipped";

/** Skipped task ids, each with the task's updated_at at that moment. */
type Skipped = Record<string, string>;

/**
 * Remembers skipped tasks for this browser tab. A task counts as skipped until
 * it changes: even if it is blocked again by the time the inbox sees it, its
 * updated_at has moved on.
 */
export function useSkipped(): { isSkipped: (task: Task) => boolean; skip: (task: Task) => void } {
  const [skipped, setSkipped] = useState(read);
  return {
    isSkipped: (task) => skipped[task.id] === version(task),
    skip: (task) => {
      const next = { ...skipped, [task.id]: version(task) };
      sessionStorage.setItem(SKIPPED_KEY, JSON.stringify(next));
      setSkipped(next);
    },
  };
}

function version(task: Task): string {
  return task.updated_at ?? "";
}

function read(): Skipped {
  try {
    const stored: unknown = JSON.parse(sessionStorage.getItem(SKIPPED_KEY) ?? "{}");
    return typeof stored === "object" && stored !== null ? (stored as Skipped) : {};
  } catch {
    return {};
  }
}
