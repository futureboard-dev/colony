import { useEffect, useState } from "react";
import { api } from "../../app/api";
import type { Task } from "../../app/types";
import { errorText } from "./errors";

/** One question and, once it arrives, its answer or why there is none. */
export interface Turn {
  question: string;
  answer?: string;
  /** Who answered, e.g. "crush · deepseek-chat". */
  by?: string;
  error?: string;
}

interface Props {
  /** The task asked about, as currently known; null for the loop log. */
  task: Task | null;
  turns: Turn[];
  onClose: () => void;
}

/** The conversation with the AI about the loop's work. */
export function AskPanel({ task, turns, onClose }: Props) {
  const last = turns.at(-1);
  const canHint = task?.state === "blocked" && last?.answer !== undefined;
  return (
    <section className="ask-panel" aria-label="AI answers" aria-live="polite">
      <div className="caption">
        <span>ask · {task ? `${task.id} ${task.description}` : "loop log"} · read-only</span>
        <button type="button" className="close" onClick={onClose} aria-label="Close answers">
          esc ✕
        </button>
      </div>
      <div className="turns">
        {turns.map((turn, i) => (
          <div key={i} className="turn">
            <p className="question">
              <span className="chevron" aria-hidden="true">
                ?
              </span>{" "}
              {turn.question}
            </p>
            {turn.answer !== undefined && (
              <>
                <p className="answer">{turn.answer}</p>
                <p className="by">{turn.by}</p>
              </>
            )}
            {turn.error && (
              <p role="status" className="error">
                {turn.error}
              </p>
            )}
            {turn.answer === undefined && !turn.error && <Thinking />}
          </div>
        ))}
      </div>
      {canHint && <HintFromAnswer key={turns.length} task={task} answer={last.answer!} />}
    </section>
  );
}

/** Elapsed time while an answer is on its way; reading a worktree is slow. */
function Thinking() {
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setSeconds((s) => s + 1), 1000);
    return () => clearInterval(timer);
  }, []);
  return (
    <p role="status" className="thinking">
      reading the log and worktree… {seconds}s
    </p>
  );
}

/** Sends an answer, edited first, as the hint a blocked task retries with. */
function HintFromAnswer({ task, answer }: { task: Task; answer: string }) {
  const [hint, setHint] = useState<string | null>(null);
  const [state, setState] = useState<"idle" | "sending" | "sent">("idle");
  const [error, setError] = useState<string | null>(null);

  if (state === "sent") {
    return <p role="status">sent · {task.id} is back in the queue with this hint</p>;
  }
  if (hint === null) {
    return (
      <div className="actions">
        <button type="button" onClick={() => setHint(answer)}>
          send as hint to {task.id}…
        </button>
      </div>
    );
  }
  async function send() {
    setState("sending");
    setError(null);
    try {
      await api(`/api/tasks/${task.id}/fix`, { method: "POST", body: { mode: "hint", hint: hint!.trim() } });
      setState("sent");
    } catch (err) {
      setError(errorText(err));
      setState("idle");
    }
  }
  return (
    <div className="hint-form">
      <label>
        hint for {task.id}, edit before sending
        <textarea value={hint} rows={6} onChange={(event) => setHint(event.target.value)} />
      </label>
      <div className="actions">
        <button
          type="button"
          className="primary"
          disabled={state === "sending" || !hint.trim()}
          onClick={() => void send()}
        >
          {state === "sending" ? "sending…" : "send and retry"}
        </button>
        <button type="button" onClick={() => setHint(null)}>
          cancel
        </button>
      </div>
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
    </div>
  );
}
