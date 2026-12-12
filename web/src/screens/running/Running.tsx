import { useId } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import { navigate, type ScreenProps } from "../../app/router";
import type { State, Task } from "../../app/types";
import { usePolled } from "../history/usePolled";
import { Divider } from "../inbox/Divider";
import { spanOf } from "../inbox/lanes";
import { boards, runFacts, runLane, runStatus, type Board, type Run } from "./boards";
import { DependencyGraph } from "./DependencyGraph";
import { Lanes } from "./Lanes";
import { LoopControls } from "./LoopControls";
import { TaskLanes } from "./TaskLanes";
import "../inbox/inbox.css"; // the lanes
import "./running.css";

async function fetchRuns(signal: AbortSignal): Promise<Run[]> {
  return (await api<{ runs: Run[] }>("/api/runs", { signal })).runs;
}

/** What the agents are working on: one task group, or one craft or swarm run. */
export function Running({ params }: ScreenProps) {
  const { state } = useEvents();
  const { data: runs, error } = usePolled(fetchRuns);
  return (
    <div className="running">
      {state && <LoopControls loop={state.loop} />}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
      {/* Wait for the runs, or the latest board changes once they arrive. */}
      {state && (runs || error) && <Boards state={state} runs={runs ?? []} id={params.group} />}
    </div>
  );
}

interface BoardsProps {
  state: State;
  runs: Run[];
  /** The board asked for; without one, the one with the latest activity is shown. */
  id: string | undefined;
}

function Boards({ state, runs, id }: BoardsProps) {
  const select = useId();
  const list = boards(state, runs);
  const board = id ? list.find((b) => b.id === id) : list[0];
  if (list.length === 0) return <p className="empty">nothing queued and no runs yet</p>;
  const options = (kind: Board["kind"]) =>
    list
      .filter((b) => b.kind === kind)
      .map((b) => (
        <option key={b.id} value={b.id}>
          {b.name}
          {b.kind === "tasks" ? ` (${progress(b.tasks)})` : ` (${b.run.status})`}
        </option>
      ));
  const groups = options("tasks");
  const others = options("run");
  return (
    <>
      <div className="picker">
        <label htmlFor={select}>group</label>
        <select
          id={select}
          value={board?.id ?? ""}
          onChange={(event) => navigate(`/running/${encodeURIComponent(event.target.value)}`)}
        >
          {!board && <option value="">choose…</option>}
          {groups.length > 0 && <optgroup label="task groups">{groups}</optgroup>}
          {others.length > 0 && <optgroup label="craft and swarm runs">{others}</optgroup>}
        </select>
      </div>
      {!board && <p className="empty">there is no group or run {id}</p>}
      {board?.kind === "tasks" && (
        <>
          <section>
            <Divider level={1} label={board.name}>{` (${progress(board.tasks)})`}</Divider>
            <DependencyGraph tasks={board.tasks} />
          </section>
          <section aria-label="agents">
            <Divider label="agents" />
            <TaskLanes key={board.id} tasks={board.tasks} />
          </section>
        </>
      )}
      {board?.kind === "run" && <RunBoard run={board.run} name={board.name} />}
    </>
  );
}

function progress(tasks: Task[]): string {
  return `${tasks.filter((t) => t.state === "done").length}/${tasks.length} done`;
}

function RunBoard({ run, name }: { run: Run; name: string }) {
  const now = Date.now();
  const lane = runLane(run);
  const end = run.finished_at ? Date.parse(run.finished_at) : now;
  return (
    <section aria-label="agents">
      <Divider level={1} label={name} />
      <p className="facts">{runFacts(run)}</p>
      <Lanes
        live={!run.finished_at}
        span={spanOf([lane], end)}
        rows={[{ lane, name: run.kind, ...runStatus(run, now) }]}
      />
    </section>
  );
}
