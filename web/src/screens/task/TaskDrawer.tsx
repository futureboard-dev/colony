import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import type { ScreenProps } from "../../app/router";
import { shortId } from "../../app/state";
import type { Session, Task } from "../../app/types";
import { formatDuration, formatTime, sessionBadge, sessionDuration } from "../history/sessions";
import { Divider } from "../inbox/Divider";
import { errorText } from "../inbox/errors";
import { cellState, prLabel, stripAnsi, taskHref, taskTitle, type CellState } from "../inbox/tasks";
import { useLoad } from "../specs/useSpecs";
import { useShortcuts } from "./useShortcuts";
import "./task.css";

interface Detail {
  task: Task;
  sessions: Session[];
}

const ICONS: Record<CellState, string> = {
  done: "✓",
  working: "●",
  blocked: "✗",
  paused: "‖",
  queued: "·",
  deleted: "–",
};

/** One task with everything known about it, beside the screen it was opened from. */
export function TaskDrawer({ params, onClose }: ScreenProps) {
  const id = params.id ?? "";
  return <Drawer key={id} id={id} onClose={onClose} />;
}

function Drawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { state } = useEvents();
  const url = `/api/tasks/${encodeURIComponent(id)}`;
  // A state event means that something changed, so it also loads the task again.
  const load = useCallback((signal: AbortSignal) => api<Detail>(url, { signal }), [url, state]);
  const { data, error: loadError, reload } = useLoad(load);
  const panel = useRef<HTMLElement>(null);
  const [sending, setSending] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [warning, setWarning] = useState<string | null>(null);

  useEffect(() => {
    const previous = document.activeElement;
    panel.current?.focus();
    return () => {
      if (previous instanceof HTMLElement) previous.focus();
    };
  }, []);

  async function send(request: () => Promise<void>) {
    if (sending) return;
    setSending(true);
    setError(null);
    try {
      await request();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSending(false);
      setConfirming(false);
      panel.current?.focus(); // the button may be disabled or gone now
    }
  }

  const change = (action: string) =>
    void send(async () => {
      await api(`${url}/${action}`, { method: "POST" });
      reload();
    });
  const remove = () =>
    void send(async () => {
      const body = await api<{ warning: string }>(url, { method: "DELETE" });
      if (body.warning) setWarning(body.warning);
      else onClose();
    });
  const cancel = () => {
    setConfirming(false);
    panel.current?.focus();
  };

  const task = warning === null ? data?.task : undefined;
  const actions = task && !task.deleted_at
    ? [
        { key: "r", verb: "retry", off: task.state === "open", run: () => change("retry") },
        { key: "b", verb: "block", off: task.state === "blocked", run: () => change("block") },
        { key: "d", verb: "mark done", off: task.state === "done", run: () => change("done") },
        { key: "x", verb: "delete…", off: false, run: () => setConfirming(true) },
      ]
    : [];
  useShortcuts(
    confirming
      ? { y: remove, n: cancel, Escape: cancel }
      : {
          Escape: onClose,
          ...Object.fromEntries(actions.filter((a) => !a.off).map((a) => [a.key, a.run])),
        },
    "overlay",
  );

  const problem = error ?? (warning === null ? loadError : null);
  return (
    <aside ref={panel} role="dialog" aria-label={`task ${shortId(id)}`} tabIndex={-1} className="task-drawer">
      <header>
        {task && (
          <span className={`state ${cellState(task)}`}>
            {ICONS[cellState(task)]} {task.state}
            {task.deleted_at && " · deleted"}
          </span>
        )}
        <span className="id" title={id}>
          {shortId(id)}
        </span>
        <button type="button" className="close" onClick={onClose}>
          esc · close
        </button>
        {task && <h1>{taskTitle(task)}</h1>}
      </header>
      {actions.length > 0 && !confirming && (
        <div className="actions">
          {actions.map(({ key, verb, off, run }) => (
            <button
              key={key}
              type="button"
              className={key === "x" ? "danger" : undefined}
              disabled={off || sending}
              onClick={run}
            >
              {key} · {verb}
            </button>
          ))}
        </div>
      )}
      {task && confirming && (
        <div className="confirm" role="group" aria-label="Confirm delete">
          <p>
            delete {shortId(id)}
            {task.branch && `, its worktree and the branch ${task.branch}`}? this cannot be undone
          </p>
          <div className="actions">
            <button type="button" className="danger" disabled={sending} onClick={remove}>
              y · delete
            </button>
            <button type="button" autoFocus disabled={sending} onClick={cancel}>
              n · keep
            </button>
          </div>
        </div>
      )}
      {problem && (
        <p role="status" className="error">
          {problem}
        </p>
      )}
      {warning !== null && <p role="status">deleted, but not cleaned up: {warning}</p>}
      {task && data && (
        <>
          <Metadata task={task} group={state?.groups.find((g) => g.id === task.group_id)?.name} />
          <TextSection label="description" text={task.description} empty="no description" />
          <TextSection label="gate feedback" text={task.last_feedback} empty="none" />
          {task.review_feedback && <TextSection label="review feedback" text={task.review_feedback} />}
          <Sessions sessions={data.sessions} />
        </>
      )}
    </aside>
  );
}

function Metadata({ task, group }: { task: Task; group: string | undefined }) {
  const rows: [string, ReactNode][] = [
    ["cycles", task.cycle_count],
    ["lang", task.lang],
    ["base", task.base_branch || "default branch"],
    ["branch", task.branch],
    ["spec", task.spec_path],
    [
      "group",
      task.group_id && (
        <a href={`#/running/${encodeURIComponent(task.group_id)}`}>{group ?? shortId(task.group_id)}</a>
      ),
    ],
    [
      "depends on",
      task.depends_on.length > 0 &&
        task.depends_on.map((id) => (
          <a key={id} href={taskHref(id)}>
            {shortId(id)}
          </a>
        )),
    ],
    ["skips gates", task.gate_overrides.join(", ")],
    ["hint", task.block_hint],
    [
      "pr",
      task.pr_url && (
        <a href={task.pr_url} target="_blank" rel="noreferrer">
          {prLabel(task.pr_url)}
        </a>
      ),
    ],
    ["created", formatTime(task.created_at)],
    ["updated", task.updated_at && formatTime(task.updated_at)],
    ["deleted", task.deleted_at && formatTime(task.deleted_at)],
  ];
  return (
    <section aria-label="metadata">
      <Divider label="metadata" />
      <dl>
        {rows
          .filter(([, value]) => value || value === 0)
          .map(([name, value]) => (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
    </section>
  );
}

function TextSection({ label, text, empty }: { label: string; text: string; empty?: string }) {
  const shown = stripAnsi(text).trim();
  return (
    <section aria-label={label}>
      <Divider label={label} />
      {shown ? <pre>{shown}</pre> : <p className="empty">{empty}</p>}
    </section>
  );
}

function Sessions({ sessions }: { sessions: Session[] }) {
  const now = Date.now();
  return (
    <section aria-label="sessions">
      <Divider label="sessions">{` (${sessions.length})`}</Divider>
      {sessions.length === 0 && <p className="empty">no sessions yet</p>}
      <ul>
        {sessions.map((session) => {
          const { icon, tone } = sessionBadge(session.status);
          return (
            <li key={session.id} title={session.id}>
              <span>{session.type}</span>
              <span className={tone}>
                {icon} {session.status}
              </span>
              <span>{formatDuration(sessionDuration(session, now))}</span>
              <span className="dim">{formatTime(session.started_at)}</span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
