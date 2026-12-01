import type { Metadata } from "next";
import type { ReactNode } from "react";
import { StartButtons } from "./cta";
import { FeatureSection } from "./feature-sections";
import { Closing, ComingNext } from "./feature-story";
import { links } from "./links";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { TitleBlock, TopLight } from "./sections";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { type SolutionSlug, solutionOf } from "./solutions";

/** A solution page's metadata: its title tag, worded as people search, and its description. */
export function solutionMetadata(slug: SolutionSlug): Metadata {
  const { metaTitle, description } = solutionOf(slug);
  return pageMetadata(metaTitle, description);
}

/**
 * A step of a solution's journey: a short heading, one sentence, the feature
 * page that proves it with a recording, and a small picture from that page.
 */
export type JourneyStep = {
  title: string;
  line: string;
  feature: FeatureSlug;
  picture: ReactNode;
};

/**
 * A solution's page (AGENTS.md): a compact title block with the ways to
 * start; the journey, a numbered step each beside its picture, sides
 * alternating from a laptop up, each linking its feature's page; at most one
 * quiet line more; Coming next, only what is planned along the way; and the
 * closing band. No lists of points and no questions.
 */
export function SolutionPage({
  slug,
  steps,
  note,
  next,
}: {
  slug: SolutionSlug;
  steps: readonly JourneyStep[];
  note?: string;
  next?: readonly string[];
}) {
  const solution = solutionOf(slug);
  return (
    <>
      <TopLight />
      <SiteHeader current={slug} />
      <main>
        <TitleBlock name="Solutions" title={solution.title} line={solution.subtitle} />
        <div className="-mt-2 px-6 pb-8 md:pb-12">
          <StartButtons placement="feature" />
        </div>
        {steps.map((step, index) => (
          <FeatureSection
            key={step.feature}
            id={step.feature}
            number={String(index + 1).padStart(2, "0")}
            title={step.title}
            line={step.line}
            link={{ href: featurePath(step.feature), label: `See ${featureOf(step.feature).name}` }}
            flip={index % 2 === 1}
            small
          >
            {step.picture}
          </FeatureSection>
        ))}
        {note && (
          <div className="px-6 pb-4">
            <p className="mx-auto max-w-6xl text-pretty text-sm text-text-muted leading-6">
              {note}
            </p>
          </div>
        )}
        {next && <ComingNext items={next} />}
        <Closing docs={{ title: "Quickstart", href: links.quickstart }} />
      </main>
      <SiteFooter />
    </>
  );
}
