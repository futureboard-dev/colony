import { navigate } from "./router";
import { routes } from "./routes";

export interface Command {
  name: string;
  summary: string;
  /** The screen run opens, as the nav labels it. */
  opens: string;
  run: () => void;
}

/**
 * Entries of the ⌘K prompt. The actions only open the screen that owns them;
 * the screens start the work.
 */
export const commands: Command[] = [
  { name: "spec", summary: "write or revise a spec", opens: "specs", run: () => navigate("/specs") },
  { name: "loop", summary: "process the task queue", opens: "running", run: () => navigate("/running") },
  { name: "craft", summary: "build one spec end to end", opens: "specs", run: () => navigate("/specs") },
  { name: "swarm", summary: "fan a spec out across agents", opens: "specs", run: () => navigate("/specs") },
  ...routes.flatMap(({ nav }) =>
    nav
      ? [{ name: nav.label, summary: "go to screen", opens: nav.label, run: () => navigate(`/${nav.label}`) }]
      : [],
  ),
];
