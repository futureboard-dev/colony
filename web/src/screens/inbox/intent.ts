import type { Command } from "../../app/commands";
import type { Task } from "../../app/types";

/** What pressing Enter in the inbox prompt does with the text typed so far. */
export type Intent =
  | { kind: "empty" }
  | { kind: "command"; command: Command }
  | { kind: "unknown"; name: string }
  | { kind: "draft"; description: string }
  | { kind: "task"; task: Task }
  | { kind: "ask"; question: string; task: Task | null; followUp: boolean };

/** An open conversation's task: null when it is about the loop log alone. */
export type Conversation = { task: Task | null } | null;

/** States in which a task is being worked on or waits for the user. */
const ACTIVE = ["running", "blocked", "needs-fix"];

/** A completion shown above the prompt; value replaces the text. */
export interface Suggestion {
  value: string;
  detail: string;
}

const MAX_TASK_SUGGESTIONS = 6;

/**
 * Resolves typed text: a command after "/" ("/spec <text>" drafts a spec), a
 * task id alone, else a question to the AI. Drafting needs the explicit
 * "/spec" because it is the costly action, and a slip should only ask.
 */
export function intentOf(
  text: string,
  commands: Command[],
  tasks: Task[],
  conversation: Conversation = null,
): Intent {
  const input = text.trim();
  if (!input) return { kind: "empty" };
  if (input.startsWith("/")) return commandIntent(input.slice(1), commands);
  const task = findTask(tasks, input);
  if (task) return { kind: "task", task };
  return askIntent(input, tasks, conversation);
}

function commandIntent(rest: string, commands: Command[]): Intent {
  const name = rest.split(/\s/, 1)[0]!.toLowerCase();
  const description = rest.slice(name.length).trim();
  if (name === "spec" && description) return { kind: "draft", description };
  const command = commands.find((c) => c.name === name);
  return command ? { kind: "command", command } : { kind: "unknown", name };
}

/**
 * A question is about the task named first, else the open conversation's,
 * else the only active task, else the loop log alone.
 */
function askIntent(question: string, tasks: Task[], conversation: Conversation): Intent {
  const [first = "", ...words] = question.split(/\s+/);
  const named = findTask(tasks, first);
  if (named) return { kind: "ask", question: words.join(" "), task: named, followUp: false };
  if (conversation) return { kind: "ask", question, task: conversation.task, followUp: true };
  const active = tasks.filter((t) => ACTIVE.includes(t.state));
  return { kind: "ask", question, task: active.length === 1 ? active[0]! : null, followUp: false };
}

function findTask(tasks: Task[], id: string): Task | undefined {
  return tasks.find((t) => t.id.toLowerCase() === id.toLowerCase());
}

/** The line under the prompt saying what Enter will do. */
export function hintFor(intent: Intent): string {
  switch (intent.kind) {
    case "empty":
      return "ask the AI, a task id opens it, / for commands · /spec <text> drafts a spec · tab completes · ↑ history";
    case "command": {
      const { name, opens, summary } = intent.command;
      return name === opens ? `↵ opens ${opens}` : `↵ opens ${opens} · ${summary} there`;
    }
    case "unknown":
      return intent.name ? `no command /${intent.name} · tab completes` : "type a command · tab completes";
    case "draft":
      return "↵ drafts a new spec from this text";
    case "task":
      return `↵ opens ${intent.task.id} · ${intent.task.description} (${intent.task.state})`;
    case "ask": {
      const { task, followUp } = intent;
      if (followUp) return `↵ asks a follow-up about ${task ? task.id : "the loop log"}`;
      if (task) return `↵ asks the AI about ${task.id} (${task.state}) · it reads the log, worktree and diff`;
      return "↵ asks the AI about the loop log · start with a task id to ask about one task";
    }
  }
}

/**
 * Commands after "/" and task ids, completing a single typed word. A sentence
 * has spaces, so a question never shows completions.
 */
export function suggestionsFor(text: string, commands: Command[], tasks: Task[]): Suggestion[] {
  const input = text.trim().toLowerCase();
  if (!input || /\s/.test(input)) return [];
  const all = input.startsWith("/")
    ? commands
        .filter((c) => c.name.startsWith(input.slice(1)))
        .map((c) => ({ value: `/${c.name}`, detail: c.name === c.opens ? "screen" : c.summary }))
    : tasks
        .filter((t) => t.id.toLowerCase().startsWith(input))
        .slice(0, MAX_TASK_SUGGESTIONS)
        .map((t) => ({ value: t.id, detail: `${t.state} · ${t.description}` }));
  // Typing a whole name already shows what Enter does.
  if (all.length === 1 && all[0]!.value.toLowerCase() === input) return [];
  return all;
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
