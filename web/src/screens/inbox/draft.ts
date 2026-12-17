import { api } from "../../app/api";

/** Longest name spec-feature keeps unchanged. */
const MAX_SLUG = 40;
const MAX_WORDS = 6;

/** Names a spec after the first words of its description. */
export function slugFor(text: string, taken: string[]): string {
  const words = text.toLowerCase().match(/[a-z0-9]+/g) ?? [];
  // Text in another script leaves no words to use.
  const base = cut(words.slice(0, MAX_WORDS).join("-"), MAX_SLUG) || "draft";
  let slug = base;
  for (let n = 2; taken.includes(slug); n++) {
    slug = `${cut(base, MAX_SLUG - `-${n}`.length)}-${n}`;
  }
  return slug;
}

function cut(slug: string, length: number): string {
  return slug.slice(0, length).replace(/-+$/, "");
}

/** Starts drafting a spec from text and returns its slug. */
export async function startDraft(text: string): Promise<string> {
  const { specs } = await api<{ specs: { slug: string }[] }>("/api/specs");
  const slug = slugFor(
    text,
    specs.map((s) => s.slug),
  );
  const files = [{ name: "requirements.md", content: text }];
  await api("/api/jobs", { method: "POST", body: { cmd: "spec-feature", args: [slug], files } });
  return slug;
}
