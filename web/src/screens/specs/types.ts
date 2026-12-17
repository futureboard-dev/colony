// Response shapes of the spec endpoints (pkg/server/specs.go).

/** One entry of GET /api/specs. */
export interface SpecSummary {
  slug: string;
  has_task: boolean;
  has_plan: boolean;
  parts: number;
  updated_at: string;
}

export interface Part {
  id: string;
  depends_on: string[];
  owns: string[];
  /** Set if the part file could not be read. */
  error: string;
}

/** Body of GET /api/specs/{slug}. A file that does not exist is null. */
export interface Spec {
  slug: string;
  task: string | null;
  /** TASK.md as it was before the latest revision, notes included. */
  prev: string | null;
  plan: string | null;
  parts: Part[];
}
