import { useEffect, useRef, useState } from "react";
import { CommandPrompt } from "./CommandPrompt";
import type { Command } from "./commands";
import { useEvents } from "./events";
import { isTyping } from "./keys";
import { PanicStrip } from "./PanicStrip";
import { matchRoute, navigate, usePath, type Match, type Route } from "./router";
import { blockedTasks } from "./state";
import { StatusLine } from "./StatusLine";
import { TreeNav } from "./TreeNav";
import "./shell.css";

interface Props {
  /** The first route is the home screen, also used for unknown paths. */
  routes: Route[];
  commands: Command[];
}

/** Frame around every screen. */
export function Shell({ routes, commands }: Props) {
  const { state, error } = useEvents();
  const { screen, overlay } = useScreens(routes);
  const [promptOpen, setPromptOpen] = useState(false);
  const [jumpTo, setJumpTo] = useState<string | null>(null);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "k" || !(event.metaKey || event.ctrlKey) || isTyping(event)) return;
      event.preventDefault();
      setPromptOpen(true);
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  // The link goes to the inbox, so wait until that is the screen shown.
  const atHome = screen.route === routes[0];
  useEffect(() => {
    if (!jumpTo || !atHome) return;
    const card = document.getElementById(`task-${jumpTo}`);
    card?.scrollIntoView({ block: "center" });
    card?.focus({ preventScroll: true });
    setJumpTo(null);
  }, [jumpTo, atHome]);

  const close = () => navigate(screen.path);
  return (
    <>
      <StatusLine state={state} />
      <PanicStrip blocked={state ? blockedTasks(state) : []} onJump={setJumpTo} />
      <div className="shell-body">
        <TreeNav routes={routes} active={screen.route} state={state} />
        <main className="outlet">
          {error && <p role="status">{error}</p>}
          <screen.route.component params={screen.params} onClose={close} />
        </main>
      </div>
      {overlay && <overlay.route.component params={overlay.params} onClose={close} />}
      {promptOpen && (
        <CommandPrompt commands={commands} onClose={() => setPromptOpen(false)} />
      )}
    </>
  );
}

/** Resolves the URL to a screen and, for overlay routes, what lies over it. */
function useScreens(routes: Route[]): { screen: Match; overlay: Match | null } {
  const home = routes[0]!;
  const match = matchRoute(routes, usePath()) ?? { route: home, params: {}, path: home.path };
  const overlay = match.route.overlay ? match : null;
  const last = useRef<Match>({ route: home, params: {}, path: home.path });
  useEffect(() => {
    if (!overlay) last.current = match;
  });
  return { screen: overlay ? last.current : match, overlay };
}
