import { shortId } from "../../app/state";
import type { Session, Step, Task } from "../../app/types";

/** Width of a lane's track in glyphs. */
export const CELLS = 120;
const MAX_LANES = 6;
const MINUTE_MS = 60_000;
/** How long a finished session stays listed; also the shortest time shown. */
export const RECENT_MS = 30 * MINUTE_MS;
const MAX_SPAN_MS = 180 * MINUTE_MS;

export type Kind = "build" | "ok" | "fail" | "review";
export type Tone = "ok" | "alarm" | "accent" | "review" | "paused" | "dim";

export interface Lane {
  session: Session;
  steps: Step[];
}

/** The stretch of time the tracks show, in epoch milliseconds. */
export interface Span {
  start: number;
  end: number;
}

/** Running sessions, then recently finished ones. Expects newest first. */
export function visibleSessions(sessions: Session[], now: number): Session[] {
  const running = sessions.filter((s) => s.status === "running");
  const recent = sessions.filter(
    (s) => s.status !== "running" && s.finished_at && now - Date.parse(s.finished_at) <= RECENT_MS,
  );
  return [...running, ...recent].slice(0, MAX_LANES);
}

/** Covers every lane up to now, within limits. */
export function spanOf(lanes: Lane[], now: number): Span {
  const oldest = Math.min(...lanes.map((l) => Date.parse(l.session.started_at)));
  const length = Math.min(MAX_SPAN_MS, Math.max(RECENT_MS, now - oldest));
  return { start: now - length, end: now };
}

export function laneName(session: Session): string {
  if (session.type === "escalation") return "escalate";
  const name = session.mission_name.replace(/^(loop|retry-gate)-/, "");
  // The loop falls back to the task id for a task without a usable name.
  return name === session.task_id ? shortId(name) : name;
}

function stepKind(step: Step, session: Session): Kind {
  if (step.role === "gate") return step.decision === "APPROVED" ? "ok" : "fail";
  if (step.role === "review" || session.type === "escalation") return "review";
  return "build";
}

/** What a running session does now. A step is only recorded once it ends. */
function currentPhase({ session, steps }: Lane): { text: string; kind: Kind } {
  if (session.type === "escalation") return { text: "escalated", kind: "review" };
  // A resumed session still has the steps of its earlier runs.
  const started = Date.parse(session.started_at);
  const last = steps.filter((s) => Date.parse(s.started_at) >= started).at(-1);
  if (last?.role === "gate") {
    return last.decision === "APPROVED"
      ? { text: "reviewing", kind: "review" }
      : { text: "fixing", kind: "build" };
  }
  if (last?.role === "builder" || last?.role === "fixer") return { text: "at the gate", kind: "build" };
  return { text: "building", kind: "build" };
}

/** The kind of step shown in each glyph of the track; null is idle. */
export function trackCells(lane: Lane, span: Span): (Kind | null)[] {
  const { session, steps } = lane;
  const cells = new Array<Kind | null>(CELLS).fill(null);
  const bars = steps.map((step) => ({
    from: Date.parse(step.started_at),
    to: Date.parse(step.finished_at ?? step.started_at),
    kind: stepKind(step, session),
  }));
  if (session.status === "running") {
    const from = Math.max(Date.parse(session.started_at), ...bars.map((b) => b.to));
    bars.push({ from, to: span.end, kind: currentPhase(lane).kind });
  }
  // Shortest last, so that a gate failing within a second is still visible.
  bars.sort((a, b) => b.to - b.from - (a.to - a.from));
  const scale = CELLS / (span.end - span.start);
  for (const { from, to, kind } of bars) {
    if (to < span.start || from > span.end) continue;
    const first = Math.min(CELLS - 1, Math.max(0, Math.floor((from - span.start) * scale)));
    const end = Math.min(CELLS, Math.max(first + 1, Math.round((to - span.start) * scale)));
    cells.fill(kind, first, end);
  }
  return cells;
}

/** Joins equal neighbours, so that a track needs few elements. */
export function segments(cells: (Kind | null)[]): { kind: Kind | null; length: number }[] {
  const out: { kind: Kind | null; length: number }[] = [];
  for (const kind of cells) {
    const last = out.at(-1);
    if (last && last.kind === kind) last.length++;
    else out.push({ kind, length: 1 });
  }
  return out;
}

/** The right-aligned text of a lane. */
export function laneStatus(lane: Lane, task: Task | undefined): { text: string; tone: Tone } {
  const { session } = lane;
  const { text, tone } = outcome(lane, task);
  return { text: session.task_id ? `${shortId(session.task_id)} · ${text}` : text, tone };
}

function outcome(lane: Lane, task: Task | undefined): { text: string; tone: Tone } {
  const { session } = lane;
  if (session.status === "running") {
    const { text, kind } = currentPhase(lane);
    return { text, tone: kind === "review" ? "review" : "accent" };
  }
  switch (task?.state) {
    case "done":
      return { text: task.pr_url ? "pr opened" : "done", tone: "ok" };
    case "blocked":
      return { text: "blocked", tone: "alarm" };
    case "paused":
      return { text: "‖ paused", tone: "paused" };
    default:
      return { text: session.status, tone: "dim" };
  }
}

/** The time axis, as wide as a track: round times on a ruler that ends now. */
export function timeAxis({ start, end }: Span): string {
  const minutes = (end - start) / MINUTE_MS;
  const step = ([15, 30, 60].find((m) => minutes / m <= 4) ?? 60) * MINUTE_MS;
  const ruler = new Array<string>(CELLS).fill("─");
  ruler.splice(CELLS - 4, 4, ..." now");
  // Round to local time; offsets are whole quarter hours.
  const offset = new Date(end).getTimezoneOffset() * MINUTE_MS;
  for (let t = Math.ceil((start - offset) / step) * step + offset; t < end; t += step) {
    const label = ` ${clock(t)} `;
    const at = Math.floor(((t - start) / (end - start)) * CELLS);
    if (at + label.length < CELLS - 4) ruler.splice(at, label.length, ...label);
  }
  return ruler.join("");
}

function clock(time: number): string {
  const date = new Date(time);
  return [date.getHours(), date.getMinutes()].map((n) => String(n).padStart(2, "0")).join(":");
}
