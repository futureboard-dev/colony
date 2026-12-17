import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { api } from "../../app/api";
import type { Command } from "../../app/commands";
import { useEvents } from "../../app/events";
import { navigate } from "../../app/router";
import { startDraft } from "./draft";
import { errorText } from "./errors";
import { AskPanel, type Turn } from "./AskPanel";
import { hintFor, intentOf, loadHistory, remember, suggestionsFor, type Intent } from "./intent";

/** Questions to the AI about one task, or the loop log when taskId is null. */
interface Conversation {
  taskId: string | null;
  turns: Turn[];
}

interface AskAnswer {
  answer: string;
  cli: string;
  model: string;
}

/**
 * Asks the AI, opens a task typed by id, or runs a command after "/";
 * "/spec <text>" drafts a spec. Tab completes, ↑↓ pick a completion or
 * walk the history.
 */
export function Prompt() {
  const id = useId();
  const commands = useCommands();
  const tasks = useEvents().state?.tasks ?? [];
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [history, setHistory] = useState(loadHistory);
  // Index into history while ↑↓ walk it; null while typing.
  const [browsing, setBrowsing] = useState<number | null>(null);
  // The completion ↑↓ point at, or -1 for none.
  const [picked, setPicked] = useState(-1);
  const [conversation, setConversation] = useState<Conversation | null>(null);
  // Cancels the answer on its way when the conversation closes.
  const asking = useRef<AbortController | null>(null);
  useEffect(() => () => asking.current?.abort(), []);

  const askTask = conversation && (tasks.find((t) => t.id === conversation.taskId) ?? null);
  const open = conversation ? { task: askTask } : null;
  const suggestions = browsing === null ? suggestionsFor(text, commands, tasks) : [];
  const intent = intentOf(text, commands, tasks, open);
  const waiting = conversation?.turns.some((t) => t.answer === undefined && !t.error) ?? false;

  function type(value: string) {
    setText(value);
    setBrowsing(null);
    setPicked(-1);
  }

  async function submit(value: string) {
    const input = value.trim();
    if (!input || sending) return;
    // Enter can come before the command list has loaded.
    const list = commands.length ? commands : (await import("../../app/commands")).commands;
    const target = intentOf(input, list, tasks, open);
    if (target.kind === "empty" || target.kind === "unknown") return;
    if (target.kind === "ask") {
      if (waiting) return;
      setHistory(remember(input));
      type("");
      ask(target);
      return;
    }
    if (target.kind === "command" || target.kind === "task") {
      setHistory(remember(input));
      type("");
      if (target.kind === "command") target.command.run();
      else navigate(`/task/${target.task.id}`);
      return;
    }
    setSending(true);
    setError(null);
    try {
      navigate(`/specs/${await startDraft(target.description)}`);
      setHistory(remember(input));
    } catch (err) {
      setError(errorText(err));
      setSending(false);
    }
  }

  function ask({ question, task, followUp }: Extract<Intent, { kind: "ask" }>) {
    const earlier = followUp && conversation ? conversation.turns : [];
    if (!followUp) asking.current?.abort();
    const controller = (asking.current = new AbortController());
    const taskId = task?.id ?? null;
    setConversation({ taskId, turns: [...earlier, { question }] });
    const settle = (result: Partial<Turn>) =>
      setConversation((c) =>
        c && asking.current === controller
          ? { ...c, turns: c.turns.map((t, i) => (i === c.turns.length - 1 ? { ...t, ...result } : t)) }
          : c,
      );
    const history = earlier
      .filter((t) => t.answer !== undefined)
      .map((t) => ({ question: t.question, answer: t.answer }));
    api<AskAnswer>("/api/ask", {
      method: "POST",
      body: { question, task: taskId ?? "", history },
      signal: controller.signal,
    }).then(
      ({ answer, cli, model }) => settle({ answer, by: `${cli} · ${model || "default model"}` }),
      (err) => {
        if (!controller.signal.aborted) settle({ error: errorText(err) });
      },
    );
  }

  function closeConversation() {
    asking.current?.abort();
    asking.current = null;
    setConversation(null);
  }

  function walkHistory(to: number | null) {
    setBrowsing(to);
    setText(to === null ? "" : history[to]!);
  }

  function onKeyDown(event: KeyboardEvent) {
    switch (event.key) {
      case "Tab": {
        const choice = suggestions[Math.max(picked, 0)];
        if (!choice || event.shiftKey) return; // let focus move on
        type(choice.value);
        break;
      }
      case "ArrowDown":
        if (browsing !== null) walkHistory(browsing + 1 < history.length ? browsing + 1 : null);
        else if (suggestions.length) setPicked(Math.min(picked + 1, suggestions.length - 1));
        else return;
        break;
      case "ArrowUp":
        if (picked >= 0) setPicked(picked - 1);
        else if (browsing !== null) walkHistory(Math.max(browsing - 1, 0));
        else if (text === "" && history.length) walkHistory(history.length - 1);
        else return;
        break;
      case "Enter":
        if (picked < 0) return; // the form submits the text
        void submit(suggestions[picked]!.value);
        break;
      case "Escape":
        if (picked >= 0) setPicked(-1);
        else if (text === "" && conversation) closeConversation();
        else type("");
        break;
      default:
        return;
    }
    event.preventDefault();
  }

  function onSubmit(event: FormEvent) {
    event.preventDefault();
    void submit(text);
  }

  return (
    <form className="inbox-prompt" onSubmit={onSubmit}>
      {conversation && <AskPanel task={askTask} turns={conversation.turns} onClose={closeConversation} />}
      {suggestions.length > 0 && (
        <div role="listbox" id={`${id}-list`} aria-label="Completions" className="suggestions">
          {suggestions.map((s, i) => (
            <button
              key={s.value}
              type="button"
              role="option"
              id={`${id}-${i}`}
              tabIndex={-1}
              aria-selected={i === picked}
              onMouseDown={(event) => event.preventDefault()} // keep focus in the input
              onClick={() => type(s.value)}
            >
              <span className="value">{s.value}</span>
              <span className="detail">{s.detail}</span>
            </button>
          ))}
        </div>
      )}
      <div className="box">
        <span className="chevron" aria-hidden="true">
          ❯
        </span>
        <label htmlFor={id} className="hidden-label">
          Command
        </label>
        <input
          id={id}
          role="combobox"
          aria-expanded={suggestions.length > 0}
          aria-controls={`${id}-list`}
          aria-activedescendant={picked >= 0 ? `${id}-${picked}` : undefined}
          aria-describedby={`${id}-hint`}
          autoComplete="off"
          placeholder={
            conversation ? "ask a follow-up · esc closes the answers" : "ask the AI, T-039, or / for commands"
          }
          value={text}
          readOnly={sending}
          onChange={(event) => type(event.target.value)}
          onKeyDown={onKeyDown}
        />
        <span className="cur" aria-hidden="true">
          ▍
        </span>
        <span className="keycap">⌘K</span>
      </div>
      <p id={`${id}-hint`} className={`hint ${intent.kind}`}>
        {waiting && intent.kind === "ask" ? "waiting for the answer · esc on an empty prompt closes it" : hintFor(intent)}
      </p>
      {sending && <p role="status">starting a draft…</p>}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
    </form>
  );
}

/**
 * The command list, loaded after the first render: commands imports the route
 * table, which imports this screen, so a static import fails when the route
 * table is loaded first.
 */
function useCommands(): Command[] {
  const [commands, setCommands] = useState<Command[]>([]);
  useEffect(() => {
    let live = true;
    void import("../../app/commands").then((m) => live && setCommands(m.commands));
    return () => {
      live = false;
    };
  }, []);
  return commands;
}
