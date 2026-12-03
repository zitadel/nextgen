import { Fragment, type ReactNode } from "react";
import { links } from "./links";

// What the front page and the feature pages (feature-story.tsx)
// are built from: the light, the display title, sections
// under a heading, and lists set off by hairlines.

/** The front page's light over the top of a page: the accent's purple meeting the finish's green. */
export function TopLight() {
  return (
    <div
      aria-hidden="true"
      className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[60rem] bg-[radial-gradient(45%_55%_at_28%_0%,color-mix(in_oklch,var(--color-text-accent)_16%,transparent),transparent),radial-gradient(45%_55%_at_74%_0%,color-mix(in_oklch,var(--color-step-end)_9%,transparent),transparent)]"
    />
  );
}

/** Text with each hyphenated word on one line, so a phone never breaks it at "sign-in". */
export function Unbroken({ text }: { text: string }) {
  return text.split(/(\S*-\S*)/).map((part, index) =>
    part.includes("-") ? (
      // biome-ignore lint/suspicious/noArrayIndexKey: the parts of a fixed text, never reordered
      <span key={index} className="whitespace-nowrap">
        {part}
      </span>
    ) : (
      // biome-ignore lint/suspicious/noArrayIndexKey: the parts of a fixed text, never reordered
      <Fragment key={index}>{part}</Fragment>
    ),
  );
}

/**
 * The tag of a feature that is not built yet (platform.ts' `status`), beside
 * its name: small and quiet, a hairline and the muted ink, never the accent.
 */
