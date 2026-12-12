import { AgentPane } from "../screens/agents/AgentPane";
import { History } from "../screens/history/History";
import { Inbox } from "../screens/inbox/Inbox";
import { Running } from "../screens/running/Running";
import { Specs } from "../screens/specs/Specs";
import { useSpecCount } from "../screens/specs/useSpecs";
import { TaskDrawer } from "../screens/task/TaskDrawer";
import type { Route } from "./router";
import { needsYou } from "./state";

/**
 * Every screen. The first entry is the home screen. A screen adds its own line.
 */
export const routes: Route[] = [
  { path: "/inbox", component: Inbox, nav: { label: "inbox", useCount: (s) => (s ? needsYou(s).length : undefined) } },
  { path: "/specs/:slug?", component: Specs, nav: { label: "specs", useCount: useSpecCount } },
  { path: "/running/:group?", component: Running, nav: { label: "running", useCount: (s) => s?.counts.agents } },
  { path: "/history", component: History, nav: { label: "history" } },
  { path: "/task/:id", component: TaskDrawer, overlay: true },
  { path: "/agent/:id", component: AgentPane, overlay: true },
];
