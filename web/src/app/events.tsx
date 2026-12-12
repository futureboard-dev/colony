import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api } from "./api";
import type { State } from "./types";

/** How many log lines are kept; older ones are dropped. */
export const LOG_LIMIT = 1000;

/** Wait before reconnecting after the server refused the stream. */
export const RETRY_MS = 2000;

/** Events passed on to subscribers instead of being stored here. */
const FORWARDED = ["job", "agent"] as const;
export type ForwardedEvent = (typeof FORWARDED)[number];

export interface LogLine {
  /** The server's event id: unique and increasing. */
  id: number;
  line: string;
}

export interface Events {
  /** Latest project state, or null until the first one arrives. */
  state: State | null;
  /** Most recent loop.log lines, oldest first, at most LOG_LIMIT. */
  log: LogLine[];
  /** Why the stream is down, or null. */
  error: string | null;
  /** Calls handler with each decoded event; returns the unsubscribe function. */
  subscribe: (name: ForwardedEvent, handler: (data: unknown) => void) => () => void;
}

const EventsContext = createContext<Events | null>(null);

/** Live data from the one /api/events stream, shared by the whole app. */
export function useEvents(): Events {
  const events = useContext(EventsContext);
  if (!events) throw new Error("useEvents needs an EventsProvider above it");
  return events;
}

/** Opens the event stream and makes it available to useEvents. */
export function EventsProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<State | null>(null);
  const [log, setLog] = useState<LogLine[]>([]);
  const [error, setError] = useState<string | null>(null);
  const handlers = useRef(new Map<ForwardedEvent, Set<(data: unknown) => void>>());

  const subscribe = useCallback<Events["subscribe"]>((name, handler) => {
    const set = handlers.current.get(name) ?? new Set();
    handlers.current.set(name, set.add(handler));
    return () => void set.delete(handler);
  }, []);

  useEffect(() => {
    let source: EventSource;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;

    function connect() {
      const current = (source = new EventSource("/api/events"));
      let opened = false;
      current.addEventListener("open", () => {
        // A new EventSource gets the recent log again, while one that
        // reconnects by itself resumes after its last line.
        if (!opened) setLog([]);
        opened = true;
        setError(null);
      });
      current.addEventListener("state", (e) => setState(JSON.parse(e.data)));
      current.addEventListener("log", (e) => {
        const { line } = JSON.parse(e.data) as { line: string };
        const entry = { id: Number(e.lastEventId), line };
        setLog((lines) => [...lines, entry].slice(-LOG_LIMIT));
      });
      for (const name of FORWARDED) {
        current.addEventListener(name, (e) => {
          const data: unknown = JSON.parse(e.data);
          handlers.current.get(name)?.forEach((handler) => handler(data));
        });
      }
      current.addEventListener("error", () => {
        if (current.readyState === EventSource.CLOSED) {
          void explain();
        } else {
          setError("connection to colony serve lost, retrying…");
        }
      });
    }

    // EventSource hides the response status and gives up on a refusal, so ask
    // the API what is wrong and then try again.
    async function explain() {
      let reason: string | null = null;
      try {
        await api("/api/state");
      } catch (err) {
        reason = err instanceof Error ? err.message : String(err);
      }
      if (stopped) return;
      setError(reason);
      retry = setTimeout(connect, RETRY_MS);
    }

    connect();
    return () => {
      stopped = true;
      clearTimeout(retry);
      source.close();
    };
  }, []);

  const value = useMemo(
    () => ({ state, log, error, subscribe }),
    [state, log, error, subscribe],
  );
  return <EventsContext.Provider value={value}>{children}</EventsContext.Provider>;
}
