import { Fragment, type ReactNode } from "react";
import type { Placement } from "./analytics";
import { Json } from "./code";
import { CommandLine, CommandWords, OutputLine } from "./command-line";
import { appPath } from "./commands";
import { Unbroken } from "./sections";
import type { Run } from "./showcase/runs";
import { TypedAsk } from "./typed-ask";
import { WINDOW_INSET, Window } from "./window";

// What the front page and the feature pages (feature-story.tsx) show: an ask
// at your agent's prompt, recorded runs, a file and steps to copy in
// windows. All in the page's neutral inks: a brand color never marks who
// acted or what is current (AGENTS.md).

/** An ask at your agent's prompt: the stories' and the feature pages' more asks. */
export function Ask({ ask }: { ask: string }) {
  return (
    <span className="flex gap-3 font-mono text-[0.8125rem] text-text-primary leading-6">
      <span aria-hidden="true" className="w-[1ch] shrink-0 select-none text-text-accent">
        &gt;
      </span>
      <span>
        <span className="sr-only">You: </span>
        <Unbroken text={ask} />
      </span>
    </span>
  );
}

/**
 * What your agent ran (showcase/runs.ts) on the window's sunken ground: each
 * command at its prompt with the lines it printed, all wrapping inside it, a
 * size smaller on a phone so a recorded ID still fits a line at 320px.
 */
export function Runs({ runs }: { runs: readonly Run[] }) {
  return (
    <div className="flex flex-col gap-2 rounded-lg bg-window-sunken px-3 py-2.5 font-mono text-[0.6875rem] leading-5 sm:text-xs">
      {runs.map(({ command, output }) => (
        <div key={command}>
          <p className="pl-[2ch] -indent-[2ch] text-text-primary">
            <span aria-hidden="true" className="select-none text-text-muted">
              ${" "}
            </span>
            <CommandWords command={command} slashes />
          </p>
          {output.map((line) => (
            <p key={line} className="text-text-muted">
              <OutputLine text={line} />
            </p>
          ))}
        </div>
      ))}
    </div>
  );
}

/**
 * A fold under a quiet summary, closed and in the HTML without script: for
 * what backs a picture and need not sit beside it.
 */
export function Fold({
  label,
  className = "",
  children,
}: {
  label: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <details className={`group ${className}`}>
      <summary className="flex w-fit cursor-pointer list-none items-center gap-1.5 text-sm text-text-secondary leading-6 transition-colors hover:text-text-primary [&::-webkit-details-marker]:hidden">
        <svg
          aria-hidden="true"
          viewBox="0 0 16 16"
          fill="none"
          className="size-3.5 transition-transform group-open:rotate-90 motion-reduce:transition-none"
        >
          <path
            d="M6 4l4 4-4 4"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
        {label}
      </summary>
      <div className="mt-3">{children}</div>
    </details>
  );
}

/**
 * The runs in a fold: for a page that shows what a run changed and keeps
 * what it printed one click away.
 */
export function RunsFold({
  runs,
  label = "What your agent ran",
  className = "",
}: {
  runs: readonly Run[];
  label?: string;
  className?: string;
}) {
  return (
    <Fold label={label} className={className}>
      <Runs runs={runs} />
    </Fold>
  );
}

// A table's rule, box-drawing characters alone. The site's mono face has
// none of them, and the browser's fallback draws each an em wide, so the rule
// came out half as wide again as the rows; the system's mono face draws them
// a column each, as the terminal did.
const RULE = /^[\s─━┄┈═]+$/;

/**
 * A recorded command (showcase/runs.ts) in a terminal window titled with the
 * app's folder: the command at its prompt with its copy button, and what it
 * printed as it printed it, a size smaller below 1280px so the deployment
 * history fits a laptop's half column, and scrolling sideways only where a
 * table is still wider than the window. `placement` is where it sits
 * (analytics.ts).
 */
export function RunWindow({ run, placement }: { run: Run; placement: Placement }) {
  return (
    <Window title={appPath} className="min-w-0">
      <div className={`py-4 font-mono text-xs leading-6 ${WINDOW_INSET}`}>
        <CommandLine command={run.command} placement={placement} pinned />
        <pre className="mt-2 overflow-x-auto text-[0.625rem] text-text-secondary leading-5 xl:text-[0.6875rem]">
          {run.output.map((line, index) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of a fixed recording, never reordered
            <Fragment key={index}>
              {index > 0 && "\n"}
              {RULE.test(line) ? (
                <span className="font-[ui-monospace,monospace]">{line}</span>
              ) : (
                line
              )}
            </Fragment>
          ))}
        </pre>
      </div>
    </Window>
  );
}

export type Row = { term: string; text: string };

/**
 * Rows of a name in code type beside what it did or means: who acted and
 * what happened, or a field and what it holds.
 */
export function RowList({ title, rows }: { title: string; rows: readonly Row[] }) {
  return (
    <Window title={title}>
      <ol className="divide-y divide-window-border">
        {rows.map(({ term, text }) => (
          <li
            key={`${term} ${text}`}
            className={`grid gap-x-4 gap-y-0.5 py-3.5 sm:grid-cols-[12rem_minmax(0,1fr)] ${WINDOW_INSET}`}
          >
            <span className="font-mono text-text-primary text-xs leading-6">{term}</span>
            <span className="text-sm text-text-secondary leading-6">{text}</span>
          </li>
        ))}
      </ol>
    </Window>
  );
}

/**
 * A file or a JSON document as it stands, in a window titled with where it
 * comes from, in the docs' syntax colours (code.tsx).
 */
export function CodeFile({ title, code }: { title: string; code: string }) {
  return (
    <Window title={title}>
      <pre
        className={`overflow-x-auto py-5 font-mono text-(--zl-shiki-foreground) text-xs leading-5 md:text-[0.8125rem] md:leading-6 ${WINDOW_INSET}`}
      >
        <code>
          <Json code={code} />
        </code>
      </pre>
    </Window>
  );
}

/**
 * A step: what it does, and its command, or with `ask` what to ask your
 * agent; with `asks`, the ask types through them (typed-ask.tsx).
 */
export type Step = { label: string; command: string; ask?: boolean; asks?: readonly string[] };

/**
 * Numbered steps, each with what it does and its line with a copy button
 * that always shows (the start window's). `placement` is where they sit
 * (analytics.ts).
 */
export function StepList({ steps, placement }: { steps: readonly Step[]; placement: Placement }) {
  return (
    <ol className={`flex flex-col gap-5 py-5 md:py-6 ${WINDOW_INSET}`}>
      {steps.map(({ label, command, ask, asks }, index) => (
        <li key={command} className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 gap-y-1">
          <span
            aria-hidden="true"
            className="flex size-6 items-center justify-center rounded-full border border-window-border font-mono text-[0.6875rem] text-text-secondary"
          >
            {index + 1}
          </span>
          <p className="self-center text-sm text-text-primary leading-6">{label}</p>
          <div className="col-start-2 font-mono text-xs leading-6 md:text-[0.8125rem]">
            {asks ? (
              <TypedAsk asks={asks} placement={placement} />
            ) : (
              <CommandLine command={command} placement={placement} pinned ask={ask} />
            )}
          </div>
        </li>
      ))}
    </ol>
  );
}
