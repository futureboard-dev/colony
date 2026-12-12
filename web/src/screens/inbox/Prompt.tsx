import { useId, useState, type FormEvent } from "react";
import { navigate } from "../../app/router";
import { startDraft } from "./draft";
import { errorText } from "./errors";

/** Runs a command typed by name; drafts a spec from any other text. */
export function Prompt() {
  const id = useId();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const input = text.trim();
    if (!input || sending) return;
    // Loaded here because commands imports the route table, which imports this
    // screen: a static import fails when the route table is loaded first.
    const { commands } = await import("../../app/commands");
    const command = commands.find((c) => c.name === input.toLowerCase());
    if (command) {
      setText("");
      command.run();
      return;
    }
    setSending(true);
    setError(null);
    try {
      navigate(`/specs/${await startDraft(input)}`);
    } catch (err) {
      setError(errorText(err));
      setSending(false);
    }
  }

  return (
    <form className="inbox-prompt" onSubmit={(event) => void submit(event)}>
      <div className="box">
        <span className="chevron" aria-hidden="true">
          ❯
        </span>
        <label htmlFor={id} className="hidden-label">
          Command
        </label>
        <input
          id={id}
          autoComplete="off"
          placeholder="spec, loop, craft, swarm… or describe what to build"
          value={text}
          readOnly={sending}
          onChange={(event) => setText(event.target.value)}
        />
        <span className="cur" aria-hidden="true">
          ▍
        </span>
        <span className="keycap">⌘K</span>
      </div>
      {sending && <p role="status">starting a draft…</p>}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
    </form>
  );
}
