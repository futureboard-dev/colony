import { Fragment } from "react";

const STAGES = ["draft", "annotate", "split", "launch"] as const;
export type Stage = (typeof STAGES)[number];

interface Props {
  drafted: boolean;
  openNotes: number;
  split: boolean;
  launched: boolean;
  /** Called with the stage whose section should be shown. */
  onGo: (stage: Stage) => void;
}

/** The way from draft to launch, with the stage that needs the user marked. */
export function StageNav({ drafted, openNotes, split, launched, onGo }: Props) {
  const annotated = split && openNotes === 0;
  const done: Record<Stage, boolean> = { draft: drafted, annotate: annotated, split, launch: launched };
  const current: Stage = !drafted && !split ? "draft" : annotated ? "launch" : "annotate";
  return (
    <nav aria-label="Spec stages" className="stages">
      {STAGES.map((stage, i) => (
        <Fragment key={stage}>
          {i > 0 && (
            <span className="arrow" aria-hidden="true">
              →
            </span>
          )}
          <button
            type="button"
            aria-current={stage === current ? "step" : undefined}
            onClick={() => onGo(stage)}
          >
            {stage === current ? "●" : done[stage] ? <span className="ok">✓</span> : "○"} {stage}
          </button>
        </Fragment>
      ))}
    </nav>
  );
}
