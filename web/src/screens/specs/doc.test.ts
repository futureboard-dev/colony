import { describe, expect, it } from "vitest";
import { buildDoc, isRevised, parseLines, resolvedNotes, revision, segments } from "./doc";
import { PREV, TASK } from "./testData";

describe("parseLines", () => {
  it("takes notes out and keeps both line numbers", () => {
    const lines = parseLines(TASK);
    expect(lines.map((l) => l.text)).not.toContainEqual(expect.stringContaining("<!--"));
    expect(lines[4]).toMatchObject({
      text: "- burst allowance TBD",
      line: 5,
      fileLine: 5,
      notes: [{ fileLine: 6, line: 5, quote: "burst allowance", comment: "burst = 2× limit" }],
    });
    expect(lines[5]).toMatchObject({ text: "## Gates", line: 6, fileLine: 7 });
  });

  it("puts several notes on the same line", () => {
    const [line] = parseLines('x y\n<!-- note: "x" — one -->\n<!-- note: "y" — two -->\n');
    expect(line!.notes.map((n) => [n.fileLine, n.comment])).toEqual([
      [2, "one"],
      [3, "two"],
    ]);
  });

  it("undoes the escaped comment end and accepts CRLF", () => {
    const lines = parseLines('a --> b\r\n<!-- note: "a --&gt; b" — use --&gt; -->\r\n');
    expect(lines).toHaveLength(1);
    expect(lines[0]!.notes[0]).toMatchObject({ quote: "a --> b", comment: "use -->" });
  });

  it("shows a note with no line before it, and other comments, as text", () => {
    const note = '<!-- note: "x" — y -->';
    expect(parseLines(`${note}\n<!-- todo -->`).map((l) => l.text)).toEqual([note, "<!-- todo -->"]);
  });
});

describe("buildDoc", () => {
  it("marks added and removed lines, ignoring notes", () => {
    const doc = buildDoc(TASK, PREV);
    const changed = doc.rows.filter((r) => r.change).map((r) => [r.change, r.text]);
    expect(changed).toEqual([
      ["removed", "- Global limit across all routes"],
      ["added", "- Limits configured per route"],
      ["added", "## Gates"],
      ["added", "- go test ./pkg/limit/..."],
    ]);
    expect(doc).toMatchObject({ added: 3, removed: 1 });
    expect(doc.rows.find((r) => r.change === "removed")!.source).toBeNull();
    expect(doc.rows.find((r) => r.text === "## Gates")!.source).toMatchObject({ fileLine: 7 });
  });

  it("has no marks without a previous revision", () => {
    expect(buildDoc(TASK, null)).toMatchObject({ added: 0, removed: 0 });
  });

  it("finds headings outside code blocks", () => {
    const { rows } = buildDoc("# a\n## b\n```\n# comment\n```\n### c\n#d", null);
    expect(rows.map((r) => r.heading)).toEqual(["h1", "h2", null, null, null, "h2", null]);
  });
});

describe("segments", () => {
  const note = (quote: string) => ({ fileLine: 2, line: 1, quote, comment: "c" });

  it("cuts out the quoted passage", () => {
    expect(segments("limit (a.b) now", [note("(a.b)")])).toEqual([
      { text: "limit ", noted: false },
      { text: "(a.b)", noted: true },
      { text: " now", noted: false },
    ]);
  });

  it("finds a quote whose white space was collapsed", () => {
    expect(segments("a  b c", [note("a b")])[0]).toEqual({ text: "a  b", noted: true });
  });

  it("merges overlapping quotes", () => {
    expect(segments("abcd", [note("abc"), note("bcd")])).toEqual([{ text: "abcd", noted: true }]);
  });

  it("marks the whole line if the quote is not on it", () => {
    expect(segments("  abc", [note("zzz")])).toEqual([
      { text: "  ", noted: false },
      { text: "abc", noted: true },
    ]);
  });
});

describe("revisions", () => {
  it("is the first one without a previous text, or if only notes changed", () => {
    expect(revision({ task: TASK, prev: null })).toBe("rev 01");
    const bare = TASK.replace(/<!--.*-->\n/, "");
    expect(isRevised({ task: TASK, prev: bare })).toBe(false);
    expect(resolvedNotes({ task: bare, prev: TASK })).toBe(0);
  });

  it("is a later one if the text changed, and counts the resolved notes", () => {
    expect(revision({ task: TASK, prev: PREV })).toBe("rev 02+");
    expect(resolvedNotes({ task: TASK, prev: PREV })).toBe(1);
  });

  it("has none without TASK.md", () => {
    expect(isRevised({ task: null, prev: PREV })).toBe(false);
  });
});
