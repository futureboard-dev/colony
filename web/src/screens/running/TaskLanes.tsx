import { useMemo } from "react";
import { api } from "../../app/api";
import type { Session, Step, Task } from "../../app/types";
import { agentHref } from "../agents/openAgent";
import { usePolled } from "../history/usePolled";
import { laneName, laneStatus, spanOf, visibleSessions, type Lane } from "../inbox/lanes";
import { Lanes } from "./Lanes";

/** The running and recent agents of the given tasks. */
export function TaskLanes({ tasks }: { tasks: Task[] }) {
  const ids = tasks.map((t) => t.id).join(" ");
  const load = useMemo(() => lanesLoader(new Set(ids.split(" "))), [ids]);
  const { data, error } = usePolled(load);
  return (
    <>
      {data && data.lanes.length > 0 && (
        <Lanes
          live
          span={spanOf(data.lanes, data.now)}
          rows={data.lanes.map((lane) => {
            const id = lane.session.task_id;
            const task = tasks.find((t) => t.id === id);
            return {
              lane,
              name: laneName(lane.session),
              href: agentHref(id),
              ...laneStatus(lane, task),
            };
          })}
        />
      )}
      {data?.lanes.length === 0 && (
        <p className="empty">no agent worked on this in the last 30 minutes</p>
      )}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
    </>
  );
}

/**
 * Loads the lanes of some tasks. The inbox's useLanes is not used because it
 * picks its six lanes among the sessions of all tasks.
 */
function lanesLoader(taskIds: Set<string>) {
  const finished = new Map<string, Step[]>(); // these no longer change
  return async (signal: AbortSignal): Promise<{ lanes: Lane[]; now: number }> => {
    const { sessions } = await api<{ sessions: Session[] }>("/api/sessions", { signal });
    const now = Date.now();
    const own = sessions.filter((s) => taskIds.has(s.task_id));
    const lanes = await Promise.all(
      visibleSessions(own, now).map(async (session) => {
        const key = `${session.id} ${session.finished_at}`;
        let steps = finished.get(key);
        if (!steps) {
          const path = `/api/sessions/${encodeURIComponent(session.id)}/steps`;
          steps = (await api<{ steps: Step[] }>(path, { signal })).steps;
          if (session.finished_at) finished.set(key, steps);
        }
        return { session, steps };
      }),
    );
    return { lanes, now };
  };
}
