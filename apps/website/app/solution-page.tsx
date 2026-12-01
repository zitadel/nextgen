import type { Metadata } from "next";
import type { ReactNode } from "react";
import { StartButtons } from "./cta";
import { Closing } from "./feature-story";
import { links } from "./links";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { PlannedTag, TitleBlock, TopLight } from "./sections";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { type SolutionSlug, solutionOf } from "./solutions";

/** A solution page's metadata: its title tag, worded as people search, and its description. */
export function solutionMetadata(slug: SolutionSlug): Metadata {
  const { metaTitle, description } = solutionOf(slug);
  return pageMetadata(metaTitle, description);
}

/**
 * A numbered part of a solution's diagram: its name, one sentence that says
 * what it does, or for a planned part what exists today, and the feature
 * page to read on. `planned` draws it dashed and tags it.
 */
export type MapPart = {
  n: number;
  name: string;
  sentence: string;
  feature: FeatureSlug;
  planned?: boolean;
  /**
   * Listed apart, smaller, under one Planned label: for a page with several
   * planned parts, so they read as what comes next, not as the page.
   */
  quiet?: boolean;
};

/** A part's number, as the diagram and the list under it both show it. */
export function PartNumber({ n }: { n: number }) {
  return (
    <span
      aria-hidden="true"
      className="flex size-5 shrink-0 items-center justify-center rounded-full border border-border-primary bg-background font-mono text-[0.625rem] text-text-secondary leading-none"
    >
      {n}
    </span>
  );
}

/**
 * A part of a diagram as a box: its number and name over what it holds,
 * solid where it ships, dashed and tagged Planned where it doesn't (`tag`
 * false leaves the tag to a label the parts share). `large` is for the parts
 * a page leads with.
 */
export function MapBox({
  n,
  name,
  planned = false,
  tag = true,
  large = false,
  className = "",
  children,
}: {
  n: number;
  name: string;
  planned?: boolean;
  tag?: boolean;
  large?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <div
      data-part={n}
      className={`flex min-w-0 flex-col rounded-xl border ${large ? "gap-4 p-5 md:p-6" : "gap-3 p-3.5"} ${
        planned ? "border-text-muted/40 border-dashed" : "border-border-primary bg-window"
      } ${className}`}
    >
      <p
        className={`flex flex-wrap items-center gap-2 text-text-primary ${
          large ? "font-heading text-xl leading-7 tracking-[-0.01em]" : "text-sm leading-5"
        }`}
      >
        <PartNumber n={n} />
        <span className={large ? "" : "font-semibold"}>{name}</span>
        {planned && tag && <PlannedTag />}
      </p>
      {children}
    </div>
  );
}

/**
 * A solution's page (AGENTS.md): a compact title block with the ways to
 * start; one diagram of how the pieces fit, its parts numbered; under it a
 * sentence per number, linking the feature's page, the `quiet` parts apart
 * and smaller under one Planned label; and the closing band.
 * Pointing at a part or its line lights both (globals.css, .solution-map).
 * The diagram is an image with a name of its own, described by the list.
 */
export function SolutionPage({
  slug,
  label,
  parts,
  children,
}: {
  slug: SolutionSlug;
  /** The diagram's accessible name. */
  label: string;
  parts: readonly MapPart[];
  children: ReactNode;
}) {
  const solution = solutionOf(slug);
  const list = `${slug}-parts`;
  const main = parts.filter((part) => !part.quiet);
  const quiet = parts.filter((part) => part.quiet);
  return (
    <>
      <TopLight />
      <SiteHeader current={slug} />
      <main>
        <TitleBlock name="Solutions" title={solution.title} line={solution.subtitle} />
        <div className="-mt-2 px-6 pb-10 md:pb-14">
          <StartButtons placement="feature" />
        </div>
        <section aria-label={label} className="overflow-x-clip px-6 pb-14 md:pb-20">
          <figure className="solution-map mx-auto flex max-w-6xl flex-col gap-10">
            <div role="img" aria-label={label} aria-describedby={list}>
              {children}
            </div>
            <div id={list} className="flex flex-col gap-8">
              <ol className="grid gap-x-10 gap-y-1 md:grid-cols-2">
                {main.map((part) => (
                  <li
                    key={part.n}
                    data-item={part.n}
                    className="flex gap-3 rounded-xl border border-transparent p-3.5"
                  >
                    <PartNumber n={part.n} />
                    <div className="flex min-w-0 flex-col gap-1">
                      <p className="flex flex-wrap items-center gap-2 font-semibold text-sm text-text-primary leading-5">
                        {part.name}
                        {part.planned && <PlannedTag />}
                      </p>
                      <p className="text-pretty text-sm text-text-secondary leading-6">
                        {part.sentence}
                      </p>
                      <a
                        href={featurePath(part.feature)}
                        className="w-fit text-sm text-text-secondary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
                      >
                        See {featureOf(part.feature).name}
                      </a>
                    </div>
                  </li>
                ))}
              </ol>
              {quiet.length > 0 && (
                <div className="border-border-primary border-t pt-6">
                  <p className="flex items-center gap-2 px-3.5 text-text-muted text-xs leading-5">
                    <PlannedTag />
                    Not built yet. Each line says what you have today.
                  </p>
                  <ol className="mt-2 grid gap-x-10 md:grid-cols-2">
                    {quiet.map((part) => (
                      <li
                        key={part.n}
                        data-item={part.n}
                        className="flex gap-3 rounded-xl border border-transparent px-3.5 py-2.5"
                      >
                        <PartNumber n={part.n} />
                        <p className="min-w-0 text-pretty text-text-secondary text-xs leading-5">
                          <span className="font-semibold text-text-primary">{part.name}.</span>{" "}
                          {part.sentence}{" "}
                          <a
                            href={featurePath(part.feature)}
                            className="whitespace-nowrap underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
                          >
                            See {featureOf(part.feature).name}
                          </a>
                        </p>
                      </li>
                    ))}
                  </ol>
                </div>
              )}
            </div>
          </figure>
        </section>
        <Closing docs={{ title: "Quickstart", href: links.quickstart }} />
      </main>
      <SiteFooter />
    </>
  );
}
