"use client";

import { useLayoutEffect, useEffect, useRef, useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { type FileDiff, FLOW_DIFF, SCHEMA_DIFF } from "./showcase/company-diff";
import { LoginPreview } from "./showcase/login-preview";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { companyRuns } from "./showcase/runs";
import { registrationWithRequiredCompany } from "./showcase/sessions";
import { WINDOW_INSET, Window } from "./window";

// The change as it plays, in order: the diff's added lines arrive, the
// sign-up shows the new field, the release goes live. Each step's time is
// milliseconds after the frame is well in view; once, never again.
const STEPS = [600, 1700, 2800] as const;
const END = STEPS.length;

// The run's last words (showcase/runs.ts): the dry run's, then the deploy's.
const DRY_RUN = companyRuns[0]?.output[0] ?? "";
const LIVE = companyRuns[1]?.output[0] ?? "";

/**
 * One file's part of the recorded diff as a code view: kept lines plain,
 * added lines green on their own surface, removed ones struck through in red.
 * Until `added`, the added lines hold their space unseen and a removed line
 * reads as it did before the change. Long lines wrap inside the window.
 */
function DiffView({
  file,
  added,
  small = false,
}: {
  file: FileDiff;
  added: boolean;
  small?: boolean;
}) {
  return (
    <Window title={file.path}>
      <div
        className={`py-3 font-mono leading-5 ${small ? "text-[0.6875rem]" : "text-[0.6875rem] sm:text-xs"}`}
      >
        {file.lines.map((line, index) => {
          const shownAdded = line.kind === "added" && added;
          const shownRemoved = line.kind === "removed" && added;
          return (
            <div
              // biome-ignore lint/suspicious/noArrayIndexKey: the lines of a fixed recording, never reordered
              key={index}
              className={`grid grid-cols-[1.5ch_minmax(0,1fr)] gap-x-2 transition-[opacity,background-color] duration-500 ease-out motion-reduce:transition-none ${WINDOW_INSET} ${
                line.kind === "added"
                  ? shownAdded
                    ? "bg-diff-added-surface text-diff-added"
                    : "opacity-0"
                  : shownRemoved
                    ? "bg-diff-removed-surface text-diff-removed"
                    : "text-(--zl-shiki-foreground)"
              }`}
            >
              <span aria-hidden="true" className="select-none">
                {shownAdded ? "+" : shownRemoved ? "-" : " "}
              </span>
              {/* The indent apart from the text, so a removed line's strike
                  runs under its text only. */}
              <span className="whitespace-pre-wrap break-words">
                {/^\s*/.exec(line.text)?.[0]}
                <span className={shownRemoved ? "line-through" : ""}>{line.text.trimStart()}</span>
              </span>
            </div>
          );
        })}
      </div>
    </Window>
  );
}

/** The user schema's part of the diff alone, its lines added: the front page's window. */
export function SchemaDiff() {
  return <DiffView file={SCHEMA_DIFF} added />;
}

/**
 * User management's picture: the recorded change in three panes, read in
 * order. The diff of the user schema (the company added and required) with
 * the sign-up step's below it, smaller; the sign-up after the deploy, live
 * from the login's atoms, its new field ringed as the change; and the
 * release bar, the dry run's last word, then the deploy's, with the way to
 * roll it back. Once the frame is well in view the change plays once: the
 * added lines arrive, the field appears, the release goes live. With reduced
 * motion, or already in view when the page loads, or with `animate` off, it
 * shows the end state at once. Every pane holds its height, so nothing moves.
 * On a phone the panes stack in the same order.
 */
export function SchemaDiffFrame({ animate = true }: { animate?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const [step, setStep] = useState<number>(END);

  // Before the first paint: start from before the change only where it will
  // play in view, never where it already shows.
  useLayoutEffect(() => {
    const element = root.current;
    if (!animate || !element || prefersReducedMotion()) {
      return;
    }
    const { top, bottom } = element.getBoundingClientRect();
    const visible = Math.min(bottom, window.innerHeight) - Math.max(top, 0);
    if (visible < (bottom - top) * 0.6) {
      setStep(0);
    }
  }, [animate]);

  const pending = step < END;
  useEffect(() => {
    if (!seen || !pending) {
      return;
    }
    const timers = STEPS.map((at, index) => setTimeout(() => setStep(index + 1), at));
    return () => {
      for (const timer of timers) {
        clearTimeout(timer);
      }
    };
  }, [seen, pending]);

  const { before, after } = registrationWithRequiredCompany;
  const live = step >= 3;

  return (
    <div ref={root} className="flex flex-col gap-4">
      <div className="grid gap-4 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]">
        <div className="flex min-w-0 flex-col gap-4">
          <DiffView file={SCHEMA_DIFF} added={step >= 1} />
          <DiffView file={FLOW_DIFF} added={step >= 1} small />
        </div>
        <div className="min-w-0">
          <BrowserFrame url={after.url} showResult={step >= 2}>
            <LoginPreview
              screens={after.screens}
              before={before.screens}
              showResult={step >= 2}
              reserve="27rem"
            />
          </BrowserFrame>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl border border-window-border bg-window px-4 py-3 shadow-(--window-shadow)">
        <span
          aria-hidden="true"
          className={`size-2 shrink-0 rounded-full transition-colors duration-500 ${live ? "bg-success" : "bg-tint/25"}`}
        />
        {/* Both lines in one place, the shown one visible, so the bar keeps
            the taller one's height. */}
        <p className="grid min-w-0 flex-1 break-words font-mono text-[0.6875rem] text-text-secondary leading-5 sm:text-xs">
          <span className={`[grid-area:1/1] ${live ? "invisible" : ""}`}>{DRY_RUN}</span>
          <span className={`[grid-area:1/1] ${live ? "" : "invisible"}`}>{LIVE}</span>
        </p>
        <a
          href="/platform/releases"
          className="shrink-0 rounded-md border border-window-border px-2.5 py-1 font-semibold text-text-secondary text-xs leading-4 transition-colors hover:text-text-primary"
        >
          Roll back
        </a>
      </div>
    </div>
  );
}
