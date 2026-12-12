import { diffArrays } from "diff";
import type { Spec } from "./types";

export interface Note {
  /** Line of the comment in TASK.md as stored; identifies the note. */
  fileLine: number;
  /** Displayed number of the line it is about. */
  line: number;
  quote: string;
  comment: string;
}

interface Line {
  text: string;
  /** Position among the displayed lines, from 1. */
  line: number;
  /** Position in TASK.md as stored, from 1. The notes endpoint uses this. */
  fileLine: number;
  notes: Note[];
}

export type Heading = "h1" | "h2" | null;

export interface Row {
  change: "added" | "removed" | null;
  text: string;
  heading: Heading;
  /** Null for a removed line, which is no longer in the file. */
  source: Line | null;
}

export interface Doc {
  rows: Row[];
  notes: Note[];
  added: number;
  removed: number;
}

const NOTE = /^<!-- note: "(.*?)" — (.*) -->$/;

/** Undoes the server's escape of the end of a comment. */
function unescape(text: string): string {
  return text.replaceAll("--&gt;", "-->");
}

/** Splits a stored spec into its lines, with each note on the line before it. */
export function parseLines(markdown: string): Line[] {
  const raw = markdown.split("\n").map((l) => l.replace(/\r$/, ""));
  if (raw.at(-1) === "") raw.pop();
  const lines: Line[] = [];
  for (const [i, text] of raw.entries()) {
    const note = NOTE.exec(text);
    const target = lines.at(-1);
    if (note && target) {
      const [, quote = "", comment = ""] = note;
      target.notes.push({
        fileLine: i + 1,
        line: target.line,
        quote: unescape(quote),
        comment: unescape(comment),
      });
    } else {
      lines.push({ text, line: lines.length + 1, fileLine: i + 1, notes: [] });
    }
  }
  return lines;
}

/** The editor's rows: the current lines, and those the last revision removed. */
export function buildDoc(task: string, prev: string | null): Doc {
  const lines = parseLines(task);
  const now = lines.map((l) => l.text);
  const before = prev === null ? now : parseLines(prev).map((l) => l.text);
  const doc: Doc = { rows: [], notes: lines.flatMap((l) => l.notes), added: 0, removed: 0 };
  let next = 0;
  for (const { value, added, removed } of diffArrays(before, now)) {
    if (added) doc.added += value.length;
    if (removed) doc.removed += value.length;
    for (const text of value) {
      doc.rows.push({
        change: added ? "added" : removed ? "removed" : null,
        text,
        heading: null,
        source: removed ? null : lines[next++]!,
      });
    }
  }
  markHeadings(doc.rows);
  return doc;
}

/** Finds headings, leaving out "#" comments in code blocks. */
function markHeadings(rows: Row[]): void {
  let inCode = false;
  for (const row of rows) {
    if (/^\s*(```|~~~)/.test(row.text)) {
      // A removed fence does not open or close a block of the current text.
      if (row.source) inCode = !inCode;
    } else if (!inCode && /^#{1,6} /.test(row.text)) {
      row.heading = row.text.startsWith("# ") ? "h1" : "h2";
    }
  }
}

export interface Segment {
  text: string;
  noted: boolean;
}

/** Cuts a line at the passages its notes quote. */
export function segments(text: string, notes: Note[]): Segment[] {
  const noted = new Array<boolean>(text.length).fill(false);
  for (const { quote } of notes) {
    // The server stores every run of white space in a quote as one space.
    const words = quote.split(" ").map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
    const match = new RegExp(words.join("\\s+")).exec(text);
    // A quote that spans lines or was edited is not found: mark the whole line.
    const start = match ? match.index : text.length - text.trimStart().length;
    noted.fill(true, start, match ? start + match[0].length : undefined);
  }
  const result: Segment[] = [];
  for (const [i, isNoted] of noted.entries()) {
    const last = result.at(-1);
    if (last?.noted === isNoted) last.text += text[i];
    else result.push({ text: text[i]!, noted: isNoted });
  }
  return result;
}

/** Whether TASK.md differs from its previous revision in more than notes. */
export function isRevised({ task, prev }: Pick<Spec, "task" | "prev">): boolean {
  if (task === null || prev === null) return false;
  const text = (markdown: string) =>
    parseLines(markdown)
      .map((l) => l.text)
      .join("\n");
  return text(task) !== text(prev);
}

/**
 * Names the revision. Only the latest previous text is stored, so the exact
 * number after the first revision is not known.
 */
export function revision(spec: Pick<Spec, "task" | "prev">): string {
  return isRevised(spec) ? "rev 02+" : "rev 01";
}

/** How many notes of the previous revision are gone from the current one. */
export function resolvedNotes(spec: Pick<Spec, "task" | "prev">): number {
  if (!isRevised(spec)) return 0;
  const notes = (markdown: string) =>
    parseLines(markdown).flatMap((l) => l.notes.map((n) => `${n.quote}\n${n.comment}`));
  const open = new Set(notes(spec.task!));
  return notes(spec.prev!).filter((n) => !open.has(n)).length;
}
