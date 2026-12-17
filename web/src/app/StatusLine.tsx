import { useEffect, useState } from "react";
import { formatUptime } from "./state";
import type { State } from "./types";

/** Top bar: project on the left, live counts on the right. */
export function StatusLine({ state }: { state: State | null }) {
  const project = state?.project;
  return (
    <header className="status-line">
      <span className="brand">colony</span>
      {project && <span>{project.path}</span>}
      {project && <span>⎇ {project.branch}</span>}
      {state && (
        <span className="counts">
          <Counts state={state} />
          {project && <Uptime since={project.started_at} />}
        </span>
      )}
    </header>
  );
}

function Counts({ state }: { state: State }) {
  const { agents, blocked, shipped_24h } = state.counts;
  const paused = state.tasks.filter((t) => t.state === "paused").length;
  return (
    <>
      <span>
        <span className={agents > 0 ? "live dot" : undefined} aria-hidden="true">
          ●
        </span>{" "}
        {agents} {agents === 1 ? "agent" : "agents"}
      </span>
      {blocked > 0 && <span className="blocked">{blocked} blocked</span>}
      {paused > 0 && <span className="paused">{paused} paused</span>}
      <span>{shipped_24h} shipped/24h</span>
    </>
  );
}

function Uptime({ since }: { since: string }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return <span>up {formatUptime(now - Date.parse(since))}</span>;
}
