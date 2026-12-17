import type { Command } from "../../app/commands";
import type { Task } from "../../app/types";

/** What pressing Enter in the inbox prompt does with the text typed so far. */
export type Intent =
  | { kind: "empty" }
  | { kind: "command"; command: Command }
  | { kind: "task"; task: Task }
  | { kind: "draft" };

/** A completion shown above the prompt; value replaces the text. */
export interface Suggestion {
  value: string;
  detail: string;
}

const MAX_SUGGESTIONS = 6;

/** Resolves typed text: a command name, then a task id, else a spec draft. */
export function intentOf(text: string, commands: Command[], tasks: Task[]): Intent {
  const input = text.trim().toLowerCase();
  if (!input) return { kind: "empty" };
  const command = commands.find((c) => c.name === input);
  if (command) return { kind: "command", command };
  const task = tasks.find((t) => t.id.toLowerCase() === input);
  if (task) return { kind: "task", task };
  return { kind: "draft" };
}

/** The line under the prompt saying what Enter will do. */
export function hintFor(intent: Intent): string {
  switch (intent.kind) {
    case "empty":
      return "a command or task id, or describe a feature to draft a spec · tab completes · ↑ history";
    case "command": {
      const { name, opens, summary } = intent.command;
      return name === opens ? `↵ opens ${opens}` : `↵ opens ${opens} · ${summary} there`;
    }
    case "task":
      return `↵ opens ${intent.task.id} · ${intent.task.description} (${intent.task.state})`;
    case "draft":
      return "↵ drafts a new spec from this text";
  }
}

/**
 * Commands and task ids starting with a single typed word. Free text has
 * spaces, so a description never shows completions.
 */
export function suggestionsFor(text: string, commands: Command[], tasks: Task[]): Suggestion[] {
  const input = text.trim().toLowerCase();
  if (!input || /\s/.test(input)) return [];
  const fromCommands = commands
    .filter((c) => c.name.startsWith(input))
    .map((c) => ({ value: c.name, detail: c.name === c.opens ? "screen" : c.summary }));
  const fromTasks = tasks
    .filter((t) => t.id.toLowerCase().startsWith(input))
    .map((t) => ({ value: t.id, detail: `${t.state} · ${t.description}` }));
  const all = [...fromCommands, ...fromTasks];
  // Typing a whole name already shows what Enter does.
  if (all.length === 1 && all[0]!.value.toLowerCase() === input) return [];
  return all.slice(0, MAX_SUGGESTIONS);
}

const HISTORY_KEY = "colony.prompt.history";
const HISTORY_LIMIT = 50;

/** Entries typed before, oldest first. */
export function loadHistory(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(HISTORY_KEY) ?? "[]");
    return Array.isArray(saved) ? saved.filter((e): e is string => typeof e === "string") : [];
  } catch {
    return []; // unreadable history only loses the recall
  }
}

/** Adds an entry, moving a repeat to the end, and returns the new history. */
export function remember(entry: string): string[] {
  const history = [...loadHistory().filter((e) => e !== entry), entry].slice(-HISTORY_LIMIT);
  try {
    localStorage.setItem(HISTORY_KEY, JSON.stringify(history));
  } catch {
    // storage full or blocked: the entry is kept for this page only
  }
  return history;
}
