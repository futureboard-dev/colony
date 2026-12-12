import { useEffect, useRef, useState } from "react";
import { api } from "../../app/api";
import type { Session, State, Step } from "../../app/types";
import { errorText } from "./errors";
import { visibleSessions, type Lane } from "./lanes";

/** New steps send no event, so they are polled while an agent runs. */
export const BUSY_POLL_MS = 5_000;
const IDLE_POLL_MS = 60_000;

export interface Lanes {
  lanes: Lane[];
  /** When they were loaded. */
  now: number;
}

/** Loads the running and recent sessions with their steps, and keeps them fresh. */
export function useLanes(state: State | null): { data: Lanes | null; error: string | null } {
  const [data, setData] = useState<Lanes | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  // Steps of finished sessions, which no longer change.
  const finished = useRef(new Map<string, Step[]>());

  const busy = (state?.counts.agents ?? 0) > 0;
  useEffect(() => {
    const timer = setInterval(() => setTick((n) => n + 1), busy ? BUSY_POLL_MS : IDLE_POLL_MS);
    return () => clearInterval(timer);
  }, [busy]);

  useEffect(() => {
    if (!state) return;
    const controller = new AbortController();
    const { signal } = controller;

    async function stepsOf(session: Session): Promise<Step[]> {
      const key = `${session.id} ${session.finished_at}`;
      const known = finished.current.get(key);
      if (known) return known;
      const path = `/api/sessions/${encodeURIComponent(session.id)}/steps`;
      const { steps } = await api<{ steps: Step[] }>(path, { signal });
      if (session.finished_at) finished.current.set(key, steps);
      return steps;
    }

    async function load() {
      try {
        const { sessions } = await api<{ sessions: Session[] }>("/api/sessions", { signal });
        const now = Date.now();
        const lanes = await Promise.all(
          visibleSessions(sessions, now).map(async (session) => ({
            session,
            steps: await stepsOf(session),
          })),
        );
        if (signal.aborted) return;
        setData({ lanes, now });
        setError(null);
      } catch (err) {
        if (!signal.aborted) setError(errorText(err));
      }
    }
    void load();
    return () => controller.abort();
  }, [state, tick]);

  return { data, error };
}
