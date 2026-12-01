import type { ReactNode } from "react";

// The heading of a section and of the closing line: a bold statement in the
// title's face, at the page title's size from a laptop up.
export const SECTION_TITLE =
  "text-balance font-heading text-[clamp(1.875rem,3.8vw,3rem)] text-text-primary leading-[1.08] tracking-[-0.025em]";

// A section's one sentence, beside or under its statement.
const SECTION_LINE = "max-w-md text-pretty text-lg text-text-secondary leading-8";

/** A section's room above and below: a statement a screen; less above the page's first, `lead`. */
function sectionSpace(lead: boolean): string {
  return `scroll-mt-20 overflow-x-clip px-6 pb-16 md:pb-28 ${lead ? "pt-10 md:pt-16" : "pt-16 md:pt-28"}`;
}

/**
 * A section of a feature page told in parts (user-management): one
 * statement a screen, with room above and below. The statement stands on the
 * left and its one sentence on the right, level with the statement's last
 * line; its pictures come under both at the page's full width. On a phone
 * the sentence comes under the statement. The page's first section, `lead`,
 * stands closer to the title block, so its pictures start on the first
 * screen.
 */
export function FeatureSection({
  id,
  title,
  line,
  lead = false,
  children,
}: {
  id: string;
  title: string;
  line?: string;
  lead?: boolean;
  children: ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={sectionSpace(lead)}>
      <div className="mx-auto max-w-6xl">
        <header className="grid gap-x-16 gap-y-4 lg:grid-cols-2 lg:items-end">
          <h2 id={`${id}-title`} className={`max-w-xl ${SECTION_TITLE}`}>
            {title}
          </h2>
          {line && <p className={SECTION_LINE}>{line}</p>}
        </header>
        <div className="mt-12 md:mt-16">{children}</div>
      </div>
    </section>
  );
}

/** A way on from a section or a point: a page of the site, by its name. */
export type More = { href: string; label: string };

