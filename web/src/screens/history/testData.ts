import type { Session, Step } from "../../app/types";

export function makeSession(overrides: Partial<Session> = {}): Session {
  return {
    id: "loop-1",
    type: "loop",
    mission_name: "loop-token-store",
    task_id: "",
    status: "completed",
    started_at: "2026-12-12T08:00:00Z",
    finished_at: null,
    ...overrides,
  };
}

export function makeStep(overrides: Partial<Step> = {}): Step {
  return {
    id: 1,
    session_id: "loop-1",
    step_num: 1,
    sub_step: "",
    agent_id: "builder",
    role: "builder",
    input_text: "",
    output_json: "",
    decision: "APPROVED",
    output: "",
    duration_ms: 1000,
    started_at: "2026-12-12T08:00:00Z",
    finished_at: "2026-12-12T08:00:01Z",
    ...overrides,
  };
}
