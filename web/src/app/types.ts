// Response shapes of the colony server (pkg/server/api_read.go). Times are
// RFC 3339 strings.

export interface Task {
  id: string;
  description: string;
  state: string;
  spec_path: string;
  base_branch: string;
  gate_overrides: string[];
  lang: string;
  cycle_count: number;
  last_feedback: string;
  review_feedback: string;
  block_tool: string;
  block_hint: string;
  block_attempts: number;
  branch: string;
  pr_url: string;
  group_id: string;
  depends_on: string[];
  created_at: string;
  updated_at: string | null;
  deleted_at: string | null;
}

export interface Group {
  id: string;
  name: string;
  epic_branch: string;
  base_branch: string;
  lang: string;
  state: string;
  pr_url: string;
  created_at: string;
  updated_at: string | null;
}

export interface Session {
  id: string;
  type: string;
  mission_name: string;
  task_id: string;
  status: string;
  started_at: string;
  finished_at: string | null;
}

export interface Step {
  id: number;
  session_id: string;
  step_num: number;
  sub_step: string;
  agent_id: string;
  role: string;
  input_text: string;
  output_json: string;
  decision: string;
  output: string;
  duration_ms: number;
  started_at: string;
  finished_at: string | null;
}

/** Body of GET /api/state and of every "state" event. */
export interface State {
  loop: { label: "idle" | "running" | "crashed"; pid: number };
  counts: { agents: number; blocked: number; shipped_24h: number };
  tasks: Task[];
  /** Kept as history only: nothing works on them and they need no attention. */
  deleted_tasks: Task[];
  groups: Group[];
  /**
   * What the status line shows about the project. The server does not send it
   * yet; until it does, the status line leaves these items out.
   */
  project?: { path: string; branch: string; started_at: string };
}
