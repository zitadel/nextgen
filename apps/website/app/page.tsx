import type { CSSProperties, ReactNode } from "react";
import { RunWindow } from "./blocks";
import { Divider } from "./brand/divider";
import footerLight from "./brand/footer-light.webp";
import { HeroFan } from "./brand/hero-fan";
import { NotchedCard } from "./brand/notched-card";
import { Capabilities } from "./capabilities";
import { type Entry, entryPath, readChangelog } from "./changelog/entries";
import { DATE } from "./changelog/entry";
import { CommandWords } from "./command-line";
import { agentAskSubjects, dryRunCommand, eventListCommand, rollbackCommand } from "./commands";
import { StartButtons } from "./cta";
import { worksWith } from "./frameworks";
import { HeroSubject } from "./hero-subject";
import { links } from "./links";
import { SENTENCE } from "./message";
import { featureOf, featurePath } from "./platform";
import { Part, Unbroken } from "./sections";
import { historyRun } from "./showcase/runs";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { StartWindow } from "./start-window";
import { Stories } from "./stories";
import { StructuredData } from "./structured-data";

// The line under the title, from the message house's "Use the agent you
// already have." What Zitadel Next is stays message.ts's sentence.
const LINE =
  "Claude Code, Cursor or Codex set it up with the same commands you can run yourself, and every change is a release you review and can roll back.";

// What stays yours, whatever your agent runs, in the order the section's
// heading names them: each with its notched card's label and what is behind
// it, the command that does it. That it is open source is the hero's to say,
// and the closing band's.
const DECIDE: readonly {
  label: string;
  point: string;
  command?: string;
}[] = [
  {
    label: "Review",
    point: "Every change is a diff you review before it goes live.",
    command: dryRunCommand,
  },
  {
    label: "Audit",
    point: "Every sign-in, change and API request is an event you can ask about.",
    command: eventListCommand,
  },
  {
    label: "Roll back",
    point: "You can roll back to the release before.",
    command: rollbackCommand,
  },
];

// The front page's display titles in the brand's one highlight: white at
// the top, orange at the foot, end to end.
const TITLE_COLORS = {
  "--title-from": "var(--color-brand)",
  "--title-to": "var(--color-brand)",
} as CSSProperties;

/** A quiet link with an arrow, the way on from a section to a page. */
function MoreLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      className="group inline-flex items-center gap-2 text-sm text-text-secondary transition-colors hover:text-text-primary"
    >
      {children}
      <svg
        aria-hidden="true"
        viewBox="0 0 16 16"
        fill="none"
        className="size-4 transition-transform group-hover:translate-x-0.5"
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

/**
 * The changelog's newest entry on one quiet line between hairlines: its
 * title, linking its page, the day it landed, and the way on to the rest.
 * Read when the site builds (changelog/entries.ts), so a new entry reaches
 * the front page with the deploy that brings it.
 */
function Shipped({ entry }: { entry: Entry }) {
  return (
    <section aria-label="Recently shipped" className="px-6 py-4 md:py-6">
      <div className="mx-auto flex max-w-5xl flex-wrap items-baseline gap-x-5 gap-y-1 border-border-primary border-y py-5 text-sm leading-6">
        <span className="font-mono text-text-muted text-xs">Recently shipped</span>
        <a
          href={entryPath(entry.slug)}
          className="min-w-0 text-text-primary underline decoration-transparent underline-offset-4 transition-colors hover:decoration-border-secondary"
        >
          {entry.title}
        </a>
        <time dateTime={entry.date} className="font-mono text-text-muted text-xs">
          {DATE.format(new Date(entry.date))}
        </time>
        <span className="sm:ml-auto">
          <MoreLink href={links.changelog}>See the changelog</MoreLink>
        </span>
      </div>
    </section>
  );
}

