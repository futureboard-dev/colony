import { describe, expect, it, vi } from "vitest";
import { fieldsFor, flagsLine, GROUP_FLAGS, LOOP_FLAGS, MODES, type Flag } from "./flags";

// The project has no Node types, so the one function used is declared here.
const fs = await vi.importActual<{ readFileSync: (path: string, encoding: "utf8") => string }>(
  "node:fs",
);

/** Reads a command's flags from the Go source; vitest runs in web/. */
function goFlags(command: string) {
  const source = fs.readFileSync("../pkg/control/commands.go", "utf8");
  const start = source.search(new RegExp(`Name: +"${command}",\\n`));
  const block = source.slice(start, source.indexOf("\n\t},", start));
  return [...block.matchAll(/\{Name: "([\w-]+)", Kind: Flag(Bool|String)(.*)\},/g)].map((m) => ({
    name: m[1]!,
    isSwitch: m[2] === "Bool",
    default: /Default: "([^"]*)"/.exec(m[3]!)?.[1],
    interactive: m[3]!.includes("Interactive: true"),
  }));
}

describe("the copy of the command specs", () => {
  it.each<[command: string, flags: Flag[], omitted: string[]]>([
    ["task add --group", GROUP_FLAGS, ["group"]],
    ["loop", LOOP_FLAGS, ["lang"]],
    ["craft", MODES.craft.flags, ["spec", "resume", "continue", "headless", "interactive"]],
    ["swarm", MODES.swarm.flags, ["spec"]],
  ])("matches pkg/control for %s", (command, flags, omitted) => {
    const plain = (f: { name: string; isSwitch?: boolean; default?: string }) => ({
      name: f.name,
      isSwitch: f.isSwitch ?? false,
      default: f.default,
    });
    const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name);
    const wanted = goFlags(command).filter((f) => !omitted.includes(f.name));
    expect(wanted.length).toBeGreaterThan(0);
    expect(flags.map(plain).sort(byName)).toEqual(wanted.map(plain).sort(byName));
    expect(wanted.filter((f) => f.interactive)).toEqual([]);
  });
});

describe("fieldsFor", () => {
  it("keeps the command's own flags that differ from the default", () => {
    const values = { lang: " go ", parallel: "1", review: "true", idle: "", mode: "full" };
    expect(fieldsFor(MODES.queue.flags, values)).toEqual({ lang: "go", review: "true" });
  });
});

describe("flagsLine", () => {
  it("writes switches without a value", () => {
    const values = { lang: "go", parallel: "2", review: "true" };
    expect(flagsLine(MODES.queue.flags, values)).toBe("--lang go --parallel 2 --review");
    expect(flagsLine(MODES.queue.flags, {})).toBe("");
  });
});
