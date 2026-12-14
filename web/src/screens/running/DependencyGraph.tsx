import { shortId } from "../../app/state";
import type { Task } from "../../app/types";
import { agentHref } from "../agents/openAgent";
import { cellState, taskHref, taskTitle } from "../inbox/tasks";
import { layoutGraph, NODE_HEIGHT, NODE_WIDTH, type GraphNode } from "./graph";

/** How many characters of a title fit into a node. */
const TITLE_LENGTH = 27;

/** The tasks of a group, with an arrow from each task to those waiting for it. */
export function DependencyGraph({ tasks }: { tasks: Task[] }) {
  const { nodes, edges, width, height } = layoutGraph(tasks);
  return (
    <div className="graph">
      {/* The margin keeps the outermost borders from being cut off. */}
      <svg
        role="group"
        aria-label="dependency graph"
        width={width + 2}
        height={height + 2}
        viewBox={`-1 -1 ${width + 2} ${height + 2}`}
      >
        {edges.map(({ from, to, path }) => (
          <path key={`${from} ${to}`} className="edge" d={path} />
        ))}
        {nodes.map((node) => (
          <Node key={node.task.id} node={node} />
        ))}
      </svg>
    </div>
  );
}

function Node({ node: { task, x, y } }: { node: GraphNode }) {
  const state = cellState(task);
  const label = {
    done: "✓ done",
    working: "● working",
    blocked: "✗ blocked",
    paused: "‖ paused",
    queued: `· ${task.state}`, // open, or needs-fix
    deleted: "– deleted",
  }[state];
  const title = taskTitle(task);
  const name = `${shortId(task.id)} · ${title}`;
  // Only a task that an agent holds has a pane to look at.
  const hasAgent = state === "working" || state === "paused";
  const href = hasAgent ? agentHref(task.id) : taskHref(task.id);
  return (
    <a href={href} className={`node ${state}`} aria-label={`${name} · ${task.state}`}>
      <title>{name}</title>
      <g transform={`translate(${x} ${y})`}>
        <rect className="box" width={NODE_WIDTH} height={NODE_HEIGHT} />
        <text className="label" x={10} y={19}>
          {label}
        </text>
        <text className="id" x={NODE_WIDTH - 10} y={19} textAnchor="end">
          {shortId(task.id)}
        </text>
        <text className="title" x={10} y={37}>
          {title.length > TITLE_LENGTH ? `${title.slice(0, TITLE_LENGTH - 1)}…` : title}
        </text>
      </g>
    </a>
  );
}
