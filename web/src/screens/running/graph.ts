import type { Task } from "../../app/types";

export const NODE_WIDTH = 220;
export const NODE_HEIGHT = 48;
const GAP_X = 56;
const GAP_Y = 16;

export interface GraphNode {
  task: Task;
  /** 0 for a task that waits for nothing, otherwise one more than its deepest dependency. */
  depth: number;
  /** Top left corner. */
  x: number;
  y: number;
}

export interface GraphEdge {
  from: string;
  to: string;
  /** SVG path data, ending in an arrowhead. */
  path: string;
}

export interface GraphLayout {
  nodes: GraphNode[];
  edges: GraphEdge[];
  width: number;
  height: number;
}

/**
 * Places each task in the column of its depth, so that every arrow points to
 * the right. An arrow that skips columns gets a free slot in each of them, so
 * that it never runs behind a task it has nothing to do with.
 */
export function layoutGraph(tasks: Task[]): GraphLayout {
  const ordered = [...tasks].sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at));
  const depths = taskDepths(ordered);
  const edges = ordered.flatMap((task) =>
    [...new Set(task.depends_on)]
      // Leaves out tasks that are not shown, and the arrow that closes a cycle.
      .filter((from) => (depths.get(from) ?? Infinity) < depths.get(task.id)!)
      .map((from) => ({ from, to: task.id })),
  );

  // What each edge passes through in a column: its tasks, or a free slot.
  type Edge = (typeof edges)[number];
  const stop = (edge: Edge, depth: number) => {
    if (depth === depths.get(edge.from)) return edge.from;
    return depth === depths.get(edge.to) ? edge.to : `${edge.from} ${edge.to}`;
  };
  const spans = (edge: Edge, depth: number) =>
    depths.get(edge.from)! < depth && depth <= depths.get(edge.to)!;

  const columns: string[][] = [];
  const rows = new Map<string, number>(); // "depth key" to row, centred on 0
  const last = Math.max(-1, ...depths.values());
  for (let depth = 0; depth <= last; depth++) {
    const passing = edges.filter((edge) => spans(edge, depth));
    const column = [
      ...ordered.filter((t) => depths.get(t.id) === depth).map((t) => t.id),
      ...passing.filter((edge) => depths.get(edge.to) !== depth).map((edge) => stop(edge, depth)),
    ];
    // Near what they depend on, to keep the arrows short.
    const wanted = new Map(
      column.map((key) => {
        const before = passing
          .filter((edge) => stop(edge, depth) === key)
          .map((edge) => rows.get(`${depth - 1} ${stop(edge, depth - 1)}`)!);
        return [key, before.reduce((sum, row) => sum + row, 0) / Math.max(1, before.length)];
      }),
    );
    column.sort((a, b) => wanted.get(a)! - wanted.get(b)!);
    column.forEach((key, i) => rows.set(`${depth} ${key}`, i - (column.length - 1) / 2));
    columns.push(column);
  }

  const tallest = Math.max(0, ...columns.map((c) => c.length));
  const place = (key: string, depth: number) => ({
    x: depth * (NODE_WIDTH + GAP_X),
    y: (rows.get(`${depth} ${key}`)! + (tallest - 1) / 2) * (NODE_HEIGHT + GAP_Y),
  });
  return {
    nodes: ordered.map((task) => {
      const depth = depths.get(task.id)!;
      return { task, depth, ...place(task.id, depth) };
    }),
    edges: edges.map((edge) => {
      const points = [];
      for (let depth = depths.get(edge.from)!; depth <= depths.get(edge.to)!; depth++) {
        points.push(place(stop(edge, depth), depth));
      }
      return { ...edge, path: edgePath(points) };
    }),
    width: Math.max(0, columns.length * (NODE_WIDTH + GAP_X) - GAP_X),
    height: Math.max(0, tallest * (NODE_HEIGHT + GAP_Y) - GAP_Y),
  };
}

/** The length of the longest dependency chain before each task. */
function taskDepths(tasks: Task[]): Map<string, number> {
  const byId = new Map(tasks.map((t) => [t.id, t]));
  const depths = new Map<string, number>();
  const visiting = new Set<string>();
  function visit(task: Task): number {
    const known = depths.get(task.id);
    if (known !== undefined) return known;
    visiting.add(task.id);
    let depth = 0;
    for (const id of task.depends_on) {
      const dependency = byId.get(id);
      if (dependency && !visiting.has(id)) depth = Math.max(depth, visit(dependency) + 1);
    }
    visiting.delete(task.id);
    depths.set(task.id, depth);
    return depth;
  }
  tasks.forEach(visit);
  return depths;
}

/** Curves from the right side of the first box to the left side of the last. */
function edgePath(boxes: { x: number; y: number }[]): string {
  const middle = (y: number) => y + NODE_HEIGHT / 2;
  const [start, ...rest] = boxes;
  let x = start!.x + NODE_WIDTH;
  let y = middle(start!.y);
  let path = `M ${x} ${y}`;
  rest.forEach((box, i) => {
    const bend = (x + box.x) / 2;
    const nextY = middle(box.y);
    path += ` C ${bend} ${y} ${bend} ${nextY} ${box.x} ${nextY}`;
    x = box.x;
    y = nextY;
    if (i < rest.length - 1) {
      x += NODE_WIDTH;
      path += ` L ${x} ${y}`;
    }
  });
  return `${path} M ${x - 6} ${y - 4} L ${x} ${y} L ${x - 6} ${y + 4}`;
}
