import { useEvents, type LogLine } from "../../app/events";
import { stripAnsi } from "./tasks";
import { parseLogLine } from "./logLine";

const SHOWN = 5;

/** The last lines of the loop's output, newest first. */
export function LogTail() {
  const { log, error } = useEvents();
  return (
    <section className="log-tail" aria-label="loop log">
      <div className="caption">
        <span>tail -f .colony/loop.log</span>
        {error ? (
          <span>offline</span>
        ) : (
          <span>
            <span className="live dot" aria-hidden="true">
              ●
            </span>{" "}
            live
          </span>
        )}
      </div>
      {newest(log).map(({ id, line }) => {
        const { time, tag, tone, message } = parseLogLine(line);
        return (
          <div key={id} className="line" title={message}>
            {time && <span className="time">{time} </span>}
            <span className={tone}>{tag.padEnd(6)}</span> {message}
          </div>
        );
      })}
      {log.length === 0 && <p className="empty">no output yet</p>}
    </section>
  );
}

function newest(log: LogLine[]): LogLine[] {
  const lines: LogLine[] = [];
  for (let i = log.length - 1; i >= 0 && lines.length < SHOWN; i--) {
    const line = log[i]!;
    if (stripAnsi(line.line).trim() !== "") lines.push(line);
  }
  return lines;
}
