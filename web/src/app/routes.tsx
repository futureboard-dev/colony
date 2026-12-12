import { Inbox } from "../screens/inbox/Inbox";
import { Specs } from "../screens/specs/Specs";
import { useSpecCount } from "../screens/specs/useSpecs";
import type { Route, ScreenProps } from "./router";
import { needsYou } from "./state";

/** Stands in for a screen that has not been built yet. */
function Stub(_: ScreenProps) {
  return <p className="stub">not built yet</p>;
}

/**
 * Every screen. The first entry is the home screen. A screen replaces Stub in
 * its own line, or adds a line.
 */
export const routes: Route[] = [
  { path: "/inbox", component: Inbox, nav: { label: "inbox", useCount: (s) => (s ? needsYou(s).length : undefined) } },
  { path: "/specs/:slug?", component: Specs, nav: { label: "specs", useCount: useSpecCount } },
  { path: "/running/:group?", component: Stub, nav: { label: "running", useCount: (s) => s?.counts.agents } },
  { path: "/history", component: Stub, nav: { label: "history" } },
  { path: "/task/:id", component: Stub, overlay: true },
];
