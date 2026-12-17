import { describe, expect, it, vi } from "vitest";
import { api, ApiError, UNAUTHORIZED_MESSAGE } from "./api";

function respond(status: number, body: string) {
  const fetch = vi.fn(async (_path: string, _init: RequestInit) => new Response(body || null, { status }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

describe("api", () => {
  it("returns the decoded body", async () => {
    const fetch = respond(200, '{"sessions":[]}');
    await expect(api("/api/sessions")).resolves.toEqual({ sessions: [] });
    expect(fetch.mock.calls[0]).toMatchObject(["/api/sessions", { method: "GET", body: undefined }]);
  });

  it("sends the body as JSON", async () => {
    const fetch = respond(200, "{}");
    await api("/api/tasks/T-1/retry", { method: "POST", body: { hint: "use a helper" } });
    expect(fetch.mock.calls[0]![1]).toMatchObject({
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: '{"hint":"use a helper"}',
    });
  });

  it("returns undefined for an empty response", async () => {
    respond(204, "");
    await expect(api("/api/tasks/T-1", { method: "DELETE" })).resolves.toBeUndefined();
  });

  it.each([
    ["tells the user where to get access on 401", 401, '{"error":"missing token"}', UNAUTHORIZED_MESSAGE],
    ["passes on the server's error", 404, '{"error":"task not found"}', "task not found"],
    ["copes with an error that is not JSON", 502, "Bad Gateway", "request failed (502)"],
    ["copes with JSON without an error text", 500, "{}", "request failed (500)"],
  ])("%s", async (_name, status, body, message) => {
    respond(status, body);
    const err = await api("/api/state").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status, message });
  });
});
