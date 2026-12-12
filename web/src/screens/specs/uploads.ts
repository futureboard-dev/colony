export interface Upload {
  name: string;
  content: string;
}

/** Reads a requirement file. Throws if it is not plain text. */
export async function readUpload(file: File): Promise<Upload> {
  let content: string;
  try {
    content = new TextDecoder("utf-8", { fatal: true }).decode(await readBytes(file));
  } catch {
    throw new Error(`${file.name} is not a text file`);
  }
  if (content.includes("\0")) throw new Error(`${file.name} is not a text file`);
  return { name: safeName(file.name), content };
}

function readBytes(file: File): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as ArrayBuffer);
    reader.onerror = () => reject(reader.error);
    reader.readAsArrayBuffer(file);
  });
}

/** Replaces what the server rejects in an uploaded file's name. */
export function safeName(name: string): string {
  return (
    name
      .replace(/[\u0000-\u001f\u007f-\u009f/\\,"]/g, "-")
      .trim()
      .replace(/^\.+/, "")
      .trim() || "file"
  );
}

/** Adds files; one with a name that is already there replaces the old one. */
export function addUploads(old: Upload[], added: Upload[]): Upload[] {
  return [...new Map([...old, ...added].map((u) => [u.name, u])).values()];
}

/** The files to send for typed requirements plus uploads, the typed text first. */
export function requirementFiles(text: string, uploads: Upload[]): Upload[] {
  if (!text.trim()) return uploads;
  let name = "requirements.md";
  while (uploads.some((u) => u.name === name)) name = `typed-${name}`;
  return [{ name, content: text }, ...uploads];
}