export function PlannedTag({ className = "" }: { className?: string }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-full border border-window-border px-1.5 font-sans font-semibold text-[0.625rem] text-text-muted uppercase leading-4 tracking-[0.04em] ${className}`}
    >
      Planned
    </span>
  );
}

/**
 * Prototype B: the tag of a planned feature Zitadel v4 has today
 * (platform.ts' `inV4`), after its Planned tag. As quiet as Planned, with
 * the brand's hairline: it marks a state, so the accent is allowed.
 */
export function V4Tag({ className = "" }: { className?: string }) {
  return (
    <span
      className={`inline-flex shrink-0 items-center whitespace-nowrap rounded-full border border-brand/50 px-1.5 font-sans font-semibold text-[0.625rem] text-text-secondary uppercase leading-4 tracking-[0.04em] ${className}`}
    >
      In v4
    </span>
  );
}

/**
 * Prototype B: the line under a planned feature's title when Zitadel v4 has
 * it today, for whoever needs it in production before it ships here.
 */
export function V4Note({ name }: { name: string }) {
  return (
    <div className="px-6 pt-4">
      <p className="mx-auto max-w-6xl text-pretty text-[0.9375rem] text-text-secondary leading-6">
        <span className="font-medium text-text-primary">Need {name} in production now?</span>{" "}
        Zitadel v4 has it today.{" "}
        <a
          href={links.chooseVersion}
          className="text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
        >
          Compare the versions
        </a>
      </p>
    </div>
  );
}

/** Both tags of a feature, Planned and, where v4 has it, In v4. */
export function FeatureTags({ planned, inV4 }: { planned?: boolean; inV4?: boolean }) {
  if (!planned) {
    return null;
  }
  return (
    <>
      <PlannedTag />
      {inV4 && <V4Tag />}
    </>
  );
}

/**
 * A page's title block: one heading on the page's own left edge, so the
 * title and everything under it read down one line. Its first line is the
 * page's name, as the menu has it, in a quiet ink; under it the claim in the
 * display look. One face and one size: no label over it and no line under
 * it, since what follows says the rest. A claim of several short sentences
 * breaks between them, never inside one, from a tablet up. A feature not
 * built yet gets the Planned tag after its name.
 */
export function TitleBlock({
  name,
  title,
  planned = false,
  inV4 = false,
}: {
  name: string;
  title: string;
  planned?: boolean;
  inV4?: boolean;
}) {
  const sentences = title.match(/[^.?!]+[.?!]+/g)?.map((each) => each.trim()) ?? [title];
  return (
    <section aria-labelledby="page-title" className="px-6 pt-10 pb-2 md:pt-16 md:pb-4">
      <div className="mx-auto flex max-w-6xl flex-col items-start">
        <h1 id="page-title" className="page-title">
          <span className="flex items-center gap-3 text-text-muted">
            {name}
            <span className="flex items-center gap-1.5">
              <FeatureTags planned={planned} inV4={inV4} />
            </span>
          </span>{" "}
          <span className="display-title">
            {sentences.map((sentence, index) => (
              <Fragment key={sentence}>
                {index > 0 && " "}
                <span className={sentences.length > 1 ? "sm:whitespace-nowrap" : undefined}>
                  <Unbroken text={sentence} />
                </span>
              </Fragment>
            ))}
          </span>
        </h1>
      </div>
    </section>
  );
}

// A front-page section's statement: bold, a step under the hero's title and
// the closing band's, so the page reads as a few statements down its left
// edge.
const H2 =
  "text-balance font-heading text-[clamp(1.75rem,3.4vw,2.5rem)] leading-[1.1] tracking-[-0.025em]";

/**
 * A page's section: its heading and line over its content, or from a laptop
 * up, with `split`, beside it; `wide` gives it the showcase's width. The
 * front page sets the brand's `divider` over it (brand/divider.tsx), and may
 * center its heading.
 */
export function Part({
  id,
  title,
  line,
  split = false,
  wide = false,
  divider,
  centered = false,
  children,
}: {
  id: string;
  title: string;
  line?: ReactNode;
  split?: boolean;
  wide?: boolean;
  divider?: ReactNode;
  centered?: boolean;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      aria-labelledby={`${id}-title`}
      className="scroll-mt-20 overflow-x-clip px-6 py-12 md:py-20"
    >
      <div className={`mx-auto ${wide ? "max-w-6xl" : "max-w-5xl"}`}>
        {divider && <div className="mb-10 md:mb-14">{divider}</div>}
        <div
          className={
            split
              ? "grid items-start gap-8 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:gap-14"
              : "flex flex-col gap-8 md:gap-12"
          }
        >
          <header
            className={`flex max-w-3xl flex-col gap-4 ${centered ? "mx-auto items-center text-center" : ""}`}
          >
            <h2 id={`${id}-title`} className={H2}>
              {title}
            </h2>
            {line && (
              <p className="max-w-2xl text-pretty text-lg text-text-secondary leading-8">{line}</p>
            )}
          </header>
          <div className="min-w-0">{children}</div>
        </div>
      </div>
    </section>
  );
}

export type LinkRow = {
  name: string;
  planned?: boolean;
  inV4?: boolean;
  line: string;
  href: string;
};

/**
 * Links set off by hairlines: each a name, with the Planned tag where it is
 * not built, the line of the page it opens, and an arrow.
 */
export function LinkRows({ rows }: { rows: readonly LinkRow[] }) {
  return (
    <ul className="border-border-primary border-b">
      {rows.map(({ name, planned, inV4, line, href }) => (
        <li key={href} className="border-border-primary border-t">
          <a
            href={href}
            className="group grid gap-x-10 gap-y-1 py-5 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)_auto] md:items-center"
          >
            <span className="flex flex-wrap items-center gap-x-2 font-semibold text-text-primary leading-7">
              {name}
              <FeatureTags planned={planned} inV4={inV4} />
            </span>
            <span className="text-text-secondary leading-7 transition-colors group-hover:text-text-primary">
              {line}
            </span>
            <svg
              aria-hidden="true"
              viewBox="0 0 16 16"
              fill="none"
              className="hidden size-4 text-text-muted transition-transform group-hover:translate-x-0.5 group-hover:text-text-primary md:block"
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
        </li>
      ))}
    </ul>
  );
}
