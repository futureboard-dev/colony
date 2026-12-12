import { stripAnsi } from "../inbox/tasks";
import type { Job } from "./useJob";

/** How many of a job's last lines are shown. */
const TAIL = 8;

/** A job's output without colours, blank lines and the CLI's usage text. */
function readable(job: Job): string[] {
  const lines = job.lines.map((l) => stripAnsi(l).trimEnd()).filter(Boolean);
  // The CLI prints its usage after an error, which would push that out of view.
  const usage = lines.indexOf("Usage:");
  return usage < 0 ? lines : lines.slice(0, usage);
}

/** A job's command and how it ended, with its latest output unless that went well. */
export function JobProgress({ job }: { job: Job }) {
  const lines = readable(job);
  const failed = !job.running && job.exit_code !== 0;
  const tone = job.running ? "accent" : failed ? "alarm" : "ok";
  return (
    <div className="job">
      <p role="status">
        <span className={job.running ? "accent dot" : tone} aria-hidden="true">
          {job.running ? "●" : failed ? "✗" : "✓"}
        </span>{" "}
        {job.running ? "running" : failed ? `failed: ${job.error}` : "finished"}{" "}
        <span className="command">colony {job.argv.join(" ")}</span>
      </p>
      {(job.running || failed) && lines.length > 0 && <pre>{lines.slice(-TAIL).join("\n")}</pre>}
    </div>
  );
}
