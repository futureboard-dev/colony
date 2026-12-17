import { stripAnsi } from "./tasks";

export type LogTone = "alarm" | "ok" | "accent" | "review" | "dim";

export interface ParsedLine {
  /** HH:MM:SS, or empty: only the daemon's own lines carry a time. */
  time: string;
  /** At most 6 characters. */
  tag: string;
  tone: LogTone;
  message: string;
}

const LABEL = /^\[([^\]]+)\] /;
const FAILED = /✗|\b(failed|rejected|error|blocked)\b/i;

/** Splits a line of loop output into the columns of the log tail. */
export function parseLogLine(raw: string): ParsedLine {
  const text = stripAnsi(raw).trim();
  const slog = /^time=\S*T(\d\d:\d\d:\d\d)\S* level=(\w+) msg=(.*)$/.exec(text);
  if (slog) {
    const [, time = "", level = "", message = ""] = slog;
    return { time, tag: "loop", tone: level === "ERROR" ? "alarm" : "accent", message };
  }
  const label = LABEL.exec(text)?.[1];
  const body = text.replace(LABEL, "");
  const message = body.replace(/^loop: /, "");
  return { time: "", ...classify(body), message: label ? `${label} ${message}` : message };
}

function classify(body: string): { tag: string; tone: LogTone } {
  if (/\bescalat/i.test(body)) return { tag: "escal", tone: "review" };
  if (/\/pull\/\d+/.test(body)) return { tag: "pr", tone: "ok" };
  if (/\bgates?\b/i.test(body)) return { tag: "gate", tone: FAILED.test(body) ? "alarm" : "ok" };
  if (/^(loop|idle): |^[✓✗] loop /.test(body)) return { tag: "loop", tone: "accent" };
  return { tag: "build", tone: "dim" };
}
