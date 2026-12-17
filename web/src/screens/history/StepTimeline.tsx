import { useCallback, useState } from "react";
import { api } from "../../app/api";
import type { Session, Step } from "../../app/types";
import { decisionBadge, formatDuration, stepOutput } from "./sessions";
import { usePolled } from "./usePolled";

const BAR_CELLS = 24;

/** The steps of one session; each opens to show its output. */
export function StepTimeline({ session }: { session: Session }) {
  const load = useCallback(
    async (signal: AbortSignal) => {
      const path = `/api/sessions/${encodeURIComponent(session.id)}/steps`;
      return (await api<{ steps: Step[] }>(path, { signal })).steps;
    },
    // Also load the last steps once the session has ended.
    [session.id, session.status],
  );
  const { data: steps, error } = usePolled(load, session.status === "running");
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set());

  function toggle(id: number) {
    const next = new Set(open);
    if (!next.delete(id)) next.add(id);
    setOpen(next);
  }

  if (error) {
    return (
      <p role="status" className="error">
        {error}
      </p>
    );
  }
  if (!steps) return null;
  if (steps.length === 0) return <p className="empty">no steps recorded</p>;
  const longest = Math.max(1, ...steps.map((s) => s.duration_ms));
  return (
    <ol className="timeline">
      {steps.map((step) => (
        <StepRow
          key={step.id}
          step={step}
          longest={longest}
          open={open.has(step.id)}
          onToggle={() => toggle(step.id)}
        />
      ))}
    </ol>
  );
}

interface RowProps {
  step: Step;
  longest: number;
  open: boolean;
  onToggle: () => void;
}

function StepRow({ step, longest, open, onToggle }: RowProps) {
  const { icon, tone } = decisionBadge(step.decision);
  const output = stepOutput(step);
  const cells = Math.max(1, Math.round((step.duration_ms / longest) * BAR_CELLS));
  return (
    <li>
      <button type="button" aria-expanded={open} onClick={onToggle}>
        <span className="marker" aria-hidden="true">
          {open ? "▾" : "▸"}
        </span>
        <span className="num">
          {step.step_num}
          {step.sub_step}
        </span>
        <span className="role">{step.role || step.agent_id || "—"}</span>
        <span className={`badge ${tone}`}>
          {icon} {step.decision || "no decision"}
        </span>
        <span className="duration">{formatDuration(step.duration_ms)}</span>
        <span className="bar" aria-hidden="true">
          <span className={tone}>{"█".repeat(cells)}</span>
          {"·".repeat(BAR_CELLS - cells)}
        </span>
      </button>
      {open && <pre>{output || "no output recorded"}</pre>}
    </li>
  );
}