// The front page says your agent can do the auth work and shows how
// (AGENTS.md), in the brand's look (app/brand/), one light a screen: that it
// is open source, the asks it takes and how to start, agent first, over the
// blade fan; how it works, three stories of an ask and what came of it beside
// what it changed or found, each leading to its feature's page (stories.tsx);
// the features, a tab per Platform group, each with a window and its page;
// what stays yours as a bento of notched cards, with the ways on to Releases
// and Events; what shipped last, on one line; and the ways to start again
// over the footer's light, with who it fits today and the way to choosing a
// version. The questions about Zitadel Next as a whole are /llms.txt's
// (message.ts).
export default function Home() {
  const newest = readChangelog().entries[0];
  return (
    <>
      <StructuredData />
      <SiteHeader />
      {/* Pulled up under the glass header by its height, so the grain starts
          at the top of the page and reads through the glass. Its own ground,
          so the fan blends with the page's (.hero-fan); the fan is the
          hero's only light. */}
      <main className="brand-noise -mt-16 bg-background pt-16">
        <section
          aria-labelledby="hero-title"
          className="overflow-x-clip px-6 pt-12 pb-16 md:pt-20 lg:pt-24 lg:pb-24"
        >
          {/* The words' column a little wider, so the ways to start keep to
              one row beside the start window at 1440px. */}
          <div className="mx-auto grid max-w-6xl items-center gap-14 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] lg:gap-12">
            <div className="flex min-w-0 flex-col items-center lg:items-start">
              <p className="mb-5 font-mono text-text-muted text-xs leading-4">
                The open-source auth platform
              </p>
              <h1
                id="hero-title"
                style={TITLE_COLORS}
                className="hero-title lg:text-left lg:text-[2.75rem] xl:text-[3.5rem]"
              >
                <span className="display-title">
                  Bring your agent. <br />
                  Ship
                </span>{" "}
                {/* Below a laptop the title is centered, so the word takes a
                    line of its own and the lines above never move. */}
                <br className="lg:hidden" />
                <HeroSubject subjects={agentAskSubjects} />
              </h1>
              <p className="teaser mt-6 max-w-[34rem] text-pretty text-center text-lg text-text-secondary leading-8 lg:text-left">
                <Unbroken text={LINE} />
              </p>
              <StartButtons placement="hero" className="teaser mt-10 lg:justify-start" />
            </div>
            {/* The start window on the blade fan; below a laptop the fan's
                first frame is a soft ground behind it. */}
            <div className="relative flex min-w-0 items-center justify-center py-10 lg:min-h-[36rem] lg:py-0">
              <HeroFan className="pointer-events-none absolute top-1/2 left-1/2 -z-10 aspect-[550/448] w-[135%] max-w-none -translate-x-1/2 -translate-y-1/2 opacity-45 lg:opacity-100" />
              <div className="teaser w-full max-w-[31.5rem]">
                <StartWindow placement="hero" />
                {/* On the page's own ground, so the fan behind never takes
                    the words' contrast. */}
                <p className="mx-auto mt-4 w-fit max-w-full text-balance rounded-lg bg-background/85 px-3 py-1 text-center text-sm text-text-secondary leading-6">
                  {worksWith()}
                </p>
              </div>
            </div>
          </div>
        </section>

        <Part
          id="how-it-works"
          title="You ask. Your agent does the work."
          line="Zitadel is agent-native: every part is something your agent can set up and change."
          centered
          wide
          divider={<Divider number="01" tag="How it works" shape="slats" />}
        >
          <Stories />
        </Part>

        <Part
          id="what-you-get"
          title="Passkeys, SSO, teams, OAuth: what your agent can turn on."
          divider={<Divider number="02" tag="What you get" shape="sphere" />}
        >
          <Capabilities />
        </Part>

        <Part
          id="in-charge"
          title="Review, audit and roll back every change."
          divider={<Divider number="03" tag="You stay in charge" shape="rosette" />}
        >
          {/* A bento: the recorded deployment history across the top on the
              section's one light, wide enough for its table, the three
              points under it as notched cards, each over what is behind it:
              a row of three from a laptop up, on a tablet two over the last
              one wide. */}
          {/* One column on a phone that may shrink below the history's
              table, which then scrolls inside its window. */}
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            <div className="brand-stage brand-noise flex justify-center rounded-[1.25rem] px-4 py-8 sm:px-8 md:col-span-2 md:py-12 lg:col-span-3">
              <div className="w-full min-w-0 max-w-[44rem]">
                <RunWindow run={historyRun} placement="decide" />
              </div>
            </div>
            {DECIDE.map(({ label, point, command }, index) => (
              <NotchedCard
                key={label}
                label={label}
                className={index === DECIDE.length - 1 ? "md:col-span-2 lg:col-span-1" : ""}
              >
                <p className="text-pretty text-lg text-text-primary leading-7">{point}</p>
                {command && (
                  <p className="mt-4 pl-[2ch] -indent-[2ch] font-mono text-[0.6875rem] text-text-primary leading-5">
                    <span aria-hidden="true" className="select-none text-text-muted">
                      ${" "}
                    </span>
                    <CommandWords command={command} />
                  </p>
                )}
              </NotchedCard>
            ))}
          </div>
          <div className="mt-8 flex flex-wrap gap-x-8 gap-y-2">
            <MoreLink href={featurePath("releases")}>See {featureOf("releases").name}</MoreLink>
            <MoreLink href={featurePath("events")}>See {featureOf("events").name}</MoreLink>
          </div>
        </Part>

        {newest && <Shipped entry={newest} />}

        <section
          aria-labelledby="closing-title"
          className="relative isolate overflow-hidden border-border-primary border-t px-6 pt-20 pb-24 md:pt-28 md:pb-32"
        >
          {/* One frame of zitadel/new-website's footer animation
              (Footer_Red.json), its ground keyed out, at the band's edge,
              served from /_next/ like every image here. */}
          <img
            src={footerLight.src}
            width={footerLight.width}
            height={footerLight.height}
            alt=""
            decoding="async"
            loading="lazy"
            className="pointer-events-none absolute top-1/2 right-0 -z-10 h-[125%] w-auto max-w-none -translate-y-1/2 opacity-50 md:opacity-90"
          />
          <div className="mx-auto flex max-w-3xl flex-col items-center">
            <h2
              id="closing-title"
              style={TITLE_COLORS}
              className="text-balance text-center text-3xl leading-tight md:text-5xl"
            >
              {/* Balanced, "Self-host it" and "our cloud" never split, so no
                  line starts on a stray word or ends on one. */}
              <span className="display-title">
                <Unbroken text={"Self-host it or use our cloud."} />
              </span>
            </h2>
            {/* What Zitadel Next is, the message house's sentence, the one
                place the page's text says it (message.ts). */}
            <p className="mt-5 max-w-2xl text-balance text-center text-base text-text-secondary leading-7 md:text-lg md:leading-8">
              {SENTENCE}
            </p>
            <StartButtons placement="closing" talk className="mt-9" />
            {/* Who it fits today, as the page on choosing a version says it
                (choose-version/page.tsx), and the way there. */}
            <p className="mt-8 max-w-xl text-balance text-center text-sm text-text-muted leading-6">
              A fit for an app you build now and launch in a few months. Going live now with an SLA?{" "}
              <a
                href={links.chooseVersion}
                className="text-text-secondary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
              >
                Choose a version
              </a>
              .
            </p>
          </div>
        </section>
      </main>
      <SiteFooter />
    </>
  );
}
