import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Ask, RunsFold } from "./blocks";
import { ConnectAgentLink, FeatureRequest, StartButtons, V4Note } from "./cta";
import { SECTION_TITLE } from "./feature-sections";
import { pageMetadata } from "./page-metadata";
import { type FeatureSlug, featureOf, featurePath } from "./platform";
import {
  FeatureTags,
  type LinkRow,
  LinkRows,
  PlannedTag,
  TitleBlock,
  TopLight,
  Unbroken,
} from "./sections";
import { SiteFooter } from "./site-footer";
import type { Run } from "./showcase/runs";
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
 * - `hood`: one artifact that proves the story's claim (hoods.tsx), with a
 *   short line on what it is; never an API call or a schema's description.
 * - `next`: for a page that partly ships, at most three short lines of what
 *   comes next, each tagged Planned; only what the founder confirmed or the
 *   roadmap in choose-version/features.ts names.
 *
 * No list of points and no questions: the story and its picture say what the
 * feature does (AGENTS.md).
 */
export type FeatureStoryContent = {
  story: Story;
  asks?: readonly [Exchange] | readonly [Exchange, Exchange];
  hood?: { line: ReactNode; artifact: ReactNode };
  next?: UpToThree<string>;
  docs: { title: string; href: string };
};

/**
 * An ask as a person types it, and what came of it in one line; with `runs`,
 * what your agent ran for it in a fold.
 */
export type Exchange = { ask: string; outcome: string; runs?: readonly Run[] };

/**
 * What the page of a feature that is not built says (platform.ts' `status`),
 * with no story or asks, since there is nothing to show yet:
 * - `standing`: where it stands, in one window: what works in its place
 *   today, that it is planned, and where it ships now (hoods.tsx, so the
 *   front page shows the same).
 * - `meanwhile`: one or two links to what to use until it ships, such as the
 *   docs' guide to what works today and the guide to choosing a version.
 */
