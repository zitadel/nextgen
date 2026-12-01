import type { ReactNode } from "react";
import { RunsFold } from "./blocks";
import type { Run } from "./showcase/runs";

/**
 * A section of a feature page told in parts rather than one story
 * (user-management): a short heading, one sentence and what your agent ran
 * in a fold, beside its picture. From a laptop up the
 * words take the narrow side, left or, with `flip`, right, so a page's
 * sections alternate; on a phone the words come first.
 */
export function FeatureSection({
  id,
  title,
  line,
  runs,
  flip = false,
  children,
}: {
  id: string;
  title: string;
  line: string;
  runs?: readonly Run[];
  flip?: boolean;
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
            ? "lg:grid-cols-[minmax(0,2.6fr)_minmax(0,1fr)]"
            : "lg:grid-cols-[minmax(0,1fr)_minmax(0,2.6fr)]"
        }`}
      >
        <header
          className={`flex max-w-md flex-col gap-3 lg:sticky lg:top-24 ${flip ? "lg:order-2" : ""}`}
        >
          <h2
            id={`${id}-title`}
            className="text-balance font-heading text-text-primary text-xl leading-7"
          >
            {title}
          </h2>
          <p className="text-pretty text-text-secondary leading-7">{line}</p>
          {runs && runs.length > 0 && <RunsFold runs={runs} className="mt-1" />}
        </header>
        <div className="min-w-0">{children}</div>
      </div>
    </section>
  );
}
