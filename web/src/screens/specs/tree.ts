import type { Part } from "./types";

export interface TreeRow {
  /** Branch glyphs before the part. */
  prefix: string;
  num: string;
  name: string;
  /** Spaces that align the column after the name. */
  pad: string;
  deps: string;
}

export interface Tree {
  rows: TreeRow[];
  /** Numbers of the longest dependency chain, first part first. */
  critical: string[];
  /** The most parts that can be built at once. */
  width: number;
  /** What is wrong with the parts; those affected may be missing from rows. */
  problems: string[];
}

/** Cuts "02-api" into its number and name. */
function splitId(id: string): [num: string, name: string] {
  const dash = id.indexOf("-");
  return dash < 0 ? [id, ""] : [id.slice(0, dash), id.slice(dash + 1)];
}

/**
 * Lays the parts out as a tree. A part with several dependencies hangs under
 * the first one of those that finish last, and lists all of them. The critical
 * path is the one `spec-feature --split` writes to PLAN.md.
 */
export function buildTree(all: Part[]): Tree {
  const problems = all.filter((p) => p.error).map((p) => `${p.id}: ${p.error}`);
  const parts = all.filter((p) => !p.error);
  const ids = new Set(parts.map((p) => p.id));
  for (const part of parts) {
    for (const dep of part.depends_on) {
      if (!ids.has(dep)) problems.push(`${part.id}: depends on ${dep}, which does not exist`);
    }
  }

  // Wave 1 has no dependencies; every other part is one after its latest one.
  const waves: Part[][] = [];
  const waveOf = new Map<string, number>();
  let pending = parts;
  while (pending.length > 0) {
    const ready = pending.filter((p) => p.depends_on.every((d) => waveOf.has(d) || !ids.has(d)));
    if (ready.length === 0) {
      problems.push(`dependency cycle: ${pending.map((p) => p.id).join(", ")}`);
      break;
    }
    waves.push(ready);
    for (const part of ready) waveOf.set(part.id, waves.length);
    pending = pending.filter((p) => !waveOf.has(p.id));
  }

  const parentOf = (part: Part) =>
    part.depends_on.find((d) => waveOf.get(d) === waveOf.get(part.id)! - 1);
  const rows: TreeRow[] = [];
  function add(siblings: Part[], indent: string, root: boolean) {
    for (const [i, part] of siblings.entries()) {
      const last = i === siblings.length - 1;
      const [num, name] = splitId(part.id);
      const deps = part.depends_on.map((d) => splitId(d)[0]).join(", ");
      rows.push({
        prefix: root ? "" : indent + (last ? "└──▶ " : "├──▶ "),
        num,
        name,
        pad: "",
        deps: deps ? `← ${deps}` : "no deps",
      });
      const children = waves.flat().filter((p) => parentOf(p) === part.id);
      add(children, root ? " " : indent + (last ? "     " : "│    "), false);
    }
  }
  add(waves[0] ?? [], "", true);
  const length = (r: TreeRow) => r.prefix.length + r.num.length + r.name.length;
  const longest = Math.max(0, ...rows.map(length));
  for (const row of rows) row.pad = " ".repeat(longest - length(row) + 4);

  const critical: string[] = [];
  let current = waves.at(-1)?.[0];
  while (current) {
    critical.unshift(splitId(current.id)[0]);
    const parent = parentOf(current);
    current = parts.find((p) => p.id === parent);
  }
  return { rows, critical, width: Math.max(0, ...waves.map((w) => w.length)), problems };
}
