import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Ask, type Question, Questions } from "./blocks";
import { StartButtons } from "./cta";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import { type LinkRow, LinkRows, PlannedTag, TitleBlock, TopLight, Unbroken } from "./sections";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { type Story, StoryRow } from "./stories";

/** A feature page's metadata: its title tag, worded as people search, and its description. */
export function featureMetadata(slug: FeatureSlug): Metadata {
  const { metaTitle, description } = featureOf(slug);
  return pageMetadata(metaTitle, description);
}

/** Up to three of a part's entries. */
type UpToThree<T> = readonly [T] | readonly [T, T] | readonly [T, T, T];

/**
 * What a feature page says beside its title (platform.ts), each page filling
 * it from its own page.tsx. The core, on every page:
 * - `story`: one moment, told as the front page's stories are (stories.tsx),
 *   with a picture of what came of it; it says more than the front page's
 *   row, never the same again.
 * - `asks`: at most two more asks, each with its outcome in one line; only
 *   what works today.
 * - `docs`: the feature's guide in the docs, by its title, in the closing
 *   band beside the ways to start.
 *
 * The optional parts, each only where it earns its space (AGENTS.md):
 * - `points`: two or three, each adding to the story, never its result again.
 * - `owns`: in place of `points`, for a page whose claim is who owns what:
 *   what you own and what Zitadel owns, up to three short lines each, side by
 *   side from a tablet up.
 * - `hood`: one artifact that proves the story's claim (hoods.tsx), with a
 *   short line on what it is; never an API call or a schema's description.
 * - `next`: for a page that partly ships, at most three short lines of what
 *   comes next, each tagged Planned; only what the founder confirmed or the
 *   roadmap in choose-version/features.ts names.
 * - `questions`: up to three that people search or ask, which the page above
 *   doesn't already answer.
 */
export type FeatureStoryContent = {
  story: Omit<Story, "link">;
  asks?: readonly [Exchange] | readonly [Exchange, Exchange];
  points?: readonly [string, string] | readonly [string, string, string];
  owns?: { you: UpToThree<string>; zitadel: UpToThree<string> };
  hood?: { line: ReactNode; artifact: ReactNode };
  next?: UpToThree<string>;
  docs: { title: string; href: string };
  questions?: UpToThree<Question>;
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
 * - `questions`: up to three that people ask, each saying plainly what works
 *   today.
 */
export type FeaturePlannedContent = {
  standing: { line: ReactNode; artifact: ReactNode };
  meanwhile: readonly [LinkRow] | readonly [LinkRow, LinkRow];
  questions?: UpToThree<Question>;
};

/**
 * An optional part, quieter than the title block's and the story's
 * headings: a small label over its content, or with `aside`, from a laptop
 * up, the label and the aside's line beside the content.
 */
function Quiet({
  id,
  label,
  aside,
  children,
}: {
  id: string;
  label: string;
  aside?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      aria-labelledby={`${id}-label`}
      className="scroll-mt-20 overflow-x-clip px-6 py-10 md:py-12"
    >
      <div
        className={`mx-auto max-w-6xl ${aside ? "grid items-start gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:gap-14" : ""}`}
      >
        <div className="flex max-w-xl flex-col gap-3">
          <h2 id={`${id}-label`} className="font-mono text-text-muted text-xs leading-4">
            {label}
          </h2>
          {aside && <p className="text-pretty text-text-secondary leading-7">{aside}</p>}
        </div>
        <div className={`min-w-0 ${aside ? "" : "mt-4"}`}>{children}</div>
      </div>
    </section>
  );
}

/** Short points, one line each, between hairlines. */
function Points({ points }: { points: readonly string[] }) {
  return (
    <ul className="max-w-3xl border-border-primary border-b">
      {points.map((point) => (
        <li
          key={point}
          className="border-border-primary border-t py-4 text-pretty text-text-primary leading-7"
        >
          {point}
        </li>
      ))}
    </ul>
  );
}

/** Who owns what: two lists of short points, side by side from a tablet up. */
function Owns({ owns }: { owns: NonNullable<FeatureStoryContent["owns"]> }) {
  const sides = [
    { label: "You own", points: owns.you },
    { label: "Zitadel owns", points: owns.zitadel },
  ];
  return (
    <div className="grid gap-8 md:grid-cols-2 md:gap-14">
      {sides.map(({ label, points }) => (
        <div key={label}>
          <h3 className="font-medium text-text-primary leading-7">{label}</h3>
          <div className="mt-3">
            <Points points={points} />
          </div>
        </div>
      ))}
    </div>
  );
}

/** A quiet link with an arrow: the closing band's way to the docs. */
function QuietLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      className="group inline-flex items-center gap-1.5 text-text-secondary transition-colors hover:text-text-primary"
    >
      {children}
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="none"
        className="size-3.5 shrink-0 transition-transform group-hover:translate-x-0.5"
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
  );
}

