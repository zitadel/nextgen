import type { CSSProperties, ReactNode } from "react";
import { RunWindow } from "./blocks";
import { Divider } from "./brand/divider";
import footerLight from "./brand/footer-light.webp";
import { HeroFan } from "./brand/hero-fan";
import { NotchedCard } from "./brand/notched-card";
import { Capabilities } from "./capabilities";
import { CommandWords } from "./command-line";
import { dryRunCommand, eventListCommand, rollbackCommand } from "./commands";
import { ConnectAgentLink, StartButtons } from "./cta";
import { links } from "./links";
import { CLASSIC, PRODUCT, SENTENCE } from "./message";
import { featureOf, featurePath } from "./platform";
import { SchemaDiff } from "./schema-diff-frame";
import { Part, Unbroken } from "./sections";
import { historyRun } from "./showcase/runs";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { StartWindow } from "./start-window";
import { Stories } from "./stories";
import { ForYou, TwoProducts } from "./two-products";
import { StructuredData } from "./structured-data";

// The hero promises confidence in what your agent changes: you say how
// sign-in should behave and see each change before it goes live (policy
// tests and deploy's dry run ship today). Concrete asks stay in the start
// window; the title stays still.
const LINE =
  "Describe how sign-in should behave and test it. Before a change goes live, you see what it changes, whether your agent made it or you did. No account needed to start.";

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
    point:
      "See which fields, login steps and policies a deploy would change before you approve it.",
    command: dryRunCommand,
  },
  {
    label: "Audit",
    point:
      "Follow a failed sign-in through its checks, or look up the actor behind a project change.",
    command: eventListCommand,
  },
  {
    label: "Roll back",
    point: "Restore the previous login configuration. People keep their accounts and profile data.",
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

// The front page says your agent can do the auth work and shows how
// (AGENTS.md), in the brand's look (app/brand/), one light a screen: that it
// is open source, the asks it takes and how to start, agent first, over the
// blade fan; how it works, three moments as stills, each an ask over what
// came of it, leading to its feature's page (stories.tsx); the whole
// platform at a glance, a box per group (capabilities.tsx); what stays
// yours as a bento, a change's diff beside the deployment history over
// three notched cards, with the ways on to Releases and Events; and the
// ways to start again over the footer's light, with who it fits today and
// the way to choosing a version. What shipped last is the header's
// Changelog menu's, on every page. The questions about the product as a
// whole are /llms.txt's (message.ts).
export default function Home() {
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
                <span className="text-text-primary">{PRODUCT}</span> · The open-source auth platform
              </p>
              <h1
                id="hero-title"
                style={TITLE_COLORS}
                className="hero-title lg:text-left lg:text-[2.75rem] xl:text-[3.5rem]"
              >
                <span className="display-title">
                  Let your agent change your auth. <br />
                </span>
                <span className="font-heading text-brand tracking-[-0.025em]">
                  Know it still works.
                </span>
              </h1>
              <p className="teaser mt-6 max-w-[34rem] text-pretty text-center text-lg text-text-secondary leading-8 lg:text-left">
                <Unbroken text={LINE} />
              </p>
              <StartButtons placement="hero" className="teaser mt-10 lg:justify-start" />
              <p className="teaser mt-5 text-center text-sm text-text-secondary leading-6 lg:text-left">
                Already have a project? <ConnectAgentLink placement="hero" />
              </p>
            </div>
            {/* The start window on the blade fan, the frameworks at its foot;
                below a laptop the fan's first frame is a soft ground behind
                it. */}
            <div className="relative flex min-w-0 items-center justify-center py-10 lg:min-h-[36rem] lg:py-0">
              <HeroFan className="pointer-events-none absolute top-1/2 left-1/2 -z-10 aspect-[550/448] w-[135%] max-w-none -translate-x-1/2 -translate-y-1/2 opacity-45 lg:opacity-100" />
              <div className="teaser w-full max-w-[31.5rem]">
                <StartWindow placement="hero" />
              </div>
            </div>
          </div>
        </section>

        <Part
          id="for-you"
          title="Your agent already writes your code. Now it runs your auth."
          line={`${PRODUCT} is built for teams where coding agents are part of the team, not an experiment.`}
          split
          wide
          divider={<Divider number="01" tag="Who it is for" shape="blade" />}
        >
          <ForYou />
        </Part>

        <Part
          id="two-products"
          title="Starting something new, or running identity at scale?"
          line="Zitadel has two products. Both are open source, built by the same team, and run in our cloud or on your servers."
          wide
          divider={<Divider number="02" tag="Two products" shape="sphere" />}
        >
          <TwoProducts />
        </Part>

        <Part
          id="how-it-works"
          title="You ask. Your agent does the work."
          line="Your coding agent can add a login to your app and open the configuration diff for review. A connected agent can also look up what happened in a running project."
          wide
          divider={<Divider number="03" tag="How it works" shape="slats" />}
        >
          <Stories />
        </Part>

        <Part
          id="what-you-get"
          // Each "your" stays with its noun, so no line ends on one.
          title={"Auth for your\u00a0users, your\u00a0customers and your\u00a0apps."}
          wide
          divider={<Divider number="04" tag="What you get" shape="slats" />}
        >
          <Capabilities />
        </Part>

        <Part
          id="in-charge"
          title="Know a change works before it ships."
          wide
          divider={<Divider number="05" tag="You stay in charge" shape="rosette" />}
        >
          {/* A bento: across the top, on the section's one light, a change
              as the diff you read (the company asked at sign-up) beside the
              recorded deployment history that lists it, side by side where
              both fit a row, else one over the other; under them the three
              points as notched cards, each over the command behind it: a
              row of three from a laptop up, on a tablet two over the last
              one wide. */}
          {/* One column on a phone that may shrink below the history's
              table, which then scrolls inside its window. */}
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
            <div className="brand-stage brand-noise rounded-[1.25rem] px-4 py-8 sm:px-8 md:col-span-2 md:py-12 lg:col-span-3">
              <div className="mx-auto grid w-full min-w-0 max-w-[44rem] grid-cols-1 gap-4 xl:max-w-none xl:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] xl:gap-6">
                <SchemaDiff small />
                <RunWindow run={historyRun} placement="decide" />
              </div>
            </div>
            {DECIDE.map(({ label, point, command }, index) => (
              <NotchedCard
                key={label}
                label={label}
                className={index === DECIDE.length - 1 ? "md:col-span-2 lg:col-span-1" : ""}
              >
                {/* The points start on one line under the notches and the
                    commands on one line at the foot, whatever each one's
                    length: a command keeps two lines' room where the
                    longest wraps. */}
                <div className="flex flex-1 flex-col gap-4">
                  <p className="text-pretty text-lg text-text-primary leading-7">{point}</p>
                  {command && (
                    <p className="mt-auto pl-[2ch] -indent-[2ch] font-mono text-[0.6875rem] text-text-primary leading-5 lg:min-h-10">
                      <span aria-hidden="true" className="select-none text-text-muted">
                        ${" "}
                      </span>
                      <CommandWords command={command} />
                    </p>
                  )}
                </div>
              </NotchedCard>
            ))}
          </div>
          <div className="mt-8 flex flex-wrap gap-x-8 gap-y-2">
            <MoreLink href={featurePath("releases")}>See {featureOf("releases").name}</MoreLink>
            <MoreLink href={featurePath("events")}>See {featureOf("events").name}</MoreLink>
          </div>
        </Part>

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
            {/* What the product is, the message house's sentence, the one
                place the page's text says it (message.ts). */}
            <p className="mt-5 max-w-2xl text-balance text-center text-base text-text-secondary leading-7 md:text-lg md:leading-8">
              {SENTENCE}
            </p>
            <StartButtons placement="closing" talk className="mt-9" />
            {/* Who it fits today, as the page on choosing a version says it
                (choose-version/page.tsx), and the way there. */}
            <p className="mt-8 max-w-xl text-balance text-center text-sm text-text-muted leading-6">
              Built for teams that work with coding agents. If your launch requires SAML, SCIM or a
              production SLA today,{" "}
              <a
                href={links.chooseVersion}
                className="text-text-secondary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
              >
                compare it with {CLASSIC}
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