export type FeaturePlannedContent = {
  standing: { line: ReactNode; artifact: ReactNode };
  meanwhile: readonly [LinkRow] | readonly [LinkRow, LinkRow];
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
function Related({
  slug,
  className = "justify-center",
}: {
  slug: FeatureSlug;
  className?: string;
}) {
  return (
    <p
      className={`flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-text-muted leading-6 ${className}`}
    >
      <span>Related:</span>
      {featureOf(slug).related.map((other, index) => {
        const { name, status, inV4 } = featureOf(other);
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
            <FeatureTags planned={status === "planned"} inV4={inV4} />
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
 * With `wide`, as a page of
 * wide sections ends (feature-sections.tsx), it is one line: a heading on
 * the left and the ways to start on the right, the docs guide and the
 * related features quiet under them.
 */
export function Closing({
  slug,
  docs,
  wide = false,
  connectAgent = false,
}: {
  slug?: FeatureSlug;
  docs?: FeatureStoryContent["docs"];
  wide?: boolean;
  connectAgent?: boolean;
}) {
  if (wide && docs) {
    return (
      <section
        aria-labelledby="closing-label"
        className="border-border-primary border-t px-6 py-14 md:py-24"
      >
        <div className="mx-auto max-w-6xl">
          <div className="flex flex-col gap-8 lg:flex-row lg:items-center lg:justify-between">
            <h2 id="closing-label" className={SECTION_TITLE}>
              {connectAgent ? "Ask about your project." : "Try it on your app."}
            </h2>
            {connectAgent ? (
              <ConnectAgentLink placement="feature" prominent />
            ) : (
              <StartButtons placement="feature" start />
            )}
          </div>
          <div className="mt-10 flex flex-col gap-3 text-sm leading-6 sm:flex-row sm:items-center sm:justify-between md:mt-14">
            <p>
              <QuietLink href={docs.href}>In the docs: {docs.title}</QuietLink>
            </p>
            {slug && <Related slug={slug} className="justify-start" />}
          </div>
        </div>
      </section>
    );
  }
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
            {connectAgent ? (
              <ConnectAgentLink placement="feature" prominent />
            ) : (
              <StartButtons placement="feature" />
            )}
            <p className="text-sm leading-6">
              <QuietLink href={docs.href}>In the docs: {docs.title}</QuietLink>
            </p>
          </>
        )}
        {slug && <Related slug={slug} />}
      </div>
    </section>
  );
}

/**
 * What every feature page shares around its own parts: the light, the
 * header, its name and title (with the Planned tag where it is not built),
 * then its parts, the closing band, and the footer.
 */
export function FeatureFrame({
  slug,
  docs,
  wide = false,
  connectAgent = false,
  children,
}: {
  slug: FeatureSlug;
  docs?: FeatureStoryContent["docs"];
  /** The closing as one line, for a page of wide sections. */
  wide?: boolean;
  /** Offer an MCP connection for an existing project instead of app setup. */
  connectAgent?: boolean;
  children: ReactNode;
}) {
  const feature = featureOf(slug);
  return (
    <>
      <TopLight />
      <SiteHeader current={slug} />
      <main>
        <TitleBlock
          name={feature.name}
          title={feature.title}
          planned={feature.status === "planned"}
          inV4={feature.inV4}
        />
        {feature.status === "planned" && feature.inV4 && <V4Note slug={slug} name={feature.name} />}

        {children}

        {feature.status === "planned" && (
          <FeatureRequest slug={slug} name={feature.name} inV4={feature.inV4} />
        )}

        <Closing slug={slug} docs={docs} wide={wide} connectAgent={connectAgent} />
      </main>
      <SiteFooter />
    </>
  );
}

/**
 * A built feature's page (AGENTS.md): the title block; the story, played
 * once, with its picture and up to two more asks; the optional parts it
 * earns, Under the hood and Coming next; and the closing band.
 */
export function FeatureStoryPage({
  slug,
  content,
}: {
  slug: FeatureSlug;
  content: FeatureStoryContent;
}) {
  const { hood } = content;
  return (
    <FeatureFrame slug={slug} docs={content.docs}>
      <section
        id="story"
        aria-labelledby="story-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-12 md:pt-12 md:pb-16"
      >
        <div className="mx-auto max-w-6xl">
          <StoryRow story={content.story} lead />
          {content.asks && <AlsoAsk asks={content.asks} />}
        </div>
      </section>

      {hood && (
        <Quiet id="under-the-hood" label="Under the hood" aside={hood.line}>
          {hood.artifact}
        </Quiet>
      )}

      {content.next && <ComingNext items={content.next} />}
    </FeatureFrame>
  );
}

/**
 * The asks beside the page's own, under a quiet label: each as a person
 * types it over its one-line outcome, two side by side from a tablet up, one
 * alone at a reading width.
 */
function AlsoAsk({ asks }: { asks: NonNullable<FeatureStoryContent["asks"]> }) {
  const pair = asks.length > 1;
  return (
    <div className="mt-16 md:mt-20">
      <h3 className="font-mono text-text-muted text-xs leading-4">Also ask</h3>
      <ul
        className={`mt-4 grid border-border-primary border-t ${
          pair ? "md:grid-cols-2 md:gap-x-14 md:border-b" : "max-w-3xl"
        }`}
      >
        {asks.map(({ ask, outcome, runs }) => (
          <li
            key={ask}
            className={`flex flex-col gap-2 border-border-primary border-b py-5 ${pair ? "md:border-b-0" : ""}`}
          >
            <Ask ask={ask} />
            <p className="text-pretty pl-[calc(1ch+0.75rem)] text-sm text-text-secondary leading-6">
              <Unbroken text={outcome} />
            </p>
            {runs && runs.length > 0 && (
              <RunsFold runs={runs} className="mt-1 pl-[calc(1ch+0.75rem)]" />
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** What comes next, a line each tagged Planned, under a quiet label. */
function ComingNext({ items }: { items: readonly string[] }) {
  return (
    <Quiet id="coming-next" label="Coming next">
      <ul className="max-w-3xl border-border-primary border-b">
        {items.map((item) => (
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
  );
}

/**
 * The page of a feature that is not built (platform.ts' `status`), short and
 * plain: its title block with the Planned tag; Where it stands, one window
 * beside its line; Until it ships, the links to what works now; and the
 * related features on one quiet line. No story, asks or ways to start:
 * nothing of it can be shown or set up yet.
 */
export function FeaturePlannedPage({
  slug,
  content,
}: {
  slug: FeatureSlug;
  content: FeaturePlannedContent;
}) {
  return (
    <FeatureFrame slug={slug}>
      <Quiet id="where-it-stands" label="Where it stands" aside={content.standing.line}>
        {content.standing.artifact}
      </Quiet>

      <Quiet id="until-it-ships" label="Until it ships">
        <LinkRows rows={content.meanwhile} />
      </Quiet>
    </FeatureFrame>
  );
}
