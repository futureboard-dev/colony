import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { matchPath, matchRoute, navigate, usePath } from "./router";
import { routes } from "./routes";

describe("matchPath", () => {
  it.each([
    ["/inbox", "/inbox", {}],
    ["/inbox", "/specs", null],
    ["/inbox", "/inbox/extra", null],
    ["/task/:id", "/task/T-039", { id: "T-039" }],
    ["/task/:id", "/task/a%2Fb", { id: "a/b" }],
    ["/task/:id", "/task/%", null],
    ["/task/:id", "/task", null],
    ["/running/:group?", "/running", {}],
    ["/running/:group?", "/running/auth", { group: "auth" }],
  ])("%s against %s", (pattern, path, want) => {
    expect(matchPath(pattern, path)).toEqual(want);
  });
});

describe("routes", () => {
  it.each([
    ["/inbox", "/inbox"],
    ["/specs", "/specs/:slug?"],
    ["/specs/auth", "/specs/:slug?"],
    ["/running/auth", "/running/:group?"],
    ["/history", "/history"],
    ["/task/T-039", "/task/:id"],
  ])("%s is handled by %s", (path, pattern) => {
    expect(matchRoute(routes, path)?.route.path).toBe(pattern);
  });

  it("does not match an unknown path", () => {
    expect(matchRoute(routes, "/config")).toBeNull();
  });

  it("links every nav item to its own route", () => {
    for (const route of routes.filter((r) => r.nav)) {
      expect(matchRoute(routes, `/${route.nav!.label}`)?.route).toBe(route);
    }
  });
});

it("usePath follows navigate", async () => {
  const { result } = renderHook(() => usePath());
  expect(result.current).toBe("");
  await act(async () => {
    navigate("/specs/auth");
    await new Promise((resolve) => window.addEventListener("hashchange", resolve, { once: true }));
  });
  expect(result.current).toBe("/specs/auth");
});
