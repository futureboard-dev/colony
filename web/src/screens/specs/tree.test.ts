import { describe, expect, it } from "vitest";
import { makePart, PARTS } from "./testData";
import { buildTree } from "./tree";

const draw = (parts: Parameters<typeof buildTree>[0]) =>
  buildTree(parts).rows.map((r) => `${r.prefix}${r.num} ${r.name}`);

describe("buildTree", () => {
  it("draws a chain with its dependencies and critical path", () => {
    const tree = buildTree(PARTS);
    expect(draw(PARTS)).toEqual([
      "01 config-schema",
      " └──▶ 02 token-bucket",
      "      └──▶ 03 route-middleware",
      "           └──▶ 04 tests",
    ]);
    expect(tree.rows.map((r) => r.deps)).toEqual(["no deps", "← 01", "← 01, 02", "← 03"]);
    expect(tree.critical).toEqual(["01", "02", "03", "04"]);
    expect(tree.width).toBe(1);
    expect(tree.problems).toEqual([]);
  });

  it("aligns the dependency column", () => {
    const ends = buildTree(PARTS).rows.map(
      (r) => r.prefix.length + r.num.length + r.name.length + r.pad.length,
    );
    expect(new Set(ends).size).toBe(1);
  });

  it("draws branches and takes the longest chain as critical path", () => {
    const parts = [
      makePart("01-a"),
      makePart("02-b", ["01-a"]),
      makePart("03-c", ["02-b"]),
      makePart("04-d", ["01-a"]),
      makePart("05-e"),
    ];
    expect(draw(parts)).toEqual([
      "01 a",
      " ├──▶ 02 b",
      " │    └──▶ 03 c",
      " └──▶ 04 d",
      "05 e",
    ]);
    expect(buildTree(parts)).toMatchObject({ critical: ["01", "02", "03"], width: 2 });
  });

  it("reports unknown dependencies and unreadable parts", () => {
    const tree = buildTree([makePart("01-a", ["09-z"]), makePart("02-b", [], "missing front matter")]);
    expect(tree.rows).toHaveLength(1);
    expect(tree.problems).toEqual([
      "02-b: missing front matter",
      "01-a: depends on 09-z, which does not exist",
    ]);
  });

  it("reports a cycle instead of looping", () => {
    const tree = buildTree([makePart("01-a", ["02-b"]), makePart("02-b", ["01-a"])]);
    expect(tree).toMatchObject({ rows: [], critical: [], width: 0 });
    expect(tree.problems).toEqual(["dependency cycle: 01-a, 02-b"]);
  });

  it("is empty without parts", () => {
    expect(buildTree([])).toEqual({ rows: [], critical: [], width: 0, problems: [] });
  });
});
