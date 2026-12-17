/** Shown when the browser has no valid token cookie. */
export const UNAUTHORIZED_MESSAGE = "open the URL printed by colony serve";

/** A response with a non-2xx status. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export interface ApiOptions {
  method?: "GET" | "POST" | "PUT" | "DELETE";
  /** Sent as JSON. */
  body?: unknown;
  signal?: AbortSignal;
}

/**
 * Calls a colony endpoint and returns its JSON body, or undefined if the
 * response is empty. Throws ApiError on a non-2xx status.
 */
export async function api<T>(path: string, options: ApiOptions = {}): Promise<T> {
  const { method = "GET", body, signal } = options;
  const response = await fetch(path, {
    method,
    signal,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await response.text();
  if (!response.ok) {
    throw new ApiError(response.status, errorMessage(response.status, text));
  }
  return (text === "" ? undefined : JSON.parse(text)) as T;
}

/** Reads the server's {"error": "..."} body, which a proxy error lacks. */
function errorMessage(status: number, text: string): string {
  if (status === 401) return UNAUTHORIZED_MESSAGE;
  try {
    const { error } = JSON.parse(text) as { error?: unknown };
    if (typeof error === "string") return error;
  } catch {
    // Not JSON: fall through to the generic message.
  }
  return `request failed (${status})`;
}
