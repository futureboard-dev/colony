import { useSyncExternalStore, type ComponentType } from "react";
import type { State } from "./types";

export type Params = Record<string, string | undefined>;

export interface ScreenProps {
  /** Values of the pattern's `:name` segments. */
  params: Params;
  /** Returns to the screen behind an overlay. */
  onClose: () => void;
}

export interface Route {
  /** Pattern such as "/running/:group?"; a trailing "?" makes it optional. */
  path: string;
  component: ComponentType<ScreenProps>;
  /** Rendered over the screen the user came from instead of replacing it. */
  overlay?: boolean;
  /** Present if the route is listed in the tree nav. */
  nav?: {
    /** Also the first segment of path, which the nav links to. */
    label: string;
    /** Number beside the label. A hook, so it may fetch; undefined hides it. */
    useCount?: (state: State | null) => number | undefined;
  };
}

export interface Match {
  route: Route;
  params: Params;
  /** The matched location, e.g. "/specs/auth". */
  path: string;
}

/** Matches path against one pattern; null if it does not fit. */
export function matchPath(pattern: string, path: string): Params | null {
  const want = pattern.split("/").filter(Boolean);
  const got = path.split("/").filter(Boolean);
  if (got.length > want.length) return null;
  const params: Params = {};
  for (const [i, segment] of want.entries()) {
    const value = got[i];
    if (!segment.startsWith(":")) {
      if (segment !== value) return null;
      continue;
    }
    const optional = segment.endsWith("?");
    if (value === undefined) {
      if (!optional) return null;
      continue;
    }
    try {
      params[segment.slice(1, optional ? -1 : undefined)] = decodeURIComponent(value);
    } catch {
      return null; // malformed % escape
    }
  }
  return params;
}

/** Finds the first route that fits path. */
export function matchRoute(routes: Route[], path: string): Match | null {
  for (const route of routes) {
    const params = matchPath(route.path, path);
    if (params) return { route, params, path };
  }
  return null;
}

/** Goes to an in-app path such as "/specs/auth". */
export function navigate(path: string): void {
  window.location.hash = path;
}

/** The current in-app path, taken from the URL hash. */
export function usePath(): string {
  return useSyncExternalStore(subscribeToHash, () => window.location.hash.slice(1));
}

function subscribeToHash(onChange: () => void): () => void {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}
