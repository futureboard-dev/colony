import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { isTyping } from "../../app/keys";
import { segments, type Doc, type Row } from "./doc";
import { LINE_ATTRIBUTE, readSelection, type Quote } from "./selection";

interface Props {
  doc: Doc;
  /** Whether there is an earlier revision to compare with. */
  revised: boolean;
  /** Set while a job may be rewriting the file. */
  disabled: boolean;
  /** Resolves to whether the note was saved. */
  onAnnotate: (quote: Quote, comment: string) => Promise<boolean>;
}

/** TASK.md, read-only, with the last revision's changes and the notes on it. */
export function Editor({ doc, revised, disabled, onAnnotate }: Props) {
  const body = useRef<HTMLDivElement>(null);
  const [selected, setSelected] = useState<Quote | null>(null);
  const [target, setTarget] = useState<Quote | null>(null); // the note being written

  useEffect(() => {
    const onChange = () => setSelected(readSelection(body.current!, document.getSelection()));
    document.addEventListener("selectionchange", onChange);
    return () => document.removeEventListener("selectionchange", onChange);
  }, []);

  useEffect(() => {
    if (!selected || disabled) return;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "a" || event.metaKey || event.ctrlKey || event.altKey) return;
      if (isTyping(event)) return;
      event.preventDefault(); // or the "a" ends up in the field it opens
      setTarget(selected);
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [selected, disabled]);

  const notes = doc.notes.length;
  return (
    <section className="editor" data-stage="annotate" aria-label="Spec">
      <div className="bar" data-stage="draft">
        <h1>TASK.md</h1>
        {revised && (
          <span className="changes">
            <span className="ok">+{doc.added}</span> <span className="alarm">−{doc.removed}</span>{" "}
            since the last revision
          </span>
        )}
        <span className="note-count">
          ◆ {notes} {notes === 1 ? "note" : "notes"}
        </span>
      </div>
      <div ref={body} className="lines">
        {doc.rows.map((row, i) => (
          <EditorRow key={i} row={row}>
            {target && row.source?.fileLine === target.line && (
              <NoteForm
                key={`${target.line} ${target.quote}`}
                quote={target.quote}
                disabled={disabled}
                onCancel={() => setTarget(null)}
                onSubmit={async (comment) => {
                  if (await onAnnotate(target, comment)) setTarget(null);
                }}
              />
            )}
          </EditorRow>
        ))}
      </div>
      <div className="mode-line">
        <span className="accent">NORMAL</span>
        <span>select text →</span>
        <button
          type="button"
          className="link"
          disabled={!selected || disabled}
          onMouseDown={(event) => event.preventDefault()} // keeps the selection
          onClick={() => setTarget(selected)}
        >
          a · annotate
        </button>
        <span className="format">utf-8 · md</span>
      </div>
    </section>
  );
}

function EditorRow({ row, children }: { row: Row; children?: ReactNode }) {
  const { change, heading, source, text } = row;
  const notes = source?.notes ?? [];
  const sign = change === "added" ? "+" : change === "removed" ? "−" : "";
  const className = ["line", change, heading, notes.length > 0 && "noted"].filter(Boolean).join(" ");
  return (
    <>
      <div className={className}>
        <span className="number">{source?.line}</span>
        <span className="gutter">{notes.length > 0 ? "◆" : sign}</span>
        <span className="text" {...(source && { [LINE_ATTRIBUTE]: source.fileLine })}>
          {notes.length === 0
            ? text
            : segments(text, notes).map((segment, i) =>
                segment.noted ? <u key={i}>{segment.text}</u> : segment.text,
              )}
        </span>
        {notes.length > 0 && (
          <span className="inline-note">{notes.map((n) => `◆ ${n.comment}`).join("  ")}</span>
        )}
      </div>
      {children}
    </>
  );
}

interface FormProps {
  quote: string;
  disabled: boolean;
  onSubmit: (comment: string) => Promise<void>;
  onCancel: () => void;
}

/** Writes a note under the line it is about: ↵ saves, esc closes. */
function NoteForm({ quote, disabled, onSubmit, onCancel }: FormProps) {
  const [comment, setComment] = useState("");
  const [saving, setSaving] = useState(false);
  async function submit(event: FormEvent) {
    event.preventDefault();
    const text = comment.trim();
    if (!text || saving || disabled) return;
    setSaving(true);
    await onSubmit(text);
    setSaving(false);
  }
  return (
    <form
      className="note-form"
      onSubmit={(event) => void submit(event)}
      onKeyDown={(event) => event.key === "Escape" && onCancel()}
    >
      <span className="quote">◆ "{quote}"</span>
      <input
        autoFocus
        aria-label="Note"
        placeholder="what should change"
        value={comment}
        onChange={(event) => setComment(event.target.value)}
      />
      <button type="submit" disabled={disabled || saving || !comment.trim()}>
        ↵ annotate
      </button>
      <button type="button" onClick={onCancel}>
        esc · cancel
      </button>
    </form>
  );
}
