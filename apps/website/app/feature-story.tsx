import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Ask, type Question, Questions } from "./blocks";
import { StartButtons } from "./cta";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import {
  type LinkRow,
  LinkRows,
  Part,
  PlannedTag,
  PointList,
  TitleBlock,
  TopLight,
  Unbroken,
} from "./sections";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { type Story, StoryRow } from "./stories";

/** A feature page's metadata: its title tag, worded as people search, and its description. */
export function featureMetadata(slug: FeatureSlug): Metadata {
  const { metaTitle, description } = featureOf(slug);
  return pageMetadata(metaTitle, description);
}

/**
 * What a feature page says beside its title (platform.ts), each page filling
 * it from its own page.tsx:
 * - `story`: one moment, told as the front page's stories are (stories.tsx),
 *   with a picture of what came of it; it says more than the front page's
 *   row, never the same again.
 * - `asks`: at most two more asks, each with its outcome in one line; only
 *   what works today.
 * - `points`: what you get, three points of one line each.
 * - `hood`: one real thing from this repo or its docs (hoods.tsx), with a
 *   short line on what it is.
 * - `next`: for a page that partly ships, at most three short lines of what
 *   comes next, each tagged Planned; only what the founder confirmed or the
 *   roadmap in choose-version/features.ts names. Leave it out otherwise.
 * - `docs`: the feature's guide in the docs, its title and a line.
 * - `questions`: three, for search and AI answers.
 */
export type FeatureStoryContent = {
  story: Omit<Story, "link">;
  asks?: readonly [Exchange] | readonly [Exchange, Exchange];
  points: readonly [string, string, string];
  hood: { line: ReactNode; artifact: ReactNode };
  next?: readonly [string] | readonly [string, string] | readonly [string, string, string];
  docs: { title: string; line: string; href: string };
  questions: readonly [Question, Question, Question];
};

/** An ask as a person types it, and what came of it in one line. */
export type Exchange = { ask: string; outcome: string };

/**
 * What the page of a feature that is not built says (platform.ts' `status`),
 * with no story, asks or points, since there is nothing to show yet:
 * - `standing`: where it stands, in one window: what works in its place
 *   today, that it is planned, and where it ships now (hoods.tsx, so the
 *   front page shows the same).
 * - `meanwhile`: one or two links to what to use until it ships, such as the
 *   docs' guide to what works today and the guide to choosing a version.
 * - `questions`: three, each saying plainly what works today.
 */
export type FeaturePlannedContent = {
  standing: { line: ReactNode; artifact: ReactNode };
  meanwhile: readonly [LinkRow] | readonly [LinkRow, LinkRow];
  questions: readonly [Question, Question, Question];
};

/** The two features beside `slug`, as its Related rows, each tagged Planned where it is not built. */
function relatedRows(slug: FeatureSlug): LinkRow[] {
  return featureOf(slug).related.map((other) => {
    const { name, title, status } = featureOf(other);
    return { name, planned: status === "planned", line: title, href: featurePath(other) };
  });
}

/**
 * What every feature page shares around its own parts: the light, the
 * header, its group, title and line (with the Planned tag where it is not
 * built), then its parts, its Questions and two related features, and the
 * footer.
 */
function FeatureFrame({
  slug,
  questions,
  children,
}: {
  slug: FeatureSlug;
  questions: readonly Question[];
  children: ReactNode;
}) {
  const feature = featureOf(slug);
  return (
    <>
      <TopLight />
      <SiteHeader current={slug} />
      <main>
        <TitleBlock
          name={feature.group}
          title={feature.title}
          line={feature.line}
          planned={feature.status === "planned"}
        />

        {children}

        <Part id="questions" title="Questions" wide>
          <Questions questions={questions} />
        </Part>

        <Part id="related" title="Related" wide>
          <LinkRows rows={relatedRows(slug)} />
        </Part>
      </main>
      <SiteFooter />
    </>
  );
}

/**
 * A feature page in its parts, the same every time (AGENTS.md): its group,
 * title and line; the story with its picture, and up to two more asks; What
 * you get; Under the hood; Coming next, where given; the guide in the docs
 * with the ways to start;
 * Questions; and two related features.
 */
export function FeatureStoryPage({
  slug,
  content,
}: {
  slug: FeatureSlug;
  content: FeatureStoryContent;
}) {
  return (
    <FeatureFrame slug={slug} questions={content.questions}>
      <section
        id="story"
        aria-labelledby="story-title"
        className="scroll-mt-20 overflow-x-clip px-6 py-12 md:py-16"
      >
        <div className="mx-auto max-w-6xl">
          <StoryRow story={content.story} lead />
          {content.asks && (
            <div className="mt-16 md:mt-20">
              <h3 className="font-mono text-text-muted text-xs leading-4">Also ask</h3>
              <ul className="mt-4 grid border-border-primary border-t md:grid-cols-2 md:border-b md:gap-x-14">
                {content.asks.map(({ ask, outcome }) => (
                  <li
                    key={ask}
                    className="flex flex-col gap-2 border-border-primary border-b py-5 md:border-b-0"
                  >
                    <Ask ask={ask} />
                    <p className="text-pretty pl-[calc(1ch+0.75rem)] text-sm text-text-secondary leading-6">
                      <Unbroken text={outcome} />
                    </p>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </section>

      {/* Every part as wide as the story, so they share its left edge. */}
      <Part id="what-you-get" title="What you get" wide>
        <PointList points={content.points} />
      </Part>

      <Part id="under-the-hood" title="Under the hood" line={content.hood.line} split wide>
        {content.hood.artifact}
      </Part>

      {content.next && (
        <Part id="coming-next" title="Coming next" wide>
          <ul className="max-w-3xl border-border-primary border-b">
            {content.next.map((item) => (
              <li
                key={item}
                className="flex items-start gap-3 border-border-primary border-t py-4 text-pretty text-text-secondary leading-7"
              >
                <PlannedTag className="mt-1.5" />
                {item}
              </li>
            ))}
          </ul>
        </Part>
      )}

      <Part id="set-it-up" title="Set it up" wide>
        <div className="flex flex-col gap-8">
          <LinkRows
            rows={[{ name: content.docs.title, line: content.docs.line, href: content.docs.href }]}
          />
          <StartButtons placement="feature" start />
        </div>
      </Part>
    </FeatureFrame>
  );
}

/**
 * The page of a feature that is not built (platform.ts' `status`), short and
 * plain: its title block with the Planned tag; Where it stands, one window
 * beside its line; Until it ships, the links to what works now; Questions;
 * and two related features. No story, asks, points or ways to start: nothing
 * of it can be shown or set up yet.
 */
export function FeaturePlannedPage({
  slug,
  content,
}: {
  slug: FeatureSlug;
  content: FeaturePlannedContent;
}) {
  return (
    <FeatureFrame slug={slug} questions={content.questions}>
      <Part id="where-it-stands" title="Where it stands" line={content.standing.line} split wide>
        {content.standing.artifact}
      </Part>

      <Part id="until-it-ships" title="Until it ships" wide>
        <LinkRows rows={content.meanwhile} />
      </Part>
    </FeatureFrame>
  );
}
