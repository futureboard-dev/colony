import type { State, Task } from "../../app/types";
import { agentHref } from "../agents/openAgent";
import {
  laneName,
  laneStatus,
  segments,
  spanOf,
  timeAxis,
  trackCells,
  type Kind,
  type Lane,
  type Span,
} from "./lanes";
import { useLanes } from "./useLanes";

const LEGEND: [Kind, string][] = [
  ["build", "build"],
  ["ok", "gate ok"],
  ["fail", "gate fail"],
  ["review", "review/escalate"],
];

/** One row per running or recent session, on a common time axis. */
export function AgentLanes({ state }: { state: State | null }) {
  const { data, error } = useLanes(state);
  const span = data && data.lanes.length > 0 ? spanOf(data.lanes, data.now) : null;
  return (
    <section className="lanes" aria-label="agents">
      <div className="lane">
        <h2 className="name divider">
          <span aria-hidden="true">── </span>
          <span className="label">agents</span>
        </h2>
        {span && (
          <span className="track axis" aria-hidden="true">
            <span>{timeAxis(span)}</span>
          </span>
        )}
        <span className="status" />
      </div>
      {span &&
        data?.lanes.map((lane) => (
          <LaneRow
            key={lane.session.id}
            lane={lane}
            span={span}
            task={state?.tasks.find((t) => t.id === lane.session.task_id)}
          />
        ))}
      {data && !span && <p className="empty">no agent ran in the last 30 minutes</p>}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
      {span && (
        <div className="legend">
          {LEGEND.map(([kind, label]) => (
            <span key={kind}>
              <span className={kind} aria-hidden="true">
                █
              </span>{" "}
              {label}
            </span>
          ))}
        </div>
      )}
    </section>
  );
}

function LaneRow({ lane, span, task }: { lane: Lane; span: Span; task: Task | undefined }) {
  const name = laneName(lane.session);
  const { text, tone } = laneStatus(lane, task);
  const content = (
    <>
      <span className="name" title={name}>
        {name}
      </span>
      <span className="track" aria-hidden="true">
        <Track lane={lane} span={span} paused={tone === "paused"} />
      </span>
      <span className={`status ${tone}`}>{text}</span>
    </>
  );
  const id = lane.session.task_id;
  if (!id) return <div className="lane">{content}</div>;
  return (
    <a className="lane" href={agentHref(id)}>
      {content}
    </a>
  );
}

function Track({ lane, span, paused }: { lane: Lane; span: Span; paused: boolean }) {
  const parts = segments(trackCells(lane, span));
  // A paused lane's last bar ends with the pause sign.
  const last = paused ? parts.findLastIndex((p) => p.kind !== null) : -1;
  return (
    <span>
      {parts.map(({ kind, length }, i) => (
        <span key={i} className={kind ?? undefined}>
          {(kind ? "█" : "·").repeat(i === last ? length - 1 : length)}
          {i === last && <span className="paused">‖</span>}
        </span>
      ))}
    </span>
  );
}
