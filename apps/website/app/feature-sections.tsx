import type { ReactNode } from "react";
import { Runs } from "./blocks";
import type { Run } from "./showcase/runs";

/**
 * A numbered section of a feature page told in parts rather than one story
 * (user-management) or a solution's journey (solution-page.tsx): its number
 * in mono, a short heading, one sentence, a link on to a feature's page or
 * what your agent ran in a fold, beside its picture. From a laptop up the
 * words take the narrow side, left or, with `flip`, right, so a page's
 * sections alternate; on a phone the words come first.
 */
export function FeatureSection({
  id,
  number,
  title,
  line,
  runs,
  link,
  flip = false,
  small = false,
  children,
}: {
  id: string;
  number: string;
  title: string;
  line: string;
  runs?: readonly Run[];
  /** Where to read on: a feature's page, from a solution's step. */
  link?: { href: string; label: string };
  flip?: boolean;
  /** A smaller picture, beside words given more room: a solution's step. */
  small?: boolean;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      aria-labelledby={`${id}-title`}
      className="scroll-mt-20 overflow-x-clip px-6 py-10 md:py-14"
    >
      <div
        className={`mx-auto grid max-w-6xl items-start gap-6 lg:gap-12 ${
          flip
            ? small
              ? "lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]"
              : "lg:grid-cols-[minmax(0,2.6fr)_minmax(0,1fr)]"
            : small
              ? "lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]"
              : "lg:grid-cols-[minmax(0,1fr)_minmax(0,2.6fr)]"
        }`}
      >
        <header
          className={`flex max-w-md flex-col gap-3 lg:sticky lg:top-24 ${flip ? "lg:order-2" : ""}`}
        >
          <p className="font-mono text-text-muted text-xs leading-4">{number}</p>
          <h2
            id={`${id}-title`}
            className="text-balance font-heading text-text-primary text-xl leading-7"
          >
            {title}
          </h2>
          <p className="text-pretty text-text-secondary leading-7">{line}</p>
          {link && (
            <a
              href={link.href}
              className="group inline-flex w-fit items-center gap-1.5 text-sm text-text-secondary leading-6 transition-colors hover:text-text-primary"
            >
              {link.label}
              <svg
                aria-hidden="true"
                viewBox="0 0 16 16"
                fill="none"
                className="size-3.5 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none"
              >
                <path
                  d="M3 8h10M9 4l4 4-4 4"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </a>
          )}
          {runs && runs.length > 0 && (
            <details className="group mt-1">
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
                What your agent ran
              </summary>
              <div className="mt-3">
                <Runs runs={runs} />
              </div>
            </details>
          )}
        </header>
        <div className="min-w-0">{children}</div>
      </div>
    </section>
  );
}
