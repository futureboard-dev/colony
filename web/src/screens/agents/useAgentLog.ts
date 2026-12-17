import { useEffect, useState } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import { errorText } from "../inbox/errors";

/** How many lines are kept; the server keeps as many. */
export const AGENT_LOG_LIMIT = 2000;

export interface AgentLine {
  /** Counts up from 1 for each task. */
  seq: number;
  line: string;
}

interface AgentEvent extends AgentLine {
  task: string;
}

/** Body of GET /api/agents/{task}/log. */
interface Replay {
  lines: string[];
  last_seq: number;
}

/** The output of one task's agent, oldest first; null until it is loaded. */
export function useAgentLog(taskId: string): { lines: AgentLine[] | null; error: string | null } {
  const { state, error: disconnected, subscribe } = useEvents();
  const [lines, setLines] = useState<AgentLine[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Agent events are not replayed, so the log is loaded each time the stream is
  // up (its first event is a state): no line can fall between the two.
  const connected = state !== null && disconnected === null;
  useEffect(() => {
    if (!connected) return;
    const controller = new AbortController();
    let early: AgentLine[] | null = []; // lines that arrive before the replay

    const unsubscribe = subscribe("agent", (data) => {
      const { task, seq, line } = data as AgentEvent;
      if (task !== taskId) return;
      if (early) early.push({ seq, line });
      else setLines((known) => [...(known ?? []), { seq, line }].slice(-AGENT_LOG_LIMIT));
    });

    async function load() {
      try {
        const path = `/api/agents/${encodeURIComponent(taskId)}/log`;
        const replay = await api<Replay>(path, { signal: controller.signal });
        if (controller.signal.aborted) return;
        const first = replay.last_seq - replay.lines.length + 1;
        const replayed = replay.lines.map((line, i) => ({ seq: first + i, line }));
        const newer = (early ?? []).filter((l) => l.seq > replay.last_seq);
        early = null;
        setLines([...replayed, ...newer].slice(-AGENT_LOG_LIMIT));
        setError(null);
      } catch (err) {
        if (!controller.signal.aborted) setError(errorText(err));
      }
    }
    void load();
    return () => {
      controller.abort();
      unsubscribe();
    };
  }, [connected, subscribe, taskId]);

  return { lines, error };
}
