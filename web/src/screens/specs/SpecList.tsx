import { useState } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import { Divider } from "../inbox/Divider";
import { revision } from "./doc";
import { NewSpec } from "./NewSpec";
import { queueStatus } from "./queue";
import type { Spec, SpecSummary } from "./types";
import { fetchSpecs, useJobEnd, useLoad } from "./useSpecs";

interface Entry extends SpecSummary {
  /** Empty if there is no TASK.md. */
  rev: string;
}

/** The list endpoint has no revision, so each spec is read for it. */
async function fetchEntries(signal: AbortSignal): Promise<Entry[]> {
  const specs = await fetchSpecs(signal);
  return Promise.all(
    specs.map(async (summary) => {
      if (!summary.has_task) return { ...summary, rev: "" };
      try {
        return { ...summary, rev: revision(await api<Spec>(`/api/specs/${summary.slug}`, { signal })) };
      } catch {
        return { ...summary, rev: "rev ?" }; // one bad spec must not hide the others
      }
    }),
  );
}

/** Every spec of the project, and the form for a new one. */
export function SpecList() {
  const { state } = useEvents();
  const { data: specs, error, reload } = useLoad(fetchEntries);
  useJobEnd(reload);
  const [adding, setAdding] = useState(false);
  return (
    <>
      <Divider level={1} label="specs">
        {specs && ` (${specs.length})`}
      </Divider>
      {error && (
        <p role="status" className="error">
          {error}
        </p>
      )}
      {specs?.length === 0 && <p className="dim">no specs yet</p>}
      {specs && specs.length > 0 && (
        <ul className="spec-list">
          {specs.map(({ slug, rev, parts, updated_at }) => (
            <li key={slug}>
              <a href={`#/specs/${slug}`}>{slug}</a>
              <span>{rev || "no TASK.md"}</span>
              <span>{parts > 0 ? `${parts} part${parts === 1 ? "" : "s"}` : "not split"}</span>
              <span>{queueStatus(state, slug).label}</span>
              <span>{updated_at.slice(0, 16).replace("T", " ")}</span>
            </li>
          ))}
        </ul>
      )}
      {adding ? (
        <NewSpec taken={specs?.map((s) => s.slug) ?? []} onCancel={() => setAdding(false)} />
      ) : (
        <button type="button" className="primary" onClick={() => setAdding(true)}>
          + new spec
        </button>
      )}
    </>
  );
}
