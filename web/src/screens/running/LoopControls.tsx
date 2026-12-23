import { useCallback, useEffect, useState } from "react";
import { api } from "../../app/api";
import type { State } from "../../app/types";
import { errorText } from "../inbox/errors";
import { useLoad } from "../specs/useSpecs";
import { useShortcuts } from "../task/useShortcuts";
import { loopFields } from "./boards";
import "./running.css";

interface Props {
  state: State;
  /** Whether s stops the loop; the button always does. */
  stopKey?: boolean;
}

/** The loop's status, with the buttons to stop, kill and start it. */
export function LoopControls({ state, stopKey = true }: Props) {
  const { label, pid } = state.loop;
  const queued = state.tasks.filter((t) => t.state === "open" || t.state === "needs-fix").length;
  const running = label === "running";
  // It may have been started with other arguments since, so ask again then.
  const loadArgs = useCallback(
    async (signal: AbortSignal) =>
      (await api<{ args: string[] }>("/api/loop/args", { signal })).args,
    [label],
  );
  const { data: args, error: argsError } = useLoad(loadArgs);
  const [sending, setSending] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setNote(null);
    setError(null);
  }, [label]);

  async function send(path: string, done: string, body?: unknown) {
    if (sending) return;
    setSending(true);
    setNote(null);
    setError(null);
    try {
      await api(path, { method: "POST", body });
      setNote(done);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSending(false);
    }
  }

  const stop = () => void send("/api/loop/stop", "stopping after the current task");
  const kill = () => void send("/api/loop/kill", "kill signal sent");
  const start =
    args && (() => void send("/api/loop/start", "start requested", { fields: loopFields(args) }));
  // A capital K, as in the TUI, so that a mistyped k does not end the run.
  useShortcuts(running ? { s: stopKey ? stop : undefined, K: kill } : { l: start ?? undefined }, "screen");

  const problem = error ?? argsError;
  return (
    <section className="loop-controls" aria-label="loop">
      <span className={running ? "active" : label}>
        {running && (
          <span className="dot" aria-hidden="true">
            ●{" "}
          </span>
        )}
        loop {label}
      </span>
      {running ? (
        <>
          <span className="dim">pid {pid}</span>
          <button type="button" disabled={sending} onClick={stop}>
            {stopKey && "s · "}stop after current
          </button>
          <button type="button" className="danger" disabled={sending} onClick={kill}>
            K · kill
          </button>
        </>
      ) : (
        <>
          <button type="button" disabled={sending || !start} onClick={start ?? undefined}>
            l · start with last args
          </button>
          {queued > 0 && <span>{queued} queued, waiting for the loop to start</span>}
          {args && <span className="dim">colony {args.join(" ")}</span>}
        </>
      )}
      {note && <span role="status">{note}</span>}
      {problem && (
        <span role="status" className="error">
          {problem}
        </span>
      )}
    </section>
  );
}
