import { shortId } from "../../app/state";
import type { State, Task } from "../../app/types";
import { agentHref } from "../agents/openAgent";
import { Divider } from "./Divider";
import { cellState, HIVE_DAYS, hiveTasks, taskHref, taskTitle, type CellState } from "./tasks";

const COLUMNS = 8;

const LEGEND: { state: CellState; label: string; optional?: boolean }[] = [
  { state: "done", label: "shipped" },
  { state: "working", label: "working" },
  { state: "blocked", label: "blocked" },
  { state: "paused", label: "paused", optional: true },
  { state: "queued", label: "queued" },
  { state: "deleted", label: "deleted", optional: true },
];

/** One hexagon per task, leaving out those that ended long ago. */
export function Hive({ state }: { state: State }) {
  const tasks = hiveTasks(state, Date.now());
  const rows: Task[][] = [];
  for (let i = 0; i < tasks.length; i += COLUMNS) rows.push(tasks.slice(i, i + COLUMNS));
  const count = (wanted: CellState) => tasks.filter((t) => cellState(t) === wanted).length;
  return (
    <section className="hive" aria-label="hive">
      <Divider label="hive">{` · last ${HIVE_DAYS} days`}</Divider>
      <div className="rows">
        {rows.map((row) => (
          <div key={row[0]!.id} className="row">
            {row.map((task) => (
              <Cell key={task.id} task={task} />
            ))}
          </div>
        ))}
      </div>
      {tasks.length === 0 && <p className="empty">no recent tasks</p>}
      <div className="legend">
        {LEGEND.filter((item) => !item.optional || count(item.state) > 0).map((item) => (
          <span key={item.state}>
            <span className={`swatch ${item.state}`} aria-hidden="true">
              ■
            </span>{" "}
            {item.label} {count(item.state)}
          </span>
        ))}
      </div>
    </section>
  );
}

function Cell({ task }: { task: Task }) {
  const state = cellState(task);
  const tip = `${shortId(task.id)} · ${taskTitle(task)}`;
  // Only a task that an agent holds has a pane to look at.
  const hasAgent = state === "working" || state === "paused";
  const href = hasAgent ? agentHref(task.id) : taskHref(task.id);
  return (
    <a className="cell" href={href} aria-label={`${tip} · ${state}`}>
      <span className={`glow ${state}`}>
        <span className={`hex ${state}`} />
      </span>
      <span className="tip" aria-hidden="true">
        {tip}
      </span>
    </a>
  );
}
