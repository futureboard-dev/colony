import { Divider } from "../inbox/Divider";
import type { Note } from "./doc";

interface Props {
  notes: Note[];
  /** Notes that the last revision took care of. */
  resolved: number;
  disabled: boolean;
  error: string | null;
  onDelete: (note: Note) => void;
  onRevise: () => void;
}

/** The open notes beside the editor, and the button that has them worked in. */
export function Annotations({ notes, resolved, disabled, error, onDelete, onRevise }: Props) {
  const count = notes.length;
  return (
    <aside className="annotations" aria-label="Annotations">
      <Divider label="annotations"> ({count} open)</Divider>
      {count === 0 && <p className="dim">select text in the spec to add a note</p>}
      {notes.map((note) => (
        <div key={note.fileLine} className="annotation">
          <span className="where">
            L{note.line} · "{note.quote}"
            <button
              type="button"
              className="link"
              aria-label={`Delete note on line ${note.line}: ${note.comment}`}
              disabled={disabled}
              onClick={() => onDelete(note)}
            >
              [delete]
            </button>
          </span>
          <span>{note.comment}</span>
        </div>
      ))}
      {resolved > 0 && (
        <div className="annotation resolved">
          <span className="ok">✓</span> {resolved} resolved in the last revision
        </div>
      )}
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
      <button type="button" className="primary" disabled={disabled || count === 0} onClick={onRevise}>
        ⟳ revise with {count} {count === 1 ? "note" : "notes"}
      </button>
      <p className="hint">
        runs <span>colony spec-feature --continue</span>
      </p>
    </aside>
  );
}
