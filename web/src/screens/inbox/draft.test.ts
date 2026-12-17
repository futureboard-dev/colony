import { describe, expect, it } from "vitest";
import { slugFor } from "./draft";

describe("slugFor", () => {
  it.each([
    ["Add rate limits to the public API, per route", [], "add-rate-limits-to-the-public"],
    ["  Fix: OAuth -- login!  ", [], "fix-oauth-login"],
    ["เพิ่มหน้าเข้าสู่ระบบ", [], "draft"],
    ["fix login", ["fix-login", "fix-login-2"], "fix-login-3"],
  ])("of %s", (text, taken, want) => {
    expect(slugFor(text, taken)).toBe(want);
  });

  it("stays within 40 characters, also when numbered", () => {
    const long = "a".repeat(39) + " bcd";
    const slug = slugFor(long, []);
    expect(slug).toBe("a".repeat(39));
    expect(slugFor("b".repeat(50), ["b".repeat(40)])).toBe(`${"b".repeat(38)}-2`);
  });
});
