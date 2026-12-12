import { useEffect } from "react";
import { useLoad, type Loaded } from "../specs/useSpecs";

/** Sessions, steps and runs send no event of their own, so they are polled. */
export const POLL_MS = 5_000;

/** Loads data, and again every few seconds while live. load must be stable. */
export function usePolled<T>(load: (signal: AbortSignal) => Promise<T>, live = true): Loaded<T> {
  const loaded = useLoad(load);
  const { reload } = loaded;
  useEffect(() => {
    if (!live) return;
    const timer = setInterval(reload, POLL_MS);
    return () => clearInterval(timer);
  }, [live, reload]);
  return loaded;
}
