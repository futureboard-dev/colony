import { blockedTasks, readyTasks } from "../../app/state";
import type { State } from "../../app/types";
import { BlockedCard } from "./BlockedCard";
import { Divider } from "./Divider";
import { ReadyCard } from "./ReadyCard";
import { useSkipped } from "./skipped";
import { newestFirst } from "./tasks";

/** Everything waiting for the user: blocked tasks, then pull requests. */
export function NeedsYou({ state }: { state: State }) {
  const { isSkipped, skip } = useSkipped();
  const blocked = blockedTasks(state).filter((task) => !isSkipped(task));
  const ready = newestFirst(readyTasks(state));
  const count = blocked.length + ready.length;
  return (
    <section className="needs-you" aria-label="needs you">
      <Divider level={1} label="needs you">
        {` (${count})`}
      </Divider>
      {blocked.map((task) => (
        <BlockedCard key={task.id} task={task} onSkip={() => skip(task)} />
      ))}
      {ready.map((task) => (
        <ReadyCard key={task.id} task={task} />
      ))}
      {count === 0 && <p className="empty">nothing needs you</p>}
    </section>
  );
}
