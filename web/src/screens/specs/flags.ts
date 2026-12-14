export type Mode = "queue" | "craft" | "swarm";

export interface Flag {
  name: string;
  help: string;
  /** An on/off flag; its value is "true" or empty. */
  isSwitch?: boolean;
  /** What the CLI uses if the flag is not given. */
  default?: string;
  choices?: string[];
}

/** Values by flag name, shared by the modes that have the flag. */
export type Values = Record<string, string>;

const lang: Flag = {
  name: "lang",
  help: "language of the gates",
  choices: ["typescript", "python", "go", "none"],
};
const noFormat: Flag = { name: "no-format", help: "skip the format gate", isSwitch: true };
const noPr: Flag = { name: "no-pr", help: "skip push and PR creation", isSwitch: true };

/** Flags of `colony task add --group`. */
export const GROUP_FLAGS: Flag[] = [
  lang,
  { name: "base", help: "branch the epic branch starts from" },
];

/** Flags of `colony loop`. Its --lang is left out: queued parts record theirs. */
export const LOOP_FLAGS: Flag[] = [
  { name: "parallel", help: "parts built at once", default: "1" },
  { name: "review", help: "LLM review gate before done", isSwitch: true },
  { name: "max-cycles", help: "inner fix loop cap", default: "3" },
  { name: "max-passes", help: "0 = unlimited", default: "0" },
  { name: "idle", help: "idle passes before stop", default: "10" },
  { name: "model", help: "override builder/fixer model" },
  { name: "escalate-to", help: "escalation model" },
  { name: "retry-blocked", help: "re-queue blocked tasks", isSwitch: true },
  { name: "once", help: "single pass then exit", isSwitch: true },
  { name: "watch", help: "long-lived daemon", isSwitch: true },
];

/**
 * The launch modes with the flags a user can set: a copy of the command specs
 * in pkg/control/commands.go, checked by flags.test.ts. Left out are the
 * interactive flags, and those the launch sets itself or that resume an
 * existing worktree.
 */
export const MODES: Record<Mode, { label: string; summary: string; flags: Flag[] }> = {
  queue: {
    label: "queue + loop",
    summary: "parts in dep order, or the whole spec",
    flags: [...GROUP_FLAGS, ...LOOP_FLAGS],
  },
  craft: {
    label: "craft",
    summary: "one agent, one worktree",
    flags: [
      lang,
      { name: "base", help: "must not be main/master" },
      {
        name: "provider",
        help: "model provider",
        default: "deepseek",
        choices: ["deepseek", "anthropic"],
      },
      { name: "model", help: "override config model" },
      noFormat,
      noPr,
    ],
  },
  swarm: {
    label: "swarm",
    summary: "many agents, deep review",
    flags: [
      lang,
      {
        name: "mode",
        help: "how much of the pipeline runs",
        default: "standard",
        choices: ["quick", "standard", "full"],
      },
      {
        name: "review-depth",
        help: "reviewers per subtask",
        default: "deep",
        choices: ["fast", "deep"],
      },
      noFormat,
      noPr,
    ],
  },
};

/** The fields to send for a command: its flags that differ from the default. */
export function fieldsFor(flags: Flag[], values: Values): Values {
  const fields: Values = {};
  for (const flag of flags) {
    const value = values[flag.name]?.trim();
    if (value && value !== flag.default) fields[flag.name] = value;
  }
  return fields;
}

/** The flags as they would be typed. */
export function flagsLine(flags: Flag[], values: Values): string {
  const fields = fieldsFor(flags, values);
  return flags
    .filter((f) => f.name in fields)
    .map((f) => (f.isSwitch ? `--${f.name}` : `--${f.name} ${fields[f.name]}`))
    .join(" ");
}
