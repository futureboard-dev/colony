import { describe, expect, it } from "vitest";
import { addUploads, readUpload, requirementFiles, safeName } from "./uploads";

describe("readUpload", () => {
  it("reads a text file", async () => {
    const upload = await readUpload(new File(["héllo"], "a, b.md"));
    expect(upload).toEqual({ name: "a- b.md", content: "héllo" });
  });

  it.each([
    ["invalid UTF-8", new Uint8Array([0xff, 0xfe, 0x41])],
    ["NUL bytes", new Uint8Array([0x41, 0, 0x42])],
  ])("rejects %s", async (_, bytes) => {
    await expect(readUpload(new File([bytes], "a.pdf"))).rejects.toThrow("a.pdf is not a text file");
  });
});

it("makes names the server accepts", () => {
  expect(safeName('..a/b\\c,"d".md ')).toBe("a-b-c--d-.md");
  expect(safeName("...")).toBe("file");
});

it("replaces a file of the same name", () => {
  const old = [{ name: "a", content: "1" }];
  expect(addUploads(old, [{ name: "a", content: "2" }])).toEqual([{ name: "a", content: "2" }]);
});

describe("requirementFiles", () => {
  const upload = { name: "requirements.md", content: "file" };

  it("sends only the files without typed text", () => {
    expect(requirementFiles("  ", [upload])).toEqual([upload]);
  });

  it("puts the typed text first, under a free name", () => {
    expect(requirementFiles("typed", [upload])).toEqual([
      { name: "typed-requirements.md", content: "typed" },
      upload,
    ]);
  });
});
