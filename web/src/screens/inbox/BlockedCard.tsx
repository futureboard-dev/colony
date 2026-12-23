import {
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { api } from "../../app/api";
import { isTyping } from "../../app/keys";
import { shortId } from "../../app/state";
import type { Task } from "../../app/types";
import { JobProgress } from "../specs/JobProgress";
import { useJob, type Job } from "../specs/useJob";
import "../specs/specs.css"; // the job
import { errorText } from "./errors";
import { blockMeta, storedDiagnosis, taskHref, taskTitle, type Diagnosis } from "./tasks";

/** Body of POST /api/tasks/{id}/fix. */
type Fix =
  | { mode: "retry" }
  | { mode: "hint"; hint: string }
  | { mode: "escalate"; tool: string; model: string };

/** Body of GET /api/tasks/{id}/diagnosis. */
interface DiagnosisResponse {
  cause: string;
  next_step: string;
  fixed: boolean;
  change: string;
  error: string;
}

const RETRY_REVIEW = "loop retry-review";

interface Props {
  task: Task;
  onSkip: () => void;
}

/** A task that waits for the user, with the ways to get it going again. */
export function BlockedCard({ task, onSkip }: Props) {
  const card = useRef<HTMLElement>(null);
  const [form, setForm] = useState<"hint" | "escalate" | null>(null);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Which version of the task was sent back. The card stays until the next
  // state event, and returns to normal if the task is blocked again by then.
  const [sent, setSent] = useState<string | null>(null);
  const wasSent = sent !== null && sent === task.updated_at;
  const review = useJob(() => {}, task.id, RETRY_REVIEW);
  const locked = sending || wasSent || review.busy;
  const url = `/api/tasks/${encodeURIComponent(task.id)}`;

  async function fix(body: Fix) {
    if (locked) return;
    setSending(true);
    setError(null);
    try {
      await api(`${url}/fix`, { method: "POST", body });
      setSent(task.updated_at);
      closeForm();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSending(false);
    }
  }

  function retryReview() {
    if (locked) return;
    setError(null);
    closeForm();
    void review.start({ cmd: RETRY_REVIEW, args: [task.id] });
  }

  function closeForm() {
    setForm(null);
    // Keep the shortcuts working after the focused field is gone.
    if (card.current?.contains(document.activeElement)) card.current.focus();
  }

  const actions = [
    { key: "f", verb: "requeue fix", run: () => void fix({ mode: "retry" }) },
    { key: "t", verb: "requeue with hint…", run: () => setForm("hint") },
    { key: "e", verb: "requeue with another model…", run: () => setForm("escalate") },
    // Without a branch the task was never built, so there is nothing to review.
    ...(task.branch ? [{ key: "v", verb: "retry review", run: retryReview }] : []),
    { key: "s", verb: "skip", run: onSkip },
  ];

  function onKeyDown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey || event.repeat) return;
    if (locked || isTyping(event.nativeEvent)) return;
    const action = actions.find((a) => a.key === event.key);
    if (!action) return;
    event.preventDefault(); // or the key ends up in the field it opens
    action.run();
  }

  return (
    <article
      ref={card}
      id={`task-${task.id}`}
      tabIndex={-1}
      className="blocked-card"
      aria-label={`blocked: ${taskTitle(task)}`}
      onKeyDown={onKeyDown}
    >
      <header>
        <span className="chip">✗ BLOCKED</span>
        <a className="id" href={taskHref(task.id)}>
          {shortId(task.id)}
        </a>
        <span>{taskTitle(task)}</span>
        <span className="meta">{blockMeta(task)}</span>
      </header>
      {/* Not keyed by updated_at: a diagnosis itself changes that, and starting
          over would abort it. */}
      <DiagnosisBody
        key={task.last_feedback}
        url={`${url}/diagnosis`}
        feedback={task.last_feedback}
      />
      <div className="actions">
        {actions.map(({ key, verb, run }) => (
          <button
            key={key}
            type="button"
            className={key === "f" ? "primary" : undefined}
            disabled={locked}
            onClick={run}
          >
            {key} · {verb}
          </button>
        ))}
      </div>
      {form === "hint" && (
        <HintForm disabled={locked} onSubmit={(hint) => void fix({ mode: "hint", hint })} onCancel={closeForm} />
      )}
      {form === "escalate" && (
        <EscalateForm
          disabled={locked}
          preferred={task.block_tool}
          onSubmit={(tool, model) => void fix({ mode: "escalate", tool, model })}
          onCancel={closeForm}
        />
      )}
      {review.job && !wasSent && <ReviewProgress job={review.job} />}
      {review.error && (
        <p role="status" className="error">
          {review.error}
        </p>
      )}
      {wasSent && <p role="status">back in the queue, waiting for the loop</p>}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
    </article>
  );
}

/** An approved task leaves the inbox, so a review that ended here was not enough. */
function ReviewProgress({ job }: { job: Job }) {
  if (job.running || job.exit_code !== 0) return <JobProgress job={job} />;
  return <p role="status">review finished · if the task stays here, the feedback above says why</p>;
}

/**
 * What went wrong and what to do about it: the stored feedback, or the answer
 * of the diagnosis endpoint. That one is only called on request, because it
 * may run an agent in the task's worktree for minutes.
 */
