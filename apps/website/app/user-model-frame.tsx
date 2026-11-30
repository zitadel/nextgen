"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { prefersReducedMotion, useSeen } from "./showcase/motion";
import { HUMAN_USER_TYPE, PARTNER_TYPE, type UserType } from "./showcase/user-model";
import { WINDOW_INSET, Window } from "./window";

// How long after the frame is well in view the partner type arrives.
const ARRIVE = 700;

/** A field's mark, quiet: a hairline pill in the muted ink. */
function Mark({ children }: { children: string }) {
  return (
    <span className="rounded-full border border-window-border px-1.5 font-sans text-[0.625rem] text-text-muted leading-4">
      {children}
    </span>
  );
}

/**
 * One user type as a card: its objectType and file, each field with its
 * format and marks (the identifier sign-in looks users up by, required,
 * unique), how it signs in,
 * and its revision, all read from the recorded schema (showcase/user-model.ts).
 */
function TypeCard({ type }: { type: UserType }) {
  return (
    <article className="flex h-full flex-col gap-4 rounded-lg border border-window-border bg-window-sunken p-4">
      <header className="flex flex-col gap-0.5">
        <h4 className="font-mono text-sm text-text-primary leading-5">{type.objectType}</h4>
        <p className="truncate font-mono text-[0.6875rem] text-text-muted leading-4">
          {type.file.split("/").pop()}
        </p>
      </header>
      <ul className="flex flex-col divide-y divide-window-border border-window-border border-y">
        {type.fields.map((field) => (
          <li key={field.name} className="flex flex-wrap items-center gap-x-2 gap-y-1 py-2">
            <span className="font-mono text-text-primary text-xs leading-5">{field.name}</span>
            {field.format && (
              <span className="font-mono text-[0.6875rem] text-text-muted leading-5">
                {field.format}
              </span>
            )}
            <span className="ml-auto flex flex-wrap gap-1">
              {field.identifier && <Mark>identifier</Mark>}
              {field.required && <Mark>required</Mark>}
              {field.unique && <Mark>unique</Mark>}
            </span>
          </li>
        ))}
      </ul>
      <dl className="mt-auto grid grid-cols-[4.5rem_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-xs leading-5">
        <dt className="text-text-muted">Signs in with</dt>
        <dd className="text-text-secondary">{type.methods.join(", ")}</dd>
        <dt className="text-text-muted">Revision</dt>
        <dd className="break-all font-mono text-[0.6875rem] text-text-secondary">
          {type.revision}
        </dd>
      </dl>
    </article>
  );
}

/**
 * User management's picture: the project's user model as its recorded run
 * left it, each user type a card, side by side from a small tablet up. The
 * partner type is the story's change: once the frame is well in view it
 * arrives beside setup's type, and keeps a quiet ring in the window's own ink
 * (the site pointing at what changed, as the Acme SSO button's does). With
 * reduced motion, or already in view when the page loads, it shows the end
 * state at once; the cards hold their place either way, so nothing moves.
 */
export function UserModelFrame({ animate = true }: { animate?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const seen = useSeen(root, { threshold: 0.6 });
  const [arrived, setArrived] = useState(true);

  // Before the first paint: hide the partner type only where it will arrive
  // in view, never where it already shows.
  useLayoutEffect(() => {
    const element = root.current;
    if (!animate || !element || prefersReducedMotion()) {
      return;
    }
    const { top, bottom } = element.getBoundingClientRect();
    const visible = Math.min(bottom, window.innerHeight) - Math.max(top, 0);
    if (visible < (bottom - top) * 0.6) {
      setArrived(false);
    }
  }, [animate]);

  useEffect(() => {
    if (!seen || arrived) {
      return;
    }
    const timer = setTimeout(() => setArrived(true), ARRIVE);
    return () => clearTimeout(timer);
  }, [seen, arrived]);

  return (
    <div ref={root}>
      <Window title=".zitadel/schemas/">
        <div className={`grid gap-3 py-5 sm:grid-cols-2 ${WINDOW_INSET}`}>
          <TypeCard type={HUMAN_USER_TYPE} />
          <div
            className={`rounded-lg transition-[opacity,translate] duration-500 ease-out motion-reduce:transition-none ${
              arrived ? "opacity-100" : "translate-y-1 opacity-0"
            } ${animate ? "ring-1 ring-text-primary/60 ring-offset-[3px] ring-offset-window" : ""}`}
          >
            <TypeCard type={PARTNER_TYPE} />
          </div>
        </div>
      </Window>
    </div>
  );
}
