import { useId, useState } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import { allTasks, shortId } from "../../app/state";
import type { Session, Task } from "../../app/types";
import { Divider } from "../inbox/Divider";
import { taskHref, taskTitle } from "../inbox/tasks";
import {
  applySessions,
  formatDuration,
  formatTime,
  SESSION_TYPES,
  sessionBadge,
  sessionDuration,
  SORTS,
  type SessionsFilter,
  type Sort,
} from "./sessions";
import { StepTimeline } from "./StepTimeline";
import { usePolled } from "./usePolled";
import "./history.css";

/** How many rows are added at a time. */
export const PAGE = 200;

async function fetchSessions(signal: AbortSignal): Promise<Session[]> {
  return (await api<{ sessions: Session[] }>("/api/sessions", { signal })).sessions;
}

/** Every agent session, and what happened in the selected one. */
export function History() {
  const { state } = useEvents();
  const { data: sessions, error } = usePolled(fetchSessions);
  const [filter, setFilter] = useState<SessionsFilter>({
    type: "",
    status: "",
    taskId: "",
    sort: "started",
  });
  const [limit, setLimit] = useState(PAGE);
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const now = Date.now();
  const shown = applySessions(sessions ?? [], filter, now);
  const selected = shown.find((s) => s.id === selectedId);
  const tasks = state ? allTasks(state) : [];
  const taskOf = (id: string) => tasks.find((t) => t.id === id);
  const count = sessions && shown.length < sessions.length ? `${shown.length} of ${sessions.length}` : shown.length;

  // Offer only what occurs, plus the current choice.
  const values = (pick: (s: Session) => string, current: string) =>
    [...new Set([...(sessions ?? []).map(pick), current])].filter(Boolean);
  const taskLabel = (id: string) => {
    const task = taskOf(id);
    return task ? `${shortId(id)} · ${taskTitle(task)}` : shortId(id);
  };
  const set = (change: Partial<SessionsFilter>) => {
    setFilter({ ...filter, ...change });
    setLimit(PAGE);
  };

  return (
    <div className="history">
      <Divider level={1} label="history">{` (${count})`}</Divider>
      <div className="filters">
        <Choice label="type" value={filter.type} onChange={(type) => set({ type })}>
          {SESSION_TYPES.map((type) => [type, type])}
        </Choice>
        <Choice label="status" value={filter.status} onChange={(status) => set({ status })}>
          {values((s) => s.status, filter.status)
            .sort()
            .map((status) => [status, status])}
        </Choice>
        <Choice label="task" value={filter.taskId} onChange={(taskId) => set({ taskId })}>
          {values((s) => s.task_id, filter.taskId).map((id) => [id, taskLabel(id)])}
        </Choice>
        <Choice
          label="sort"
          required
          value={filter.sort}
          onChange={(sort) => set({ sort: sort as Sort })}
        >
          {SORTS.map((sort) => [sort, sort])}
        </Choice>
      </div>
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
      {sessions && shown.length === 0 && (
        <p className="empty">
          {sessions.length === 0 ? "no sessions yet" : "no sessions match the filter"}
        </p>
      )}
      {shown.length > 0 && (
        <div className="table">
          <table>
            <thead>
              <tr>
                {["session", "type", "status", "task", "duration", "started"].map((name) => (
                  <th key={name} scope="col">
                    {name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {shown.slice(0, limit).map((session) => (
                <Row
                  key={session.id}
                  session={session}
                  task={taskOf(session.task_id)}
                  duration={formatDuration(sessionDuration(session, now))}
                  selected={session === selected}
                  onSelect={() => setSelectedId(session === selected ? null : session.id)}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {shown.length > limit && (
        <button type="button" className="more" onClick={() => setLimit(limit + PAGE)}>
          load more ({shown.length - limit})
        </button>
      )}
      {selected && (
        <section aria-label="steps">
          <Divider label="steps">{` · ${selected.id}`}</Divider>
          <StepTimeline key={selected.id} session={selected} />
        </section>
      )}
    </div>
  );
}

interface RowProps {
  session: Session;
  task: Task | undefined;
  duration: string;
  selected: boolean;
  onSelect: () => void;
}

function Row({ session, task, duration, selected, onSelect }: RowProps) {
  const { icon, tone } = sessionBadge(session.status);
  return (
    <tr className={selected ? "selected" : undefined}>
      <td>
        <button type="button" aria-pressed={selected} title={session.id} onClick={onSelect}>
          {session.id}
        </button>
      </td>
      <td>{session.type}</td>
      <td className={tone}>
        {icon} {session.status}
      </td>
      <td>
        {session.task_id ? (
          <a href={taskHref(session.task_id)} title={task && taskTitle(task)}>
            {shortId(session.task_id)}
          </a>
        ) : (
          "—"
        )}
      </td>
      <td>{duration}</td>
      <td>{formatTime(session.started_at)}</td>
    </tr>
  );
}

interface ChoiceProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  /** Leaves out "all". */
  required?: boolean;
  /** Values with their text. */
  children: [string, string][];
}

function Choice({ label, value, onChange, required, children }: ChoiceProps) {
  const id = useId();
  return (
    <span>
      <label htmlFor={id}>{label}</label>
      <select id={id} value={value} onChange={(event) => onChange(event.target.value)}>
        {!required && <option value="">all</option>}
        {children.map(([option, text]) => (
          <option key={option} value={option}>
            {text}
          </option>
        ))}
      </select>
    </span>
  );
}
