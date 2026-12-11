import type { CSSProperties, ReactNode } from "react";
import { AgentSession } from "./agent-session";
import { Asks } from "./asks";
import { Divider } from "./brand/divider";
import footerLight from "./brand/footer-light.webp";
import { HeroFan } from "./brand/hero-fan";
import { NotchedCard } from "./brand/notched-card";
import { ConnectAgentLink, StartButtons, TalkLink } from "./cta";
import { InControl } from "./in-control";
import { KeywordIndex } from "./keyword-index";
import { links, mcpServer } from "./links";
import { SENTENCE } from "./message";
import {
  FREE,
  PAID,
  PRICING_LINE,
  PRICING_NOTE,
  PRICING_PROMISE,
  PRICING_TITLE,
  type PricePoint,
} from "./pricing";
import { Part, PlannedTag, Unbroken } from "./sections";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";
import { CARD } from "./stills";
import { StructuredData } from "./structured-data";
import { TrustMap } from "./trust-map";

// The hero names the outcome: your agent does the auth work, you keep the
// say. The asks themselves play in the session beside it (session.ts).
const LINE =
  "Ask the agent you already use to add sign-in, connect a customer's Okta or let your users' agents into your API. It tells you who allowed what, and anything risky waits for a person.";

// The front page's display titles in the brand's one highlight: white at
// the top, orange at the foot, end to end.
const TITLE_COLORS = {
  "--title-from": "var(--color-brand)",
  "--title-to": "var(--color-brand)",
} as CSSProperties;

// The MCP clients the hero's agent can be, by name, never a logo
// (AGENTS.md): any MCP client connects the same way.
const CLIENTS = ["Claude", "ChatGPT", "VS Code"] as const;

// What an agent reads instead of this page (section 05), each with what it
// holds. The page tells a person; these give an agent the details. The MCP
// server hands an agent its skills, so they are one card.
const FOR_AGENTS: readonly { name: string; line: string; href: string }[] = [
  {
    name: "MCP server",
    line: "Connect it, and your agent sets up and runs everything on this page, with skills for each task.",
    href: links.connectAgent,
  },
  {
    name: "llms.txt",
    line: "What Zitadel is and does, in plain text, with a link to everything else.",
    href: links.llms,
  },
  {
    name: "Docs",
    line: "Every part, how to set it up and the API, one Markdown page each.",
    href: links.docsLlms,
  },
  {
    name: "pricing.md",
    line: "What is free and what is paid, in words your agent can quote.",
    href: links.pricingMd,
  },
];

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