/** The two features beside `slug` as one quiet line, each tagged Planned where it is not built. */
function Related({ slug }: { slug: FeatureSlug }) {
  return (
    <p className="flex flex-wrap items-center justify-center gap-x-2 gap-y-1 text-sm text-text-muted leading-6">
      <span>Related:</span>
      {featureOf(slug).related.map((other, index) => {
        const { name, status } = featureOf(other);
        return (
          <span key={other} className="inline-flex items-center gap-2">
            {index > 0 && (
              <span aria-hidden="true" className="text-text-muted">
                ·
              </span>
            )}
            <a
              href={featurePath(other)}
              className="text-text-secondary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
            >
              {name}
            </a>
            {status === "planned" && <PlannedTag />}
          </span>
        );
      })}
    </p>
  );
}

/**
 * The page's end, over the footer: the ways to start, the feature's guide in
 * the docs, and the two related features on one quiet line. A planned
 * feature, which nothing can set up yet, ends on the related line alone.
 */
function Closing({ slug, docs }: { slug: FeatureSlug; docs?: FeatureStoryContent["docs"] }) {
  return (
    <section
      aria-labelledby="closing-label"
      className="border-border-primary border-t px-6 pt-14 pb-16 md:pt-16 md:pb-20"
    >
      <h2 id="closing-label" className="sr-only">
        {docs ? "Get started" : "Related"}
      </h2>
      <div className="mx-auto flex max-w-3xl flex-col items-center gap-6 text-center">
        {docs && (
          <>
            <StartButtons placement="feature" />
            <p className="text-sm leading-6">
              <QuietLink href={docs.href}>In the docs: {docs.title}</QuietLink>
            </p>
          </>
        )}
        <Related slug={slug} />
      </div>
    </section>
  );
}

/**
 * What every feature page shares around its own parts: the light, the
 * header, its group, title and line (with the Planned tag where it is not
 * built), then its parts, its questions where it has any, the closing band,
 * and the footer.
 */
function FeatureFrame({
  slug,
  questions,
  docs,
  children,
}: {
  slug: FeatureSlug;
  questions?: readonly Question[];
  docs?: FeatureStoryContent["docs"];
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

        {questions && questions.length > 0 && (
          <Quiet id="questions" label="Questions">
            <Questions questions={questions} />
          </Quiet>
        )}

        <Closing slug={slug} docs={docs} />
      </main>
      <SiteFooter />
    </>
  );
}

/**
 * A built feature's page (AGENTS.md): the title block; the story with its
 * picture and up to two more asks; the optional parts it earns, What you get
 * (its points, or who owns what) and Under the hood, its points and the hood side by side from a laptop up where it has both, then
 * Coming next and Questions; and the closing band.
 */
export function FeatureStoryPage({
  slug,
  content,
}: {
  slug: FeatureSlug;
  content: FeatureStoryContent;
}) {
  const { points, hood } = content;
  return (
    <FeatureFrame slug={slug} questions={content.questions} docs={content.docs}>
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

      {content.owns && (
        <Quiet id="what-you-get" label="What you get">
          <Owns owns={content.owns} />
        </Quiet>
      )}

      {points && hood ? (
        // Both, side by side from a laptop up, so they take one screen.
        <section
          aria-label="What you get and under the hood"
          className="overflow-x-clip px-6 py-10 md:py-12"
        >
          <div className="mx-auto grid max-w-6xl items-start gap-10 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:gap-14">
            <div>
              <h2 className="font-mono text-text-muted text-xs leading-4">What you get</h2>
              <div className="mt-4">
                <Points points={points} />
              </div>
            </div>
            <div className="min-w-0">
              <h2 className="font-mono text-text-muted text-xs leading-4">Under the hood</h2>
              <p className="mt-3 text-pretty text-text-secondary leading-7">{hood.line}</p>
              <div className="mt-4">{hood.artifact}</div>
            </div>
          </div>
        </section>
      ) : (
        <>
          {points && (
            <Quiet id="what-you-get" label="What you get">
              <Points points={points} />
            </Quiet>
          )}
          {hood && (
            <Quiet id="under-the-hood" label="Under the hood" aside={hood.line}>
              {hood.artifact}
            </Quiet>
          )}
        </>
      )}

      {content.next && (
        <Quiet id="coming-next" label="Coming next">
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
        </Quiet>
      )}
    </FeatureFrame>
  );
}

/**
 * The page of a feature that is not built (platform.ts' `status`), short and
 * plain: its title block with the Planned tag; Where it stands, one window
 * beside its line; Until it ships, the links to what works now; its
 * questions; and the related features on one quiet line. No story, asks,
 * points or ways to start: nothing of it can be shown or set up yet.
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
      <Quiet id="where-it-stands" label="Where it stands" aside={content.standing.line}>
        {content.standing.artifact}
      </Quiet>

      <Quiet id="until-it-ships" label="Until it ships">
        <LinkRows rows={content.meanwhile} />
      </Quiet>
    </FeatureFrame>
  );
}
