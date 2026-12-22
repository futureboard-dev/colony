import { useEvents, type LogLine } from "../../app/events";
import { stripAnsi } from "./tasks";
import { parseLogLine } from "./logLine";

/** The kept lines of the loop's output, newest last, in a box that follows them. */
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
      <div className="lines">
        <div>
          {printed(log).map(({ id, line }) => {
            const { time, tag, tone, message } = parseLogLine(line);
            return (
              <div key={id} className="line" title={message}>
                {time && <span className="time">{time} </span>}
                <span className={tone}>{tag.padEnd(6)}</span> {message}
              </div>
            );
          })}
          {log.length === 0 && <p className="empty">no output yet</p>}
        </div>
      </div>
    </section>
  );
}

function printed(log: LogLine[]): LogLine[] {
  return log.filter(({ line }) => stripAnsi(line).trim() !== "");
}
