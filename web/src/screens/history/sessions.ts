import type { Session, Step } from "../../app/types";
import { stripAnsi } from "../inbox/tasks";

/** The values of control.SessionType. */
export const SESSION_TYPES = ["loop", "retry-gate", "escalation", "mission"];
export const SORTS = ["started", "duration", "status"] as const;
export type Sort = (typeof SORTS)[number];

/** Same fields as control.SessionsFilter; an empty string means all. */
export interface SessionsFilter {
  type: string;
  status: string;
  taskId: string;
  sort: Sort;
}

/** Filters and sorts sessions exactly like control.ApplySessions. */
export function applySessions(
  sessions: Session[],
  filter: SessionsFilter,
  now: number,
): Session[] {
  const newest = (a: Session, b: Session) => Date.parse(b.started_at) - Date.parse(a.started_at);
  const order = {
    started: newest,
    duration: (a: Session, b: Session) => sessionDuration(b, now) - sessionDuration(a, now),
    status: (a: Session, b: Session) =>
      a.status === b.status ? newest(a, b) : a.status < b.status ? -1 : 1,
  };
  return sessions
    .filter(
      (s) =>
        (!filter.type || s.type === filter.type) &&
        (!filter.status || s.status === filter.status) &&
        (!filter.taskId || s.task_id === filter.taskId),
    )
    .sort(order[filter.sort]);
}

/** How long a session took, or has been running. */
export function sessionDuration(session: Session, now: number): number {
  const end = session.finished_at ? Date.parse(session.finished_at) : now;
  return end - Date.parse(session.started_at);
}

/** "45s", "2m03s" or "1h05m". */
export function formatDuration(ms: number): string {
  const seconds = Math.floor(ms / 1000);
  if (seconds <= 0) return ms > 0 ? "<1s" : "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m${pad(seconds % 60)}s`;
  return `${Math.floor(minutes / 60)}h${pad(minutes % 60)}m`;
}

/** Local "2026-12-12 14:23". */
export function formatTime(time: string): string {
  const date = new Date(time);
  const pad = (n: number) => String(n).padStart(2, "0");
  const day = [date.getFullYear(), pad(date.getMonth() + 1), pad(date.getDate())].join("-");
  return `${day} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export interface Badge {
  icon: string;
  tone: "ok" | "alarm" | "accent" | "dim";
}

export function sessionBadge(status: string): Badge {
  switch (status) {
    case "completed":
    case "complete":
    case "done":
      return { icon: "✓", tone: "ok" };
    case "failed":
    case "error":
      return { icon: "✗", tone: "alarm" };
    case "running":
      return { icon: "●", tone: "accent" };
    default:
      return { icon: "·", tone: "dim" };
  }
}

export function decisionBadge(decision: string): Badge {
  switch (decision) {
    case "APPROVED":
      return { icon: "✓", tone: "ok" };
    case "REJECTED":
      return { icon: "✗", tone: "alarm" };
    default:
      return { icon: "·", tone: "dim" };
  }
}

/**
 * The text a step produced. Only failed gates fill the output column; for every
 * other step it is inside the stored envelope.
 */
export function stepOutput(step: Step): string {
  return stripAnsi(step.output.trim() || envelopeText(step.output_json)).trim();
}

function envelopeText(json: string): string {
  let envelope: unknown;
  try {
    envelope = JSON.parse(json);
  } catch {
    return json; // empty, or plain text
  }
  if (typeof envelope !== "object" || envelope === null) return String(envelope ?? "");
  const { feedback, output } = envelope as { feedback?: unknown; output?: unknown };
  const parts = [feedback, output].filter((part) => part !== undefined && part !== null);
  return parts
    .map((part) => (typeof part === "string" ? part : JSON.stringify(part, null, 2)))
    .filter(Boolean)
    .join("\n\n");
}
