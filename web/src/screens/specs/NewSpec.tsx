import { useId, useState, type DragEvent, type FormEvent } from "react";
import { navigate } from "../../app/router";
import { slugFor } from "../inbox/draft";
import { errorText } from "../inbox/errors";
import { JobProgress } from "./JobProgress";
import { addUploads, readUpload, requirementFiles, type Upload } from "./uploads";
import { useJob } from "./useJob";
import { PROVIDERS, useProvider } from "./useSpecs";

interface Props {
  /** Names that already exist. */
  taken: string[];
  onCancel: () => void;
}

/**
 * Drafts a spec from typed text and dropped files. The form stays until the
 * draft has succeeded, so a failure does not lose the text.
 */
export function NewSpec({ taken, onCancel }: Props) {
  const id = useId();
  const [text, setText] = useState("");
  const [typedSlug, setTypedSlug] = useState<string | null>(null);
  const [uploads, setUploads] = useState<Upload[]>([]);
  const [fileError, setFileError] = useState<string | null>(null);
  const [provider, setProvider] = useProvider();
  const { job, busy, error, start } = useJob((ended) => {
    if (ended.exit_code === 0) navigate(`/specs/${ended.argv[1]}`);
  });

  const files = requirementFiles(text, uploads);
  const title = text.trim() || uploads[0]?.name.replace(/\.[^.]*$/, "") || "";
  const slug = typedSlug ?? (title && slugFor(title, taken));

  async function add(list: FileList) {
    setFileError(null);
    try {
      const added = await Promise.all([...list].map(readUpload));
      setUploads((old) => addUploads(old, added));
    } catch (err) {
      setFileError(errorText(err));
    }
  }

  function drop(event: DragEvent) {
    event.preventDefault();
    if (!busy) void add(event.dataTransfer.files);
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || files.length === 0 || !slug) return;
    void start({ cmd: "spec-feature", args: [slug], fields: { provider }, files });
  }

  return (
    <form
      className="new-spec"
      aria-label="New spec"
      onSubmit={submit}
      onDragOver={(event) => event.preventDefault()}
      onDrop={drop}
    >
      <label htmlFor={`${id}-text`}>what to build</label>
      <textarea
        id={`${id}-text`}
        autoFocus
        rows={10}
        value={text}
        readOnly={busy}
        onChange={(event) => setText(event.target.value)}
      />
      <label className="drop">
        drop requirement files here, or <span className="accent">choose files</span>
        <input
          type="file"
          multiple
          aria-label="Requirement files"
          disabled={busy}
          onChange={(event) => {
            if (event.target.files) void add(event.target.files);
            event.target.value = ""; // so the same file can be chosen again
          }}
        />
      </label>
      {uploads.length > 0 && (
        <ul className="uploads">
          {uploads.map(({ name }) => (
            <li key={name}>
              {name}{" "}
              <button
                type="button"
                className="link"
                aria-label={`Remove ${name}`}
                disabled={busy}
                onClick={() => setUploads((old) => old.filter((u) => u.name !== name))}
              >
                [remove]
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="fields">
        <label htmlFor={`${id}-slug`}>name</label>
        <input
          id={`${id}-slug`}
          className="slug"
          autoComplete="off"
          spellCheck={false}
          value={slug}
          readOnly={busy}
          // Emptying the field goes back to the name taken from the text.
          onChange={(event) => setTypedSlug(event.target.value || null)}
        />
        <label htmlFor={`${id}-provider`}>provider</label>
        <select
          id={`${id}-provider`}
          value={provider}
          disabled={busy}
          onChange={(event) => setProvider(event.target.value)}
        >
          {PROVIDERS.map((name) => (
            <option key={name}>{name}</option>
          ))}
        </select>
      </div>
      <div className="fields">
        <button type="submit" className="primary" disabled={busy || files.length === 0}>
          ❯ draft
        </button>
        <button type="button" disabled={busy} onClick={onCancel}>
          cancel
        </button>
      </div>
      {(fileError ?? error) && (
        <p role="status" className="error">
          {fileError ?? error}
        </p>
      )}
      {job && <JobProgress job={job} />}
    </form>
  );
}
