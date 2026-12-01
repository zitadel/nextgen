"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { JsonText } from "./playground";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { MOVE_DRY_RUN, PARTNER_REVISIONS, SAM, shortId } from "./showcase/user-types";
import { WINDOW_INSET, Window } from "./window";

// The move as it plays, once: the second revision arrives, the dry run
// answers, Sam moves. Each step's time is milliseconds after the frame is
// well in view.
const STEPS = [700, 2000, 3300] as const;
const END = STEPS.length;

const FADE = "transition-opacity duration-500 ease-out motion-reduce:transition-none";

/**
 * User management's third picture: the partner type's two revisions, the
 * second adding `region`, and Sam, the made-up partner, on the first; then
 * the dry run's answer, and Sam on the second with his region. Revision IDs
 * show only their last characters. It plays once, calmly, when well in
 * view; with reduced motion, or already in view at load, it shows the end.
 * Every part holds its place, so nothing moves.
 */
export function RevisionsFrame() {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const [step, setStep] = useState<number>(END);

  useLayoutEffect(() => {
    const element = root.current;
    if (!element || prefersReducedMotion()) return;
    const { top, bottom } = element.getBoundingClientRect();
    const visible = Math.min(bottom, window.innerHeight) - Math.max(top, 0);
    if (visible < (bottom - top) * 0.6) setStep(0);
  }, []);

  const pending = step < END;
  useEffect(() => {
    if (!seen || !pending) return;
    const timers = STEPS.map((at, index) => setTimeout(() => setStep(index + 1), at));
    return () => {
      for (const timer of timers) clearTimeout(timer);
    };
  }, [seen, pending]);

  const moved = step >= 3;
  const [first, second] = PARTNER_REVISIONS;

  return (
    <div
      ref={root}
      className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] md:items-start"
    >
      <Window title="partner · revisions">
        <ol className="divide-y divide-window-border">
          {[first, second].map((revision, index) => (
            <li
              key={revision.id}
              className={`flex flex-col gap-2 py-3 ${WINDOW_INSET} ${FADE} ${index === 1 && step < 1 ? "opacity-0" : ""}`}
            >
              <p className="flex items-baseline justify-between gap-3 text-xs leading-5">
                <span className="text-text-primary">Revision {index + 1}</span>
                <span className="font-mono text-[0.6875rem] text-text-muted">
                  {shortId(revision.id)}
                </span>
              </p>
              <p className="flex flex-wrap gap-1.5">
                {revision.fields.map((field) => (
                  <span
                    key={field}
                    className={`rounded px-1.5 font-mono text-[0.6875rem] leading-5 ${
                      field === revision.added
                        ? "bg-diff-added-surface text-diff-added"
                        : "bg-tint/10 text-text-secondary"
                    }`}
                  >
                    {field === revision.added ? `+ ${field}` : field}
                  </span>
                ))}
              </p>
            </li>
          ))}
        </ol>
      </Window>
      <div className="flex min-w-0 flex-col gap-3">
        <Window
          title={
            <span>
              Sam · revision {moved ? 2 : 1}{" "}
              <span className="text-[0.6875rem]">{shortId(moved ? second.id : first.id)}</span>
            </span>
          }
        >
          <pre
            className={`whitespace-pre-wrap break-words py-4 font-mono text-(--zl-shiki-foreground) text-[0.6875rem] leading-5 sm:text-xs ${WINDOW_INSET}`}
          >
            {/* Both states in one place, the shown one visible, so the window keeps the taller one's height. */}
            <code className="grid">
              <span className={`[grid-area:1/1] ${moved ? "invisible" : ""}`}>
                <JsonText value={{ attributes: SAM.before }} />
              </span>
              <span className={`[grid-area:1/1] ${moved ? "" : "invisible"}`}>
                <JsonText value={{ attributes: SAM.after }} />
              </span>
            </code>
          </pre>
        </Window>
        <p
          aria-live="polite"
          className={`font-mono text-[0.6875rem] text-text-muted leading-5 sm:text-xs ${FADE} ${step < 2 ? "opacity-0" : ""}`}
        >
          {MOVE_DRY_RUN}
        </p>
      </div>
    </div>
  );
}
