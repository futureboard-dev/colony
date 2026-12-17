import { useEffect, useState } from "react";
import { formatDuration } from "../history/sessions";
import { Divider } from "../inbox/Divider";
import type { QueueStatus } from "./queue";
import { buildTree } from "./tree";
import type { Part } from "./types";

interface Props {
  parts: Part[];
  queue: QueueStatus;
  disabled: boolean;
  /** When the running split started, or null if none runs. */
  splitting: string | null;
  /** force replaces the existing parts. */
  onSplit: (force: boolean) => void;
}

/** The parts as a dependency tree, and the button that makes them. */
export function Split({ parts, queue, disabled, splitting, onSplit }: Props) {
  const [confirming, setConfirming] = useState(false);
  const count = `${parts.length} ${parts.length === 1 ? "part" : "parts"}`;
  if (splitting !== null) {
    return (
      <section className="split" data-stage="split" aria-label="Split">
        <Divider label="split preview"> · splitting</Divider>
        <Loom startedAt={splitting} />
      </section>
    );
  }
  if (parts.length === 0) {
    return (
      <section className="split" data-stage="split" aria-label="Split">
        <Divider label="split preview"> · not split</Divider>
        <p className="dim">optional: queue + loop builds the parts one by one, or the whole spec if it is not split.</p>
        <button type="button" disabled={disabled} onClick={() => onSplit(false)}>
          split into parts
        </button>
      </section>
    );
  }
  const { rows, critical, width, problems } = buildTree(parts);
  return (
    <section className="split" data-stage="split" aria-label="Split">
      <Divider label="split preview">
        {` · ${count} · ${queue.label} `}
        <button
          type="button"
          className="link"
          disabled={disabled || confirming}
          onClick={() => setConfirming(true)}
        >
          [re-split]
        </button>
      </Divider>
      {confirming && (
        <div className="confirm" role="group" aria-label="Confirm re-split">
          <span>
            replace {count}?{queue.active && " The queued tasks read these files."}
          </span>
          <button
            type="button"
            disabled={disabled}
            onClick={() => {
              setConfirming(false);
              onSplit(true);
            }}
          >
            replace
          </button>
          <button type="button" autoFocus onClick={() => setConfirming(false)}>
            keep
          </button>
        </div>
      )}
      <pre>
        {rows.map((row, i) => (
          <span key={i}>
            {row.prefix}
            <span className="accent">{row.num}</span> {row.name}
            <span className="dim">
              {row.pad}
              {row.deps}
              {"\n"}
            </span>
          </span>
        ))}
        {critical.length > 0 && (
          <span className="dim">
            critical path {critical.join(" → ")} · parallel width {width}
          </span>
        )}
      </pre>
      {problems.map((problem) => (
        <p key={problem} className="error">
          {problem}
        </p>
      ))}
    </section>
  );
}

/** A tree shape that stands in for the parts while they are drafted. */
const GHOST = ["01 ░░░░░░░░░░░", " ├──▶ 02 ░░░░░░░░░", " └──▶ 03 ░░░░░░░░░░░░", "      └──▶ 04 ░░░░░░"];

/** The tree being drawn, again and again, until the split ends. */
function Loom({ startedAt }: { startedAt: string }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const since = Date.parse(startedAt);
  return (
    <div className="loom" role="status">
      <pre aria-hidden="true">
        {GHOST.map((row, i) => (
          <span key={i}>{row}</span>
        ))}
      </pre>
      <p>
        <span className="accent dot" aria-hidden="true">
          ●
        </span>{" "}
        splitting into parts{" "}
        <span className="dim">{Number.isNaN(since) ? "" : formatDuration(now - since)}</span>
      </p>
      <p className="dim">the tree appears here when the parts are written. This can take a few minutes.</p>
    </div>
  );
}
