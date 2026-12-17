import { useEffect } from "react";
import { isTyping } from "../../app/keys";

/**
 * Runs an action when its key is pressed anywhere on the page, unless the user
 * is typing. The keys of a screen rest while the drawer or the ⌘K prompt is
 * open, those of an overlay only under the prompt.
 */
export function useShortcuts(
  actions: Record<string, (() => void) | undefined>,
  level: "screen" | "overlay",
): void {
  useEffect(() => {
    const above = level === "screen" ? '[role="dialog"]' : '[aria-modal="true"]';
    function onKeyDown(event: KeyboardEvent) {
      if (event.metaKey || event.ctrlKey || event.altKey || event.repeat) return;
      if (event.defaultPrevented || isTyping(event) || document.querySelector(above)) return;
      const action = actions[event.key];
      if (!action) return;
      event.preventDefault();
      action();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  });
}
