import { navigate } from "../../app/router";

const agentPath = (taskId: string) => `/agent/${encodeURIComponent(taskId)}`;

/** Link to the pane of the agent working on a task. */
export function agentHref(taskId: string): string {
  return `#${agentPath(taskId)}`;
}

/** Opens that pane from code; an element the user clicks should link to agentHref. */
export function openAgent(taskId: string): void {
  navigate(agentPath(taskId));
}
