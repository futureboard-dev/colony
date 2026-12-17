import type { ReactNode } from "react";

interface Props {
  level?: 1 | 2;
  /** The part in the foreground colour. */
  label: string;
  /** Dim text after the label. */
  children?: ReactNode;
}

/** Section heading: "── label (2) ──────". */
export function Divider({ level = 2, label, children }: Props) {
  const Heading = level === 1 ? "h1" : "h2";
  return (
    <Heading className="divider">
      <span aria-hidden="true">── </span>
      <span className="label">{label}</span>
      {children}
      <span aria-hidden="true"> {"─".repeat(level === 1 ? 26 : 10)}</span>
    </Heading>
  );
}
