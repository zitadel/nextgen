"use client";

import type { ReactNode } from "react";
import { setStartMode, useStartMode } from "./start-mode";
import { SEGMENTS, segment } from "./window";

/**
 * A story's ask or the command your agent ran for it, one at a time, as the
 * Prompt / CLI switch over them chooses: one choice for the whole page, the
 * start window's tabs included (start-mode.ts). The ask shows first and
 * without script; both are in the page. The command shows whole, as it ran,
 * its words coloured and kept whole by CommandWords (command-line.tsx), so
 * it wraps between them, never inside a flag. No copy button, since a recorded
 * command carries that run's names and IDs.
 */
export function AskOrCommand({ ask, command }: { ask: ReactNode; command: ReactNode }) {
  const terminal = useStartMode() === "in_terminal";
  return (
    <div className="mt-4 flex min-w-0 flex-col gap-2">
      <fieldset className={`${SEGMENTS} w-fit`}>
        <legend className="sr-only">Show the ask or the command</legend>
        <button
          type="button"
          aria-pressed={!terminal}
          onClick={() => setStartMode("with_agent")}
          className={segment(!terminal)}
        >
          Prompt
        </button>
        <button
          type="button"
          aria-pressed={terminal}
          onClick={() => setStartMode("in_terminal")}
          className={segment(terminal)}
        >
          CLI
        </button>
      </fieldset>
      <p hidden={terminal}>{ask}</p>
      <p
        hidden={!terminal}
        className="pl-[2ch] -indent-[2ch] font-mono text-[0.8125rem] text-text-primary leading-6"
      >
        <span aria-hidden="true" className="select-none text-text-muted">
          ${" "}
        </span>
        {command}
      </p>
    </div>
  );
}
