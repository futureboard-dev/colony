import { useId, useState } from "react";
import { api, ApiError } from "../../app/api";
import { useEvents } from "../../app/events";
import { navigate } from "../../app/router";
import { Divider } from "../inbox/Divider";
import { errorText } from "../inbox/errors";
import {
  fieldsFor,
  flagsLine,
  GROUP_FLAGS,
  LOOP_FLAGS,
  MODES,
  type Flag,
  type Mode,
  type Values,
} from "./flags";
import { JobProgress } from "./JobProgress";
import { latestLang, queueStatus } from "./queue";
import { useJob } from "./useJob";

interface Props {
  slug: string;
  hasTask: boolean;
  /** How many parts the spec is split into. */
  parts: number;
  /** Set while a job may be rewriting the spec. */
  disabled: boolean;
}

/** Picks how the spec is built and starts it. */
export function Launch({ slug, hasTask, parts, disabled }: Props) {
  const { state } = useEvents();
  const name = useId();
  const [mode, setMode] = useState<Mode>("queue");
  const [edited, setEdited] = useState<Values>({});
  const [editing, setEditing] = useState(false);
  const [queueing, setQueueing] = useState(false);
  const [startingLoop, setStartingLoop] = useState(false);
  const [loopError, setLoopError] = useState<string | null>(null);
  const { job, busy, error, start } = useJob((ended) => {
    if (ended.exit_code !== 0) return;
    if (ended.cmd === "task add --group") void startLoop();
    else navigate("/running");
  });

  const { flags } = MODES[mode];
  const values: Values = { lang: latestLang(state), ...edited };
  const queued = queueStatus(state, slug).active;
  const loopRunning = state?.loop.label === "running";
  const dir = `.colony/specs/${slug}`;

  async function startLoop() {
    setStartingLoop(true);
    setLoopError(null);
    try {
      await api("/api/loop/start", { method: "POST", body: { fields: fieldsFor(LOOP_FLAGS, values) } });
      navigate("/running");
    } catch (err) {
      // 409: a loop is running already, and it picks the parts up.
      if (err instanceof ApiError && err.status === 409) navigate("/running");
      else setLoopError(errorText(err));
    } finally {
      setStartingLoop(false);
    }
  }

  /** Queues TASK.md as one task, for a spec that is not split. */
  async function queueWhole() {
    setQueueing(true);
    try {
      const { lang, base } = fieldsFor(GROUP_FLAGS, values);
      // The description names the task and its branch.
      const body = { description: slug, spec_path: `${dir}/TASK.md`, lang, base };
      await api("/api/tasks", { method: "POST", body });
      await startLoop();
    } catch (err) {
      setLoopError(errorText(err));
    } finally {
      setQueueing(false);
    }
  }

  async function launch() {
    setLoopError(null);
    if (mode === "queue") {
      // Queueing a spec twice fails, so only the loop is missing here.
      if (queued) return startLoop();
      if (parts === 0) return queueWhole();
      const fields = { ...fieldsFor(GROUP_FLAGS, values), group: dir };
      await start({ cmd: "task add --group", fields });
      return;
    }
    const fields = { ...fieldsFor(flags, values), spec: `${dir}/TASK.md` };
    const started = await start({ cmd: mode, fields });
    // Craft detaches and exits at once, so its exit tells whether it started.
    // Swarm runs until the spec is built.
    if (started && mode === "swarm") navigate("/running");
  }

  const missing =
    !hasTask && (mode !== "queue" || parts === 0)
      ? "this spec has no TASK.md"
      : !values.lang && !(mode === "queue" && queued)
        ? "set --lang first"
        : null;
  const problem = loopError ?? error;
  return (
    <section className="launch" data-stage="launch" aria-label="Launch">
      <Divider label="launch" />
      <fieldset>
        <legend>Run mode</legend>
        {(Object.keys(MODES) as Mode[]).map((key) => (
          <label key={key} className={key === mode ? "selected" : undefined}>
            <input type="radio" name={name} checked={key === mode} onChange={() => setMode(key)} />
            <span>
              <span className="mode">{MODES[key].label}</span>{" "}
              <span className="dim">· {MODES[key].summary}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <div className="flags-line">
        {flagsLine(flags, values) || "no flags"}{" "}
        <button
          type="button"
          className="link"
          aria-expanded={editing}
          onClick={() => setEditing(!editing)}
        >
          {editing ? "[close]" : "[edit flags]"}
        </button>
      </div>
      {editing && (
        <div className="flags">
          {flags.map((flag) => (
            <FlagField
              key={flag.name}
              flag={flag}
              value={values[flag.name] ?? ""}
              onChange={(value) => setEdited({ ...edited, [flag.name]: value })}
            />
          ))}
        </div>
      )}
      {mode === "queue" && queued && (
        <p className="hint">already queued: this only starts the loop</p>
      )}
      {mode === "queue" && !queued && parts === 0 && hasTask && (
        <p className="hint">not split: the whole spec is queued as one task</p>
      )}
      {mode === "queue" && loopRunning && (
        <p className="hint">a loop is running and will pick this up; its flags stay as they are</p>
      )}
      {missing && <p className="hint">{missing}</p>}
      <button
        type="button"
        className="go"
        disabled={disabled || busy || queueing || startingLoop || missing !== null}
        onClick={() => void launch()}
      >
        ❯ launch
        <span className="cur" aria-hidden="true">
          ▍
        </span>
      </button>
      {problem && (
        <p role="status" className="error">
          {problem}
        </p>
      )}
      {job && <JobProgress job={job} />}
    </section>
  );
}

interface FieldProps {
  flag: Flag;
  value: string;
  onChange: (value: string) => void;
}

function FlagField({ flag, value, onChange }: FieldProps) {
  const id = useId();
  return (
    <>
      <label htmlFor={id}>--{flag.name}</label>
      {flag.isSwitch ? (
        <input
          id={id}
          type="checkbox"
          checked={value === "true"}
          onChange={(event) => onChange(event.target.checked ? "true" : "")}
        />
      ) : flag.choices ? (
        <select
          id={id}
          value={value || (flag.default ?? "")}
          onChange={(event) => onChange(event.target.value)}
        >
          {flag.default === undefined && <option value="">choose…</option>}
          {flag.choices.map((choice) => (
            <option key={choice}>{choice}</option>
          ))}
        </select>
      ) : (
        <input
          id={id}
          autoComplete="off"
          placeholder={flag.default}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
      <span className="dim">{flag.help}</span>
    </>
  );
}