function DiagnosisBody({ url, feedback }: { url: string; feedback: string }) {
  const [diagnosis, setDiagnosis] = useState<Diagnosis>(() => storedDiagnosis(feedback));
  const [note, setNote] = useState<string | null>(null);
  const request = useRef<AbortController | null>(null);
  const [running, setRunning] = useState(false);
  const [asked, setAsked] = useState(false);
  useEffect(() => () => request.current?.abort(), []);

  async function diagnose() {
    const controller = (request.current = new AbortController());
    setRunning(true);
    setNote(null);
    try {
      const body = await api<DiagnosisResponse>(url, { signal: controller.signal });
      setAsked(true);
      if (body.fixed) {
        setNote(`fixed: ${body.change}`);
        return;
      }
      const cause = body.cause.trim();
      setDiagnosis(({ output }) => ({
        cause: cause === feedback.trim() ? "" : cause,
        nextStep: body.next_step,
        output,
      }));
      if (body.error) setNote(body.error);
    } catch (err) {
      if (!controller.signal.aborted) setNote(errorText(err));
    } finally {
      if (!controller.signal.aborted) setRunning(false);
    }
  }

  const { cause, nextStep, output } = diagnosis;
  return (
    <div className="diagnosis">
      <div className="comment">
        # diagnosis
        {!cause && !asked && (
          <button type="button" disabled={running} onClick={() => void diagnose()}>
            {running ? "diagnosing… this can take minutes" : "run diagnosis"}
          </button>
        )}
      </div>
      {cause && <p>{cause}</p>}
      {/* Only a few lines fit, so none of them should be blank. */}
      {output && <p className="output">{output.replace(/\n\s*\n/g, "\n")}</p>}
      {!cause && !output && <p>no feedback recorded</p>}
      {nextStep && (
        <>
          <div className="comment"># proposed</div>
          <p>{nextStep}</p>
        </>
      )}
      {note && <p role="status">{note}</p>}
    </div>
  );
}

interface FormProps {
  onSubmit: () => void;
  onCancel: () => void;
  children: ReactNode;
}

/** One-line form under the actions: ↵ submits, esc closes. */
function InlineForm({ onSubmit, onCancel, children }: FormProps) {
  function submit(event: FormEvent) {
    event.preventDefault();
    onSubmit();
  }
  function onKeyDown(event: KeyboardEvent) {
    if (event.key !== "Escape") return;
    event.stopPropagation();
    onCancel();
  }
  return (
    <form className="inline-form" onSubmit={submit} onKeyDown={onKeyDown}>
      <span className="chevron" aria-hidden="true">
        ❯
      </span>
      {children}
    </form>
  );
}

interface HintProps {
  disabled: boolean;
  onSubmit: (hint: string) => void;
  onCancel: () => void;
}

function HintForm({ disabled, onSubmit, onCancel }: HintProps) {
  const [hint, setHint] = useState("");
  const text = hint.trim();
  return (
    <InlineForm onCancel={onCancel} onSubmit={() => text && onSubmit(text)}>
      <input
        autoFocus
        aria-label="Hint"
        placeholder="tell it what to do"
        value={hint}
        onChange={(event) => setHint(event.target.value)}
      />
      <button type="submit" disabled={disabled || !text}>
        ↵ send
      </button>
    </InlineForm>
  );
}

interface EscalateProps {
  disabled: boolean;
  /** The tool that got stuck, selected at first if it is installed. */
  preferred: string;
  onSubmit: (tool: string, model: string) => void;
  onCancel: () => void;
}

function EscalateForm({ disabled, preferred, onSubmit, onCancel }: EscalateProps) {
  const id = useId();
  const select = useRef<HTMLSelectElement>(null);
  const [tools, setTools] = useState<string[] | null>(null);
  const [tool, setTool] = useState("");
  const [model, setModel] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    api<{ tools: string[] }>("/api/tools", { signal: controller.signal })
      .then(({ tools: found }) => {
        setTools(found);
        setTool(found.includes(preferred) ? preferred : (found[0] ?? ""));
      })
      .catch((err: unknown) => {
        if (!controller.signal.aborted) setError(errorText(err));
      });
    return () => controller.abort();
  }, [preferred]);

  useEffect(() => {
    if (tools) select.current?.focus();
  }, [tools]);

  if (error) return <p role="status" className="error">{error}</p>;
  if (!tools) return <p role="status">looking for installed tools…</p>;
  if (tools.length === 0) return <p role="status">no agent tool is installed</p>;
  return (
    <InlineForm onCancel={onCancel} onSubmit={() => onSubmit(tool, model.trim())}>
      <label htmlFor={`${id}-tool`}>tool</label>
      <select
        ref={select}
        id={`${id}-tool`}
        value={tool}
        onChange={(event) => setTool(event.target.value)}
      >
        {tools.map((name) => (
          <option key={name}>{name}</option>
        ))}
      </select>
      <label htmlFor={`${id}-model`}>model</label>
      <input
        id={`${id}-model`}
        placeholder="the tool's default"
        value={model}
        onChange={(event) => setModel(event.target.value)}
      />
      <button type="submit" disabled={disabled}>
        ↵ escalate
      </button>
    </InlineForm>
  );
}
