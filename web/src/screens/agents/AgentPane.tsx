import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type FormEvent,
  type RefObject,
} from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import type { ScreenProps } from "../../app/router";
import { shortId } from "../../app/state";
import { formatDuration } from "../history/sessions";
import { errorText } from "../inbox/errors";
import { parseLogLine } from "../inbox/logLine";
import { cellState, stripAnsi, taskHref, taskTitle } from "../inbox/tasks";
import { useLoad } from "../specs/useSpecs";
import { useShortcuts } from "../task/useShortcuts";
import { useAgentLog, type AgentLine } from "./useAgentLog";
import "./agents.css";

/** An entry of GET /api/agents. */
interface Agent {
  task: string;
  /** Null until the task's session is recorded. */
  started_at: string | null;
}

/** The live output of one task's agent, beside the screen it was opened from. */
export function AgentPane({ params, onClose }: ScreenProps) {
  const id = params.id ?? "";
  return <Pane key={id} id={id} onClose={onClose} />;
}

function Pane({ id, onClose }: { id: string; onClose: () => void }) {
  const { state } = useEvents();
  const task = state?.tasks.find((t) => t.id === id);
  const running = task?.state === "running";
  const paused = task?.state === "paused";
  const { lines, error: logError } = useAgentLog(id);
  const panel = useRef<HTMLElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const message = useRef<HTMLInputElement>(null);
  const [follow, setFollow] = useState(true);
  // A stop or continue was sent, and the task has not changed state yet.
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const previous = document.activeElement;
    panel.current?.focus();
    return () => {
      if (previous instanceof HTMLElement) previous.focus();
    };
  }, []);

  useEffect(() => {
    setPending(false);
    setError(null);
  }, [task?.state]);

  // The continue box takes height from the log, hence the dependency on paused.
  useLayoutEffect(() => {
    if (follow && body.current) body.current.scrollTop = body.current.scrollHeight;
  }, [lines, follow, paused]);

  async function send(action: "stop" | "continue", payload?: { message: string }) {
    if (pending) return;
    setPending(true);
    setError(null);
    panel.current?.focus(); // what had the focus is disabled or gone soon
    try {
      await api(`/api/tasks/${encodeURIComponent(id)}/${action}`, { method: "POST", body: payload });
    } catch (err) {
      setError(errorText(err));
      setPending(false);
    }
  }

  const stop = () => void send("stop");
  const toggleFollow = () => setFollow((on) => !on);
  const focusMessage = () => message.current?.focus();
  useShortcuts(
    {
      // Never closes the pane: a late press would stop the agent instead.
      Escape: running ? stop : undefined,
      c: paused ? focusMessage : undefined,
      f: toggleFollow,
      q: onClose,
    },
    "overlay",
  );

  const problem = error ?? logError;
  return (
    <aside
      ref={panel}
      role="dialog"
      aria-label={`agent ${shortId(id)}`}
      tabIndex={-1}
      className="agent-pane"
    >
      <header>
        {task && (
          <span className={cellState(task)}>
            {paused ? (
              "‖ paused"
            ) : (
              <>
                <span className={running ? "dot" : undefined} aria-hidden="true">
                  ●
                </span>
                {!running && ` ${task.state}`}
              </>
            )}
          </span>
        )}
        <h1>
          <a className="id" href={taskHref(id)} title={id}>
            {shortId(id)}
          </a>
          {task && ` · ${taskTitle(task)}`}
        </h1>
        {running && <Elapsed id={id} />}
        <div className="actions">
          {running && (
            <button type="button" className="stop" disabled={pending} onClick={stop}>
              {pending ? "stopping…" : "esc · stop"}
            </button>
          )}
          {paused && (
            <button type="button" className="primary" disabled={pending} onClick={focusMessage}>
              c · continue…
            </button>
          )}
          <button type="button" aria-pressed={follow} onClick={toggleFollow}>
            f · follow
          </button>
          <button type="button" onClick={onClose}>
            q · close
          </button>
        </div>
      </header>
      {problem && (
        <p role="status" className="error">
          {problem}
        </p>
      )}
      {/* The rows share the look, and the styles, of the inbox's log tail. */}
      <div
        ref={body}
        role="log"
        aria-live="off"
        aria-label="agent output"
        tabIndex={0}
        className="output log-tail"
      >
        {lines?.map(({ seq, line }) => <Row key={seq} line={line} />)}
        {lines?.length === 0 && <p className="empty">no output from this agent yet</p>}
      </div>
      {paused && (
        <ContinueBox
          input={message}
          sending={pending}
          onSubmit={(text) => void send("continue", { message: text })}
          onLeave={() => panel.current?.focus()}
        />
      )}
    </aside>
  );
}

const Row = memo(function Row({ line }: { line: AgentLine["line"] }) {
  if (stripAnsi(line).trim() === "") return null;
  const { time, tag, tone, message } = parseLogLine(line);
  return (
    <div className="line" title={message}>
      {time && <span className="time">{time} </span>}
      <span className={tone}>{tag.padEnd(6)}</span> {message}
    </div>
  );
});

/** How long the agent has been running; empty until its session is known. */
function Elapsed({ id }: { id: string }) {
  const { state } = useEvents();
  // The session is recorded a moment after the task starts, which sends a state.
  const load = useCallback(
    (signal: AbortSignal) => api<{ agents: Agent[] }>("/api/agents", { signal }),
    [state],
  );
  const { data, error } = useLoad(load);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const startedAt = data?.agents.find((a) => a.task === id)?.started_at;
  if (error) return <span className="error">{error}</span>;
  if (!startedAt) return null;
  return <span className="elapsed">{formatDuration(now - Date.parse(startedAt))}</span>;
}

interface ContinueBoxProps {
  input: RefObject<HTMLInputElement>;
  sending: boolean;
  onSubmit: (message: string) => void;
  /** Called on esc, so that the shortcuts work again. */
  onLeave: () => void;
}

function ContinueBox({ input, sending, onSubmit, onLeave }: ContinueBoxProps) {
  const [text, setText] = useState("");
  function submit(event: FormEvent) {
    event.preventDefault();
    onSubmit(text.trim());
  }
  return (
    <div className="continue">
      <p className="paused">
        <span aria-hidden="true">── </span>
        paused by you · worktree kept
        <span aria-hidden="true"> ──</span>
      </p>
      <form onSubmit={submit}>
        <span className="chevron" aria-hidden="true">
          ❯
        </span>
        <input
          ref={input}
          aria-label="Message to the agent"
          autoComplete="off"
          placeholder="tell it what to do next (optional)"
          value={text}
          readOnly={sending}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") onLeave();
          }}
        />
        <button type="submit" disabled={sending}>
          {sending ? "continuing…" : "↵ continue"}
        </button>
      </form>
    </div>
  );
}