/** A quiet link with an arrow, under a section's words or a point. */
function MoreLink({ href, label }: More) {
  return (
    <a
      href={href}
      className="group inline-flex w-fit items-center gap-1.5 text-sm text-text-secondary leading-6 transition-colors hover:text-text-primary"
    >
      {label}
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="none"
        className="size-3.5 transition-transform group-hover:translate-x-0.5"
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

/** A point: a bold lead and one sentence, the page's caption, and where it has one a way on. */
export type Point = { lead: string; line: string; more?: More };

/**
 * A section with its picture beside its words, from a laptop up: the
 * statement, its sentence and, where it has them, a few points as rows set
 * off by hairlines, on the left or with `flip` on the right; the picture
 * stands free on the other side, with no frame around it. On a phone the
 * words come first. `more` is a way on under the words, as a group's
 * lead links a statement's feature in another group.
 */
export function SplitSection({
  id,
  title,
  line,
  points,
  more,
  flip = false,
  lead = false,
  children,
}: {
  id: string;
  title: string;
  line: string;
  points?: readonly Point[];
  more?: More;
  flip?: boolean;
  lead?: boolean;
  children: ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={sectionSpace(lead)}>
      <div className="mx-auto grid max-w-6xl items-center gap-x-20 gap-y-12 lg:grid-cols-2">
        <div className={flip ? "lg:order-2" : ""}>
          <h2 id={`${id}-title`} className={`max-w-xl ${SECTION_TITLE}`}>
            {title}
          </h2>
          <p className={`mt-5 ${SECTION_LINE}`}>{line}</p>
          {points && (
            <ul className="mt-8 max-w-md border-border-primary border-t">
              {points.map((point) => (
                <li
                  key={point.lead}
                  className="border-border-primary border-b py-3.5 text-pretty text-[0.9375rem] text-text-secondary leading-6"
                >
                  <strong className="font-medium text-text-primary">{point.lead}</strong>{" "}
                  {point.line}
                </li>
              ))}
            </ul>
          )}
          {more && (
            <p className="mt-8">
              <MoreLink {...more} />
            </p>
          )}
        </div>
        <div className="min-w-0">{children}</div>
      </div>
    </section>
  );
}

/**
 * Points with no picture, three across from a laptop up, each under a
 * hairline: for what a page has to say and no picture would add to. With
 * `mono`, the leads are names in code type, such as files.
 */
export function Points({ items, mono = false }: { items: readonly Point[]; mono?: boolean }) {
  return (
    <ul className="grid gap-x-10 gap-y-8 sm:grid-cols-2 lg:grid-cols-3">
      {items.map((item) => (
        <li key={item.lead} className="border-border-primary border-t pt-5">
          <p
            className={`text-text-primary leading-6 ${mono ? "font-mono text-sm" : "font-medium"}`}
          >
            {item.lead}
          </p>
          <p className="mt-2 text-pretty text-[0.9375rem] text-text-secondary leading-6">
            {item.line}
          </p>
          {item.more && (
            <p className="mt-3">
              <MoreLink {...item.more} />
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}

/**
 * A section as a band of the brand's light: its statement and sentence
 * centred over one picture, on orange light falling to the ground, with the
 * grain. One a page at most, for the statement that matters most.
 */
export function BandSection({
  id,
  title,
  line,
  lead = false,
  children,
}: {
  id: string;
  title: string;
  line: string;
  lead?: boolean;
  children: ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={sectionSpace(lead)}>
      <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 pt-14 md:px-16 md:pt-20">
        <header className="mx-auto flex max-w-2xl flex-col items-center gap-5 text-center">
          <h2 id={`${id}-title`} className={SECTION_TITLE}>
            {title}
          </h2>
          <p className={`${SECTION_LINE} max-w-xl`}>{line}</p>
        </header>
        <div className="mx-auto mt-12 max-w-3xl md:mt-16">{children}</div>
      </div>
    </section>
  );
}

const COLUMNS = {
  "1": "",
  "2-1": "lg:grid-cols-[2fr_1fr]",
  "1-1": "md:grid-cols-2",
  "1-1-1": "md:grid-cols-3",
} as const;

/**
 * A section's pictures: tiles side by side from a tablet or a laptop up,
 * their frames sharing one hairline, one under another on a phone.
 */
export function Tiles({
  columns,
  children,
}: {
  columns: keyof typeof COLUMNS;
  children: ReactNode;
}) {
  return <div className={`grid gap-y-10 ${COLUMNS[columns]}`}>{children}</div>;
}

/**
 * A tile: a still of the real thing in a plain hairline frame of one
 * height, and under it a caption in one size, its lead in the primary ink
 * and one sentence in the secondary. With `cut`, the picture stands on the
 * frame's foot and fades into it, so a long file or a tall screen shows
 * only its top.
 */
export function Tile({
  lead,
  line,
  cut = false,
  top = false,
  bare = false,
  children,
}: {
  lead: string;
  line: string;
  cut?: boolean;
  /**
   * The picture whole, from the frame's top, in a frame of one height from
   * a tablet up: for pictures of several heights that should start on one
   * line and whose frames should end on one.
   */
  top?: boolean;
  /** The picture alone over its caption, with no frame: for one that has a frame of its own. */
  bare?: boolean;
  children: ReactNode;
}) {
  const caption = (
    <figcaption className="mt-5 max-w-sm text-pretty pr-6 text-[0.9375rem] text-text-secondary leading-6">
      <strong className="font-medium text-text-primary">{lead}</strong> {line}
    </figcaption>
  );
  if (bare) {
    return (
      <figure className="flex min-w-0 flex-col md:pr-8">
        {children}
        {caption}
      </figure>
    );
  }
  return (
    <figure className="flex min-w-0 flex-col md:not-first:-ml-px">
      <div
        className={`flex overflow-hidden border border-border-primary ${
          cut ? "h-80" : top ? "min-h-60 md:h-[25rem]" : "min-h-60 md:min-h-80"
        }`}
      >
        {/* The fade is the picture's, so the frame's own edge stays whole. */}
        <div
          className={`flex min-w-0 flex-1 px-6 pt-8 sm:px-10 sm:pt-10 ${
            cut
              ? "items-start [mask-image:linear-gradient(to_bottom,black_70%,transparent)]"
              : `pb-8 sm:pb-10 ${top ? "items-start" : "items-center"}`
          }`}
        >
          <div className="mx-auto w-full min-w-0">{children}</div>
        </div>
      </div>
      {caption}
    </figure>
  );
}
