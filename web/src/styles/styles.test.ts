import { afterEach, describe, expect, it } from "vitest";
import baseCss from "./base.css?raw";

const sources = import.meta.glob<string>("../**/*.{ts,tsx,css}", {
  query: "?raw",
  import: "default",
  eager: true,
});
const HEX_COLOUR = /#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})\b/gi;

describe("colours", () => {
  it("finds hex colours in tokens.css, so the check below is not vacuous", () => {
    expect(sources["./tokens.css"]?.match(HEX_COLOUR)?.length).toBeGreaterThan(20);
    expect(sources["../app/shell.css"]).toContain("var(--accent)");
  });

  it("has no hex colour outside tokens.css", () => {
    const found = Object.entries(sources)
      .filter(([path]) => path !== "./tokens.css")
      .flatMap(([path, text]) => (text.match(HEX_COLOUR) ?? []).map((c) => `${path}: ${c}`));
    expect(found).toEqual([]);
  });

  it("uses only variables that tokens.css defines", () => {
    const defined = new Set(sources["./tokens.css"]?.match(/--[\w-]+(?=:)/g));
    const used = Object.values(sources).flatMap((text) =>
      [...text.matchAll(/var\((--[\w-]+)\)/g)].map((m) => m[1]!),
    );
    expect(used.filter((name) => !defined.has(name))).toEqual([]);
  });
});

describe("motion", () => {
  afterEach(() => document.head.replaceChildren());

  function rules(): CSSRule[] {
    const style = document.createElement("style");
    style.textContent = baseCss;
    document.head.append(style);
    return [...style.sheet!.cssRules];
  }

  it("defines the animations and their classes", () => {
    const names = rules()
      .filter((r) => r instanceof CSSKeyframesRule)
      .map((r) => r.name);
    expect(names).toEqual(["panic", "strobe", "dot", "cur"]);
    for (const name of ["panic", "dot", "cur"]) {
      expect(baseCss).toMatch(new RegExp(`\\.${name} \\{[^}]*animation: ${name} `));
    }
  });

  it("blinks at most three times a second", () => {
    const cycle = sources["./tokens.css"]!.match(/--panic-cycle: ([\d.]+)s/)![1];
    expect(1 / Number(cycle)).toBeLessThanOrEqual(3);
    const blinks = Object.values(sources).flatMap(
      (text) => text.match(/animation: (?:panic|strobe) .*/g) ?? [],
    );
    expect(blinks).toHaveLength(4);
    for (const blink of blinks) expect(blink).toContain("var(--panic-cycle)");
  });

  it("stops every animation when the user asks for reduced motion", () => {
    const media = rules().filter((r) => r instanceof CSSMediaRule);
    expect(media).toHaveLength(1);
    expect(media[0]!.media.mediaText).toBe("(prefers-reduced-motion: reduce)");
    const rule = media[0]!.cssRules[0] as CSSStyleRule;
    expect(rule.selectorText.split(/,\s*/)).toEqual(["*", "::before", "::after"]);
    expect(rule.cssText).toMatch(/animation: none !important/);
  });
});
