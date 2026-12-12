import { useRef, type KeyboardEvent } from "react";
import { isTyping } from "../../app/keys";
import { shortId } from "../../app/state";
import type { Task } from "../../app/types";
import { prLabel, taskHref, taskTitle } from "./tasks";

/** A finished task whose pull request waits for review. */
export function ReadyCard({ task }: { task: Task }) {
  const link = useRef<HTMLAnchorElement>(null);

  function onKeyDown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey || event.repeat) return;
    if (event.key !== "d" || isTyping(event.nativeEvent)) return;
    event.preventDefault();
    link.current?.click();
  }

  return (
    <article
      id={`task-${task.id}`}
      tabIndex={-1}
      className="ready-card"
      aria-label={`pr ready: ${taskTitle(task)}`}
      onKeyDown={onKeyDown}
    >
      <span className="ready">✓ pr ready</span>
      <a className="id" href={taskHref(task.id)}>
        {shortId(task.id)}
      </a>
      <span>{taskTitle(task)}</span>
      <span className="meta">{prLabel(task.pr_url)}</span>
      <a ref={link} className="review" href={task.pr_url} target="_blank" rel="noreferrer">
        d · review diff →
      </a>
    </article>
  );
}
