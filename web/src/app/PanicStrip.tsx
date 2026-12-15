import { HaltTimer } from "./HaltTimer";
import { shortId } from "./state";
import type { Task } from "./types";

interface Props {
  blocked: Task[];
  /** Called with the task the "jump to it" link points at. */
  onJump: (taskId: string) => void;
}

/** Alarm bar, rendered only while at least one task is blocked. */
export function PanicStrip({ blocked, onJump }: Props) {
  const first = blocked[0];
  if (!first) return null;
  return (
    <div role="alert" className="panic-strip">
      <span className="chip panic">▲ WARNING</span>
      {first.updated_at && <HaltTimer since={first.updated_at} />}
      <span>{describe(first, blocked.length - 1)}</span>
      <a href="#/inbox" onClick={() => onJump(first.id)}>
        jump to it ↓
      </a>
    </div>
  );
}

function describe(task: Task, others: number): string {
  const id = shortId(task.id);
  const cycles = task.cycle_count;
  const parts = [
    cycles > 0
      ? `${id} halted after ${cycles} fix ${cycles === 1 ? "cycle" : "cycles"}`
      : `${id} halted`,
    ...(others > 0 ? [`${others} more blocked`] : []),
    "input required",
  ];
  return parts.join(" · ");
}
