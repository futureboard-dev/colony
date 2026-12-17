import { vi } from "vitest";

export interface Call {
  method: string;
  path: string;
  body?: unknown;
}

/** Each answer is a JSON body, a promise of one, or a Response for an error. */
export type Answers = Record<string, unknown>;

/**
 * Answers fetch from a table keyed by "METHOD /path" and records every request.
 * Requests missing from the table get a 404.
 */
export function stubApi(answers: Answers = {}): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (path: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    const call: Call = { method, path };
    if (typeof init.body === "string") call.body = JSON.parse(init.body);
    calls.push(call);
    const answer = answers[`${method} ${path}`];
    if (answer instanceof Response) return answer.clone();
    if (answer === undefined) return refuse(404, `no answer for ${method} ${path}`);
    return new Response(JSON.stringify(await answer));
  });
  return calls;
}

export function refuse(status: number, error: string): Response {
  return new Response(JSON.stringify({ error }), { status });
}
