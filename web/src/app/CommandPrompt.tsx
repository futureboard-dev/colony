import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import type { Command } from "./commands";

interface Props {
  commands: Command[];
  onClose: () => void;
}

/** The ⌘K overlay: type to filter, ↑↓ to choose, ↵ to run, esc to close. */
export function CommandPrompt({ commands, onClose }: Props) {
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const id = useId();

  useEffect(() => {
    const previous = document.activeElement;
    input.current?.focus();
    return () => {
      if (previous instanceof HTMLElement) previous.focus();
    };
  }, []);

  const needle = query.trim().toLowerCase();
  const matches = commands.filter((c) => `${c.name} ${c.summary}`.includes(needle));

  function run(command: Command | undefined) {
    if (!command) return;
    onClose();
    command.run();
  }

  function onKeyDown(event: KeyboardEvent) {
    switch (event.key) {
      case "Escape":
        onClose();
        break;
      case "Enter":
        run(matches[selected]);
        break;
      case "ArrowDown":
        setSelected(Math.min(selected + 1, Math.max(0, matches.length - 1)));
        break;
      case "ArrowUp":
        setSelected(Math.max(selected - 1, 0));
        break;
      case "Tab":
        break; // the input is the only stop, so focus stays in the dialog
      default:
        return;
    }
    event.preventDefault();
  }

  return (
    <div className="palette-backdrop" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Commands"
        className="palette"
        onClick={(event) => event.stopPropagation()}
        onKeyDown={onKeyDown}
      >
        <div className="prompt">
          <span className="chevron" aria-hidden="true">
            ❯
          </span>
          <input
            ref={input}
            role="combobox"
            aria-label="Command"
            aria-expanded="true"
            aria-controls={`${id}-list`}
            aria-activedescendant={matches[selected] && `${id}-${selected}`}
            placeholder="spec, loop, craft, swarm…"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setSelected(0);
            }}
          />
          <span className="cur" aria-hidden="true">
            ▍
          </span>
          <span className="keycap">esc</span>
        </div>
        <div role="listbox" aria-label="Commands" id={`${id}-list`}>
          {matches.map((command, i) => (
            <button
              key={command.name}
              type="button"
              role="option"
              id={`${id}-${i}`}
              tabIndex={-1}
              aria-selected={i === selected}
              onClick={() => run(command)}
            >
              <span className="name">{command.name}</span>
              <span className="summary">{command.summary}</span>
            </button>
          ))}
        </div>
        {matches.length === 0 && <p className="empty">no matching command</p>}
      </div>
    </div>
  );
}
