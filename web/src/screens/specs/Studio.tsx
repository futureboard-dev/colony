import { useCallback, useRef, useState } from "react";
import { api, ApiError } from "../../app/api";
import { useEvents } from "../../app/events";
import { errorText } from "../inbox/errors";
import { Annotations } from "./Annotations";
import { buildDoc, isRevised, resolvedNotes, revision } from "./doc";
import { Editor } from "./Editor";
import { JobProgress } from "./JobProgress";
import { Launch } from "./Launch";
import { queueStatus } from "./queue";
import type { Quote } from "./selection";
import { Split } from "./Split";
import { StageNav } from "./StageNav";
import type { Spec } from "./types";
import { useJob } from "./useJob";
import { PROVIDERS, useLoad, useProvider } from "./useSpecs";

/** One spec, from its draft to the launch. */
export function Studio({ slug }: { slug: string }) {
  const url = `/api/specs/${encodeURIComponent(slug)}`;
  const { state } = useEvents();
  const load = useCallback(
    async (signal: AbortSignal) => {
      try {
        return await api<Spec>(url, { signal });
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return "missing" as const;
        throw err;
      }
    },
    [url],
  );
  const { data, error: loadError, reload } = useLoad(load);
  const { job, busy, error: jobError, start } = useJob(reload, slug);
  const [provider, setProvider] = useProvider();
  const [noteError, setNoteError] = useState<string | null>(null);
  const root = useRef<HTMLDivElement>(null);

  /** Changes a note and shows the result; returns whether it worked. */
  async function changeNotes(path: string, method: "POST" | "DELETE", body?: Quote & { comment: string }) {
    setNoteError(null);
    try {
      await api(url + path, { method, body });
      reload();
      return true;
    } catch (err) {
      setNoteError(errorText(err));
      return false;
    }
  }

  const run = (fields: Record<string, string>) =>
    void start({ cmd: "spec-feature", args: [slug], fields: { ...fields, provider } });

  const spec = data === "missing" ? null : data;
  const doc = spec && spec.task !== null ? buildDoc(spec.task, spec.prev) : null;
  const queue = queueStatus(state, slug);
  const splitting = job?.running && job.argv.includes("--split") ? (job.started_at ?? "") : null;
  return (
    <div ref={root} className="studio">
      <header className="studio-header">
        <span className="title">
          specs/<span className="name">{slug}</span>
        </span>
        <StageNav
          drafted={doc !== null}
          openNotes={doc?.notes.length ?? 0}
          split={(spec?.parts.length ?? 0) > 0}
          launched={queue.label !== "not queued"}
          onGo={(stage) =>
            root.current?.querySelector(`[data-stage="${stage}"]`)?.scrollIntoView({ block: "start" })
          }
        />
        <span className="meta">
          {doc && `${revision(spec!)} · `}
          <select
            aria-label="Provider"
            title="model provider for revise and split"
            value={provider}
            disabled={busy}
            onChange={(event) => setProvider(event.target.value)}
          >
            {PROVIDERS.map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
        </span>
      </header>
      {(loadError ?? jobError) && (
        <p role="status" className="error">
          {loadError ?? jobError}
        </p>
      )}
      {job && <JobProgress job={job} />}
      {data === "missing" && !busy && (
        <p role="status" className="dim">
          no spec named {slug}. If it is being drafted, it appears here when the draft is done.{" "}
          <a href="#/specs">all specs</a>
        </p>
      )}
      {spec && (
        <>
          <div className="columns">
            {doc ? (
              <>
                <Editor
                  doc={doc}
                  revised={isRevised(spec)}
                  disabled={busy}
                  onAnnotate={(quote, comment) => changeNotes("/notes", "POST", { ...quote, comment })}
                />
                <Annotations
                  notes={doc.notes}
                  resolved={resolvedNotes(spec)}
                  disabled={busy}
                  error={noteError}
                  onDelete={(note) => void changeNotes(`/notes/${note.fileLine}`, "DELETE")}
                  onRevise={() => run({ continue: "true" })}
                />
              </>
            ) : (
              <p className="dim">this spec has no TASK.md</p>
            )}
          </div>
          <div className="columns">
            <Split
              parts={spec.parts}
              queue={queue}
              disabled={busy || !doc}
              splitting={splitting}
              onSplit={(force) => run(force ? { split: "true", force: "true" } : { split: "true" })}
            />
            <Launch slug={slug} hasTask={doc !== null} parts={spec.parts.length} disabled={busy} />
          </div>
        </>
      )}
    </div>
  );
}
