import { useEffect, useRef } from "react";
import { formatUptime } from "./state";

/** Time since a task halted, redrawn every frame so the milliseconds race. */
export function HaltTimer({ since }: { since: string }) {
  const digits = useRef<HTMLSpanElement>(null);

  // Writes to the DOM directly: a React render per frame would be wasted work.
  useEffect(() => {
    const start = Date.parse(since);
    const draw = (format: (ms: number) => string) => {
      digits.current!.textContent = format(Date.now() - start);
    };
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      draw(formatUptime);
      const timer = setInterval(() => draw(formatUptime), 1000);
      return () => clearInterval(timer);
    }
    let frame = 0;
    const tick = () => {
      draw(formatPrecise);
      frame = requestAnimationFrame(tick);
    };
    tick();
    return () => cancelAnimationFrame(frame);
  }, [since]);

  // Hidden from screen readers: the alert around it would be read out nonstop.
  return (
    <span className="halt-timer" aria-hidden="true">
      <span className="caption">TIME SINCE HALT</span>
      <span className="digits" ref={digits} />
    </span>
  );
}

/** Formats a duration as HH:MM:SS.mmm. */
export function formatPrecise(ms: number): string {
  const elapsed = Math.max(0, ms);
  return `${formatUptime(elapsed)}.${String(elapsed % 1000).padStart(3, "0")}`;
}
