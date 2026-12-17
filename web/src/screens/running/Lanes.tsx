import { segments, timeAxis, trackCells, type Kind, type Lane, type Span, type Tone } from "../inbox/lanes";

export interface LaneRow {
  lane: Lane;
  name: string;
  text: string;
  tone: Tone;
  href?: string;
}

interface Props {
  rows: LaneRow[];
  span: Span;
  /** Whether the span ends now, as the time axis says it does. */
  live: boolean;
}

const LEGEND: [Kind, string][] = [
  ["build", "build"],
  ["ok", "gate ok"],
  ["fail", "gate fail"],
  ["review", "review/escalate"],
];

/** The given lanes in the look of the inbox, whose styles they share. */
export function Lanes({ rows, span, live }: Props) {
  return (
    <div className="lanes">
      {live && (
        <div className="lane" aria-hidden="true">
          <span className="name" />
          <span className="track axis">
            <span>{timeAxis(span)}</span>
          </span>
          <span className="status" />
        </div>
      )}
      {rows.map((row) => (
        <Row key={row.lane.session.id} row={row} span={span} />
      ))}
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
    </div>
  );
}

function Row({ row: { lane, name, text, tone, href }, span }: { row: LaneRow; span: Span }) {
  const parts = segments(trackCells(lane, span));
  // A paused lane's last bar ends with the pause sign.
  const last = tone === "paused" ? parts.findLastIndex((p) => p.kind !== null) : -1;
  const content = (
    <>
      <span className="name" title={name}>
        {name}
      </span>
      <span className="track" aria-hidden="true">
        <span>
          {parts.map(({ kind, length }, i) => (
            <span key={i} className={kind ?? undefined}>
              {(kind ? "█" : "·").repeat(i === last ? length - 1 : length)}
              {i === last && <span className="paused">‖</span>}
            </span>
          ))}
        </span>
      </span>
      <span className={`status ${tone}`}>{text}</span>
    </>
  );
  if (!href) return <div className="lane">{content}</div>;
  return (
    <a className="lane" href={href}>
      {content}
    </a>
  );
}
