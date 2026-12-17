/** Attribute of the elements that hold a line's text, with its line in TASK.md. */
export const LINE_ATTRIBUTE = "data-file-line";

/** Selected text of the spec, as the notes endpoint wants it. */
export interface Quote {
  /** The line in TASK.md to annotate: the last one selected. */
  line: number;
  quote: string;
}

/**
 * Reads the part of the selection that is spec text. Line numbers, inline notes
 * and removed lines are left out, even if the selection runs across them.
 */
export function readSelection(editor: HTMLElement, selection: Selection | null): Quote | null {
  if (!selection || selection.rangeCount === 0 || selection.isCollapsed) return null;
  const range = selection.getRangeAt(0);
  let line = 0;
  const texts: string[] = [];
  for (const element of editor.querySelectorAll(`[${LINE_ATTRIBUTE}]`)) {
    if (!range.intersectsNode(element)) continue;
    const part = document.createRange();
    part.selectNodeContents(element);
    if (range.compareBoundaryPoints(Range.START_TO_START, part) > 0) {
      part.setStart(range.startContainer, range.startOffset);
    }
    if (range.compareBoundaryPoints(Range.END_TO_END, part) < 0) {
      part.setEnd(range.endContainer, range.endOffset);
    }
    const text = part.toString().replace(/\s+/g, " ").trim();
    if (!text) continue;
    texts.push(text);
    line = Number(element.getAttribute(LINE_ATTRIBUTE));
  }
  return texts.length > 0 ? { line, quote: texts.join(" ") } : null;
}
