import { useCallback, useEffect, useState } from "react";
import { api } from "../../app/api";
import { useEvents } from "../../app/events";
import { errorText } from "../inbox/errors";
import type { SpecSummary } from "./types";

export interface Loaded<T> {
  data: T | null;
  error: string | null;
  /** Fetches again; the old data stays until then. */
  reload: () => void;
}

/** Loads data when the component is shown. load must be stable. */
export function useLoad<T>(load: (signal: AbortSignal) => Promise<T>): Loaded<T> {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal).then(
      (next) => {
        if (controller.signal.aborted) return;
        setData(next);
        setError(null);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        setData(null);
        setError(errorText(err));
      },
    );
    return () => controller.abort();
  }, [load, version]);
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  return { data, error, reload };
}

export async function fetchSpecs(signal: AbortSignal): Promise<SpecSummary[]> {
  return (await api<{ specs: SpecSummary[] }>("/api/specs", { signal })).specs;
}

/** Calls handler whenever a job ends, since it may have changed a spec. */
export function useJobEnd(handler: () => void): void {
  const { subscribe } = useEvents();
  useEffect(
    () => subscribe("job", (event) => "exit_code" in (event as object) && handler()),
    [subscribe, handler],
  );
}

/** How many specs there are, for the nav. */
export function useSpecCount(): number | undefined {
  const { data, reload } = useLoad(fetchSpecs);
  useJobEnd(reload);
  return data?.length;
}

const PROVIDER_KEY = "colony.specs.provider";
export const PROVIDERS = ["deepseek", "anthropic"];

/** The model provider for spec-feature, remembered for this browser tab. */
export function useProvider(): [string, (provider: string) => void] {
  const [provider, setProvider] = useState(() => {
    const stored = sessionStorage.getItem(PROVIDER_KEY);
    return stored && PROVIDERS.includes(stored) ? stored : PROVIDERS[0]!;
  });
  return [
    provider,
    (next) => {
      sessionStorage.setItem(PROVIDER_KEY, next);
      setProvider(next);
    },
  ];
}
