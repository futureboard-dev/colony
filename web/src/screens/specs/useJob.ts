import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "../../app/api";
import { useEvents } from "../../app/events";
import { errorText } from "../inbox/errors";

/** A colony process started by the server (pkg/server/jobs.go). */
export interface Job {
  id: string;
  cmd: string;
  argv: string[];
  running: boolean;
  lines: string[];
  last_seq: number;
  /** Null while it runs. */
  exit_code: number | null;
  error: string;
  started_at?: string;
}

/** Body of POST /api/jobs. */
export interface JobRequest {
  cmd: string;
  fields?: Record<string, string>;
  args?: string[];
  files?: { name: string; content: string }[];
}

type JobEvent =
  | { id: string; line: string; seq: number }
  | { id: string; exit_code: number; error: string };

export interface JobControl {
  job: Job | null;
  /** Whether a job is being started or running. */
  busy: boolean;
  /** Why the last job could not be started. */
  error: string | null;
  /** Resolves to null if the job could not be started. */
  start: (request: JobRequest) => Promise<Job | null>;
}

/** The server keeps as many. */
const LINE_LIMIT = 2000;

const SPEC_FEATURE = "spec-feature";

const storageKey = (slug: string) => `colony.specs.job.${slug}`;

/**
 * Runs one job at a time and follows it through the event stream. onExit is
 * called once when it ends, unless the component is gone by then.
 *
 * With a slug it also picks up spec-feature jobs on that spec which were
 * started before the component was shown, or by another screen. The same goes
 * for another cmd, whose first argument is then the slug; only running ones
 * are picked up, because an old result says nothing about the slug as it is now.
 */
export function useJob(
  onExit: (job: Job) => void,
  slug?: string,
  cmd = SPEC_FEATURE,
): JobControl {
  const { subscribe, error: disconnected } = useEvents();
  const [job, setJob] = useState<Job | null>(null);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const current = useRef<Job | null>(null); // job, readable between renders
  const mounted = useRef(false);
  const exited = useRef(onExit);
  useEffect(() => {
    exited.current = onExit;
  });
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  /** Shows next unless what is known already is newer. */
  const update = useCallback((next: Job) => {
    if (!mounted.current) return;
    const before = current.current;
    if (before?.id === next.id) {
      if (next.last_seq < before.last_seq || (next.running && !before.running)) return;
    } else if (before?.running) {
      return;
    }
    current.current = next;
    setJob(next);
    if (!next.running && (before?.id !== next.id || before.running)) exited.current(next);
  }, []);

  /** Catches up on events that were missed. */
  const refresh = useCallback(
    async (id: string) => {
      try {
        update(await api<Job>(`/api/jobs/${id}`));
      } catch (err) {
        const known = current.current;
        // The server forgets its jobs, and ends them, when it stops.
        if (err instanceof ApiError && err.status === 404 && known?.id === id && known.running) {
          update({ ...known, running: false, exit_code: -1, error: "colony serve was restarted" });
        }
      }
    },
    [update],
  );

  useEffect(() => {
    const seen = new Set<string>(); // other jobs, already looked at
    async function adopt(id: string) {
      seen.add(id);
      try {
        const found = await api<Job>(`/api/jobs/${id}`);
        const about = found.argv[cmd.split(" ").length];
        if (found.cmd !== cmd || about !== slug) return;
        if (found.running || cmd === SPEC_FEATURE) update(found);
      } catch {
        // Nothing to show for a job that cannot be read.
      }
    }
    const stored = slug && sessionStorage.getItem(storageKey(slug));
    if (stored) void adopt(stored);
    return subscribe("job", (data) => {
      const event = data as JobEvent;
      const known = current.current;
      if (known?.id !== event.id) {
        if (slug && !seen.has(event.id)) void adopt(event.id);
      } else if (!("seq" in event)) {
        update({ ...known, running: false, exit_code: event.exit_code, error: event.error });
      } else if (event.seq === known.last_seq + 1) {
        const lines = [...known.lines, event.line].slice(-LINE_LIMIT);
        update({ ...known, lines, last_seq: event.seq });
      } else if (event.seq > known.last_seq) {
        void refresh(event.id);
      }
    });
  }, [subscribe, refresh, update, slug, cmd]);

  // Events are not replayed after the connection was lost.
  useEffect(() => {
    if (disconnected === null && current.current?.running) void refresh(current.current.id);
  }, [disconnected, refresh]);

  const start = useCallback(
    async (request: JobRequest) => {
      setStarting(true);
      setError(null);
      try {
        const started = await api<Job>("/api/jobs", { method: "POST", body: request });
        if (slug) sessionStorage.setItem(storageKey(slug), started.id);
        update(started);
        // Events sent before the response arrived could not be matched to it.
        if (started.running) void refresh(started.id);
        return started;
      } catch (err) {
        setError(errorText(err));
        return null;
      } finally {
        setStarting(false);
      }
    },
    [refresh, update, slug],
  );

  return { job, busy: starting || job?.running === true, error, start };
}
