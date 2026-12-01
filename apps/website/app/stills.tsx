import type { ReactNode } from "react";
import type { BrandChoice } from "./showcase/brand-tokens";
import { type Design, LoginPreview } from "./showcase/login-preview";
import type { Run } from "./showcase/runs";
import type { Screen } from "./showcase/types";

// The feature pages' still pictures: cards with no title bar, each drawn
// from a recording (showcase/). One ink: what a run added stands in the
// primary ink behind a plus, the rest is quiet. Nothing in them is to be
// operated.

/** A card: a window's surface with no title bar. */
export const CARD = "rounded-xl border border-window-border bg-window shadow-(--window-shadow)";
/** The files' and the terminal's type. */
export const CODE = "font-mono text-xs leading-5";

/**
 * A step of the login as a still: the login's own atoms, drawn from
 * `screen`, not to be typed in. `label` says what it shows, for a reader
 * who can't see it.
 */
export function LoginStill({
  screen,
  label,
  choice,
  design,
  className = "max-w-sm",
}: {
  screen: Screen;
  label: string;
  choice?: BrandChoice;
  design?: Design;
  className?: string;
}) {
  return (
    <div role="img" aria-label={label} className={`mx-auto w-full ${className}`}>
      <div inert>
        <LoginPreview screens={[screen]} choice={choice} design={design} bare />
      </div>
    </div>
  );
}

/** Recorded runs as a terminal still: each command at its prompt over what it printed. */
export function TerminalStill({
  runs,
  className = "",
}: {
  runs: readonly Run[];
  className?: string;
}) {
  return (
    <div className={`${CARD} ${CODE} flex flex-col gap-3 px-5 py-4 ${className}`}>
      {runs.map(({ command, output }) => (
        <div key={command}>
          <p className="text-text-primary [overflow-wrap:anywhere]">
            <span aria-hidden="true" className="select-none text-text-muted">
              ${" "}
            </span>
            {command}
          </p>
          {output.map((line) => (
            <p key={line} className="whitespace-pre-wrap text-text-muted [overflow-wrap:anywhere]">
              {line}
            </p>
          ))}
        </div>
      ))}
    </div>
  );
}

/** A line of a file still: as it is, or one a run added or took out. */
export type StillLine = { kind: "context" | "added" | "removed"; text: string };

/** A file as a still: its path over its lines, an added one in the primary ink behind a plus. */
export function FileStill({
  path,
  lines,
  className = "",
}: {
  path: string;
  lines: readonly StillLine[];
  className?: string;
}) {
  return (
    <div className={`${CARD} ${CODE} overflow-hidden ${className}`}>
      <p className="truncate border-window-border border-b px-5 py-3 text-text-muted">{path}</p>
      <div className="py-4">
        {lines.map((line, index) => {
          const indent = /^\s*/.exec(line.text)?.[0] ?? "";
          return (
            <div
              // biome-ignore lint/suspicious/noArrayIndexKey: the lines of a fixed recording, never reordered
              key={index}
              className={`grid grid-cols-[1ch_minmax(0,1fr)] gap-x-3 px-5 ${
                line.kind === "added" ? "text-text-primary" : "text-text-muted"
              }`}
            >
              <span aria-hidden="true" className="select-none">
                {line.kind === "added" ? "+" : line.kind === "removed" ? "-" : " "}
              </span>
              <span className="whitespace-pre-wrap break-words">
                {line.kind !== "context" && (
                  <span className="sr-only">{line.kind === "added" ? "Added: " : "Removed: "}</span>
                )}
                {indent}
                <span className={line.kind === "removed" ? "line-through" : ""}>
                  {line.text.slice(indent.length)}
                </span>
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

/** Rows of a name in code type beside what it holds or did, as a still. */
export function RowsStill({
  title,
  rows,
  className = "",
}: {
  title?: ReactNode;
  rows: readonly (readonly [term: ReactNode, text: ReactNode])[];
  className?: string;
}) {
  return (
    <div className={`${CARD} overflow-hidden ${className}`}>
      {title && (
        <p className="border-window-border border-b px-5 py-3 text-sm text-text-primary leading-6">
          {title}
        </p>
      )}
      <ol className="divide-y divide-window-border">
        {rows.map(([term, text], index) => (
          <li
            // biome-ignore lint/suspicious/noArrayIndexKey: the rows of a fixed recording, never reordered
            key={index}
            className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-0.5 px-5 py-3"
          >
            <span className="font-mono text-text-primary text-xs leading-6">{term}</span>
            <span className="text-sm text-text-secondary leading-6">{text}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}