/** A plan's parts, each its name over what it gives. */
function PricePoints({ points }: { points: readonly PricePoint[] }) {
  return (
    <dl className="flex flex-col gap-4">
      {points.map(({ term, line, planned }) => (
        <div key={term} className="flex flex-col">
          <dt className="flex flex-wrap items-center gap-x-2 font-medium text-text-primary leading-7">
            {term}
            {planned && <PlannedTag />}
          </dt>
          <dd className="text-pretty text-text-secondary leading-7">{line}</dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * Free beside paid (pricing.ts), each a notched card of its parts from the
 * top, the free card's promise at its foot. Under them the note, the way to
 * talk to us, and the same in Markdown for your agent.
 */
function Pricing() {
  return (
    <div className="flex flex-col gap-8">
      <div className="grid gap-4 md:grid-cols-2">
        <NotchedCard label="Free">
          <div className="flex flex-1 flex-col gap-6">
            <PricePoints points={FREE} />
            <p className="mt-auto border-window-border border-t pt-5 font-medium text-text-primary leading-7">
              {PRICING_PROMISE}
            </p>
          </div>
        </NotchedCard>
        <NotchedCard label="Paid">
          <div className="flex flex-1 flex-col">
            <PricePoints points={PAID} />
          </div>
        </NotchedCard>
      </div>
      <div className="flex flex-wrap items-center gap-x-8 gap-y-2">
        <p className="text-sm text-text-secondary leading-6">{PRICING_NOTE}</p>
        <TalkLink
          placement="pricing"
          className="text-sm text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary"
        />
        <MoreLink href={links.pricingMd}>pricing.md, for your agent</MoreLink>
      </div>
    </div>
  );
}

/** What your agent reads: a card per source, the whole card its link. */
function ForYourAgent() {
  return (
    <div className="flex flex-col gap-6">
      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {FOR_AGENTS.map(({ name, line, href }) => (
          <li key={name} className="flex">
            <a
              href={href}
              className={`${CARD} group flex w-full flex-col gap-2 px-5 py-5 transition-colors hover:bg-tint/[0.04] focus-visible:bg-tint/[0.04]`}
            >
              <span className="font-mono text-sm text-text-primary leading-6">{name}</span>
              <span className="text-pretty text-sm text-text-secondary leading-6">{line}</span>
            </a>
          </li>
        ))}
      </ul>
      {/* The server's address, as the docs' connection guide gives it, for a
          person setting up the connection by hand. */}
      <p className="text-sm text-text-secondary leading-6">
        The MCP server is{" "}
        <code className="rounded bg-tint/[0.06] px-1.5 py-0.5 font-mono text-text-primary text-xs">
          {mcpServer}
        </code>
        . It works with Claude, ChatGPT, VS Code and other MCP clients.
      </p>
    </div>
  );
}

// The front page tells a person what Zitadel is and why, fast, and hands
// their agent the details (AGENTS.md): the hero, its promise beside the
// agent session playing the five asks on the blade fan; the five asks, each
// at the moment it worked; where a person steps in, each done; everything
// in one project, the map of trust over every part's keywords; free beside
// paid; what your agent reads; and the ways to start again over the
// footer's light.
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
          {/* The words' column wide enough for the title's first sentence on
              one line from a laptop up, beside the session. */}
          <div className="mx-auto grid max-w-6xl items-center gap-14 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)] lg:gap-12">
            <div className="flex min-w-0 flex-col items-center lg:items-start">
              <p className="mb-5 font-mono text-text-muted text-xs leading-4">
                The open-source auth platform
              </p>
              <h1
                id="hero-title"
                style={TITLE_COLORS}
                className="hero-title lg:text-left lg:text-[2.5rem] xl:text-[3.25rem]"
              >
                <span className="display-title">
                  Your agent ships the auth. <br />
                </span>
                <span className="font-heading text-brand tracking-[-0.025em]">
                  You keep control.
                </span>
              </h1>
              <p className="teaser mt-6 max-w-[34rem] text-pretty text-center text-lg text-text-secondary leading-8 lg:text-left">
                <Unbroken text={LINE} />
              </p>
              <StartButtons placement="hero" className="teaser mt-10 lg:justify-start" />
              {/* The way for an existing project. No other product named
                  (the founder, 2026-12-11). */}
              <p className="teaser mt-5 max-w-[34rem] text-balance text-center text-sm text-text-secondary leading-6 lg:text-left">
                Already have a project? <ConnectAgentLink placement="hero" />
              </p>
            </div>
            {/* The agent session on the blade fan; below a laptop the fan's
                first frame is a soft ground behind it. */}
            <div className="relative flex min-w-0 items-center justify-center py-10 lg:min-h-[36rem] lg:py-0">
              <HeroFan className="pointer-events-none absolute top-1/2 left-1/2 -z-10 aspect-[550/448] w-[135%] max-w-none -translate-x-1/2 -translate-y-1/2 opacity-45 lg:opacity-100" />
              <div className="teaser w-full max-w-[31.5rem]">
                <AgentSession />
              </div>
            </div>
          </div>
          {/* The agents it works with, as words in a quiet row. */}
          <p className="teaser mx-auto mt-16 flex max-w-6xl flex-wrap items-baseline justify-center gap-x-6 gap-y-2 text-center text-sm text-text-muted leading-6 lg:mt-12 lg:justify-start">
            <span>Works with your agent in</span>
            {CLIENTS.map((client) => (
              <span key={client} className="font-heading text-base text-text-secondary">
                {client}
              </span>
            ))}
            <span>and any other MCP client</span>
          </p>
        </section>

        <Part
          id="asks"
          title="Five jobs, one ask each."
          line="Type them to the agent you already use. Each picture is the moment it worked."
          wide
          divider={<Divider number="01" tag="Ask your agent" shape="sphere" />}
        >
          <Asks />
        </Part>

        <Part
          id="in-control"
          title="A person steps in only where it matters."
          line="Your agent does the work. People approve what is risky, take back what they allowed and undo the last change, each on the record."
          wide
          divider={<Divider number="02" tag="You stay in control" shape="blade" />}
        >
          <InControl />
        </Part>

        <Part
          id="what-zitadel-does"
          title="Your users, your customers and their agents, in one project."
          line="Your customers' Okta or Entra ID connect to it, your apps and agents sign in through it, and your agent runs it over MCP."
          wide
          divider={<Divider number="03" tag="What Zitadel does" shape="slats" />}
        >
          <div className="flex flex-col gap-14 md:gap-20">
            <TrustMap />
            <div className="flex flex-col gap-8">
              <KeywordIndex />
              <MoreLink href={links.docs}>How each part works, in the docs</MoreLink>
            </div>
          </div>
        </Part>

        <Part
          id="pricing"
          title={PRICING_TITLE}
          line={PRICING_LINE}
          wide
          divider={<Divider number="04" tag="Pricing" shape="rosette" />}
        >
          <Pricing />
        </Part>

        <Part
          id="for-your-agent"
          title="You read this page. Your agent reads these."
          line="Everything Zitadel does, how to do it and what it costs, written for your agent."
          wide
          divider={<Divider number="05" tag="For your agent" shape="sphere" />}
        >
          <ForYourAgent />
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
              {/* Balanced, "one ask" never split, so no line starts on a
                  stray word or ends on one. */}
              <span className="display-title">
                <Unbroken text={"Start with one ask."} />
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
              Building a new app? Try the Next preview. If your launch requires SAML, SCIM or a
              production SLA,{" "}
              <a
                href={links.chooseVersion}
                className="text-text-secondary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-primary"
              >
                compare Next with Zitadel v4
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
