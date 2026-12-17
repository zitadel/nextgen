import type { ReactNode } from "react";
import { links } from "./links";
import { CLASSIC, PRODUCT } from "./message";
import { CARD } from "./stills";

// The pieces that show Zitadel's two products side by side: who this
// product is for, the two products as a choice, and the way back for
// Classic's customers. The front page and the product pages share them, so
// the two products are described the same way everywhere.

const LINK =
  "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary";

const FILLED =
  "inline-flex h-11 items-center self-start rounded-lg bg-text-primary px-5 font-semibold text-background text-sm transition-colors hover:opacity-85";
const OUTLINED =
  "inline-flex h-11 items-center self-start rounded-lg border border-window-border bg-tint/[0.03] px-5 font-semibold text-sm text-text-primary transition-colors hover:bg-tint/[0.07]";

/** The checklist's tick, in the brand's orange. */
function Tick() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      fill="none"
      className="mt-1 size-4 shrink-0 text-brand"
    >
      <path
        d="M3 8.5l3 3 7-7"
        stroke="currentColor"
        strokeWidth="1.75"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

// Who this product is for, in the reader's words: an agent-native team
// recognizes itself; everyone else gets a friendly way to Classic.
const FOR_YOU = [
  "Your team builds with coding agents every day.",
  "You would rather review a diff than click through a console.",
  'You want to ask "why did this sign-in fail?" and get an answer.',
  "You are starting a new app, or rebuilding one.",
];

/** Who it is for: a checklist an agent-native team recognizes itself in. */
export function ForYou() {
  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-text-muted leading-6">{PRODUCT} is for you if</p>
      <ul className="flex flex-col gap-3">
        {FOR_YOU.map((reason) => (
          <li key={reason} className={`${CARD} flex items-start gap-3 px-5 py-4 text-text-primary`}>
            <Tick />
            <span className="leading-6">{reason}</span>
          </li>
        ))}
      </ul>
      <p className="mt-2 text-sm text-text-secondary leading-6">
        Not working this way yet?{" "}
        <a href={links.classic} className={LINK}>
          {CLASSIC}
        </a>{" "}
        is the proven path.
      </p>
    </div>
  );
}

/** One product as a choice: its name, a tag, who it fits, what it has, the way in. */
function ProductCard({
  name,
  tag,
  fit,
  points,
  action,
  lead = false,
}: {
  name: string;
  tag: string;
  fit: string;
  points: readonly string[];
  action: ReactNode;
  lead?: boolean;
}) {
  return (
    <div
      className={`${CARD} flex flex-col gap-5 p-6 md:p-8 ${lead ? "border-t-2 border-t-brand" : ""}`}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h3 className="font-heading text-2xl text-text-primary leading-8 tracking-[-0.01em]">
          {name}
        </h3>
        <span className="rounded-full border border-window-border px-2.5 font-mono text-[0.6875rem] text-text-secondary uppercase leading-5 tracking-[0.04em]">
          {tag}
        </span>
      </div>
      <p className="text-pretty text-text-secondary leading-7">{fit}</p>
      <ul className="flex flex-col gap-2 text-sm text-text-secondary leading-6">
        {points.map((point) => (
          <li key={point} className="flex gap-2">
            <span aria-hidden="true" className="text-text-muted">
              ·
            </span>
            {point}
          </li>
        ))}
      </ul>
      <div className="mt-auto pt-2">{action}</div>
    </div>
  );
}

/** The two products side by side, then the way back for Classic's customers. */
export function TwoProducts() {
  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-4 md:grid-cols-2">
        <ProductCard
          lead
          name={PRODUCT}
          tag="New · for coding agents"
          fit="For teams that work with coding agents, and for new apps. Your agent sets up and changes everything, and you know each change still works."
          points={[
            "Sign-in, social login and enterprise SSO from a prompt",
            "Every change tested and previewed before it goes live",
            "Ask why a user could not sign in, and get the events",
          ]}
          action={
            <a href={links.product} className={FILLED}>
              Explore {PRODUCT}
            </a>
          }
        />
        <ProductCard
          name={CLASSIC}
          tag="Proven in production"
          fit="For teams running identity at scale today, configured through the console and APIs, with the depth of features large customers ask for."
          points={[
            "SAML, OpenID Connect, SCIM and multi-tenant organizations",
            "Zitadel Cloud with a production SLA, or self-hosted",
            "The APIs, console and actions you already know",
          ]}
          action={
            <a href={links.classic} className={OUTLINED}>
              Explore {CLASSIC}
            </a>
          }
        />
      </div>
      <AlreadyOnZitadel />
    </div>
  );
}

/** For Classic's customers: nothing changes, and their links in one row. */
export function AlreadyOnZitadel() {
  return (
    <div className="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl border border-window-border px-5 py-4 text-sm text-text-secondary leading-6">
      <span>Already on Zitadel? Nothing changes for you. {CLASSIC} stays fully supported.</span>
      <span className="flex flex-wrap gap-x-5 gap-y-1">
        <a href={links.classicSignIn} className={LINK}>
          Sign in
        </a>
        <a href={links.classicDocs} className={LINK}>
          {CLASSIC} docs
        </a>
        <a href={links.classicPricing} className={LINK}>
          Pricing
        </a>
        <a href={links.chooseVersion} className={LINK}>
          Compare the two
        </a>
      </span>
    </div>
  );
}

/** A quiet line on a page of this product: the one way to Classic's page. */
export function ClassicDoor({ children }: { children: ReactNode }) {
  return (
    <p className="rounded-xl border border-window-border px-5 py-3 text-sm text-text-secondary leading-6">
      {children}
    </p>
  );
}

export { FILLED, LINK, OUTLINED };
