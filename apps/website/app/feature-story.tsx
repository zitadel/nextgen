import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Ask, type Question, Questions } from "./blocks";
import { StartButtons } from "./cta";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { LinkRows, Part, PlannedTag, PointList, TitleBlock, TopLight, Unbroken } from "./sections";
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
  const feature = featureOf(slug);
  const related = feature.related.map((other) => {
    const { name, title } = featureOf(other);
    return { name, line: title, href: featurePath(other) };
  });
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
              rows={[
                { name: content.docs.title, line: content.docs.line, href: content.docs.href },
              ]}
            />
            <StartButtons placement="feature" start />
          </div>
        </Part>

        <Part id="questions" title="Questions" wide>
          <Questions questions={content.questions} />
        </Part>

        <Part id="related" title="Related" wide>
          <LinkRows rows={related} />
        </Part>
      </main>
      <SiteFooter />
    </>
  );
}
