import { describe, expect, it } from "vitest";
import type { Task } from "../../app/types";
import { makeTask } from "../../test/fixtures";
import { layoutGraph, NODE_HEIGHT, NODE_WIDTH } from "./graph";

/** Tasks created in the order given, as "id" to its dependencies. */
function tasks(spec: Record<string, string[]>): Task[] {
  return Object.entries(spec).map(([id, depends_on], i) =>
    makeTask({ id, depends_on, created_at: new Date(i * 1000).toISOString() }),
  );
}
const depths = (list: Task[]) =>
  Object.fromEntries(layoutGraph(list).nodes.map((n) => [n.task.id, n.depth]));
const arrows = (list: Task[]) => layoutGraph(list).edges.map((e) => `${e.from}>${e.to}`);

// The plan of the web dashboard itself.
const PLAN = tasks({
  "00": [],
  "01": ["00"],
  "02": ["00"],
  "07": ["00"],
  "03": ["01", "07"],
  "04": ["02", "03"],
  "05": ["02", "03"],
});

describe("layers", () => {
  it("puts a task one column after its deepest dependency", () => {
    expect(depths(PLAN)).toEqual({ "00": 0, "01": 1, "02": 1, "07": 1, "03": 2, "04": 3, "05": 3 });
  });

  it("does not depend on the order of the tasks", () => {
    expect(depths([...PLAN].reverse())).toEqual(depths(PLAN));
  });

  it("ignores dependencies that are not shown", () => {
    const list = tasks({ a: ["deleted"], b: ["a", "deleted"] });
    expect(depths(list)).toEqual({ a: 0, b: 1 });
    expect(arrows(list)).toEqual(["a>b"]);
  });

  it("survives a cycle and a task that waits for itself", () => {
    const list = tasks({ a: ["b"], b: ["a"], c: ["c"] });
    expect(depths(list)).toEqual({ a: 1, b: 0, c: 0 });
    expect(arrows(list)).toEqual(["b>a"]);
  });

  it("is empty without tasks", () => {
    expect(layoutGraph([])).toEqual({ nodes: [], edges: [], width: 0, height: 0 });
  });
});

describe("positions", () => {
  it("draws one arrow per dependency, left to right", () => {
    const { nodes, edges } = layoutGraph(PLAN);
    const x = (id: string) => nodes.find((n) => n.task.id === id)!.x;
    expect(edges).toHaveLength(9);
    for (const { from, to } of edges) expect(x(from) + NODE_WIDTH).toBeLessThan(x(to));
  });

  it("keeps every node inside, and apart from the others", () => {
    const { nodes, width, height } = layoutGraph(PLAN);
    for (const a of nodes) {
      expect(a.x >= 0 && a.x + NODE_WIDTH <= width).toBe(true);
      expect(a.y >= 0 && a.y + NODE_HEIGHT <= height).toBe(true);
      for (const b of nodes) {
        if (a === b) continue;
        expect(a.x !== b.x || Math.abs(a.y - b.y) > NODE_HEIGHT).toBe(true);
      }
    }
  });

  it("leads an arrow that skips a column past the tasks in it", () => {
    const { nodes, edges } = layoutGraph(tasks({ a: [], b: ["a"], c: ["a", "b"] }));
    const b = nodes.find((n) => n.task.id === "b")!;
    const path = edges.find((e) => e.from === "a" && e.to === "c")!.path;
    // The straight piece across b's column.
    const y = Number(new RegExp(`L ${b.x + NODE_WIDTH} (\\S+)`).exec(path)![1]);
    expect(y < b.y || y > b.y + NODE_HEIGHT).toBe(true);
  });
});
