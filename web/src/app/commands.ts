import { navigate } from "./router";
import { routes } from "./routes";

export interface Command {
  name: string;
  summary: string;
  run: () => void;
}

/**
 * Entries of the ⌘K prompt. The actions only open the screen that owns them;
 * the screens start the work.
 */
export const commands: Command[] = [
  { name: "spec", summary: "write or revise a spec", run: () => navigate("/specs") },
  { name: "loop", summary: "process the task queue", run: () => navigate("/running") },
  { name: "craft", summary: "build one spec end to end", run: () => navigate("/specs") },
  { name: "swarm", summary: "fan a spec out across agents", run: () => navigate("/specs") },
  ...routes.flatMap(({ nav }) =>
    nav ? [{ name: nav.label, summary: "go to screen", run: () => navigate(`/${nav.label}`) }] : [],
  ),
];
