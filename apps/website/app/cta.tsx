"use client";

import { type Placement, trackEvent } from "./analytics";
import { agentPrompt } from "./commands";
import { CheckIcon, CopyIcon, useCopy } from "./copy-button";
import { links } from "./links";

const BUTTON =
  "group inline-flex h-11 items-center gap-2 rounded-lg px-5 font-semibold text-sm transition-colors";
const FILLED = "bg-text-primary text-background hover:opacity-85";
const OUTLINED =
  "border border-window-border bg-tint/[0.03] text-text-primary hover:bg-tint/[0.07]";

function Arrow() {
  return (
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
  );
}

// A way on as a quiet link at a button's height, beside the buttons.
const QUIET =
  "group inline-flex h-11 items-center gap-2 px-1 font-semibold text-sm text-text-secondary transition-colors hover:text-text-primary";

/** Connect an agent to an existing project, without starting app setup. */
export function ConnectAgentLink({
  placement,
  prominent = false,
}: {
  placement: Placement;
  prominent?: boolean;
}) {
  return (
    <a
      href={links.connectAgent}
      onClick={() => trackEvent("clicked_link", { target: "connect_agent", placement })}
      className={
        prominent
          ? `${BUTTON} ${FILLED}`
          : "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:text-text-accent"
      }
    >
      Connect your agent
      {prominent && <Arrow />}
    </a>
  );
}

/**
 * Copies the prompt that has your agent set Zitadel up (commands.ts), and
 * says so in place: both words hold the button's width, so the row never
 * moves. A copy reports `copied_command` as `agent_prompt`.
 */
function CopyPromptButton({ placement }: { placement: Placement }) {
  const { copied, copy } = useCopy(agentPrompt, { snippet: "agent_prompt", placement });
  return (
    <>
      <button type="button" onClick={copy} title={agentPrompt} className={`${BUTTON} ${OUTLINED}`}>
        {copied ? <CheckIcon /> : <CopyIcon className="size-4" />}
        <span className="grid">
          <span className={`[grid-area:1/1] ${copied ? "invisible" : ""}`}>
            Copy prompt for your agent
          </span>
          <span aria-hidden="true" className={`[grid-area:1/1] ${copied ? "" : "invisible"}`}>
            Copied
          </span>
        </span>
      </button>
      <span role="status" className="sr-only">
        {copied ? "Copied" : ""}
      </span>
    </>
  );
}

/**
 * The ways to start, in the front page's hero and closing band and at the
 * foot of a feature page: the cloud's sign-up, the prompt for your agent to
 * copy, and, quieter, running it yourself from the docs' quickstart; with `talk`,
 * a quiet link to talk to us. Two buttons, the rest links. A click reports
 * `clicked_link` with `placement` (analytics.ts): page views cannot say which
 * button sent a visitor on, and the sign-up and the contact page are other
 * apps.
 */
export function StartButtons({
  placement,
  talk = false,
  start = false,
  className = "",
}: {
  placement: Placement;
  talk?: boolean;
  /** Set at the start of the line, not centered. */
  start?: boolean;
  className?: string;
}) {
  return (
    <div
      className={`flex flex-wrap items-center gap-x-3 gap-y-2 ${start ? "justify-start" : "justify-center"} ${className}`}
    >
      <a
        href={links.signUp}
        onClick={() => trackEvent("clicked_link", { target: "sign_up", placement })}
        className={`${BUTTON} ${FILLED}`}
      >
        Start in our cloud
        <Arrow />
      </a>
      <CopyPromptButton placement={placement} />
      <a
        href={links.quickstart}
        onClick={() => trackEvent("clicked_link", { target: "quickstart", placement })}
        className={QUIET}
      >
        Run it yourself
        <Arrow />
      </a>
      {talk && (
        <a
          href={links.contact}
          onClick={() => trackEvent("clicked_link", { target: "contact", placement })}
          className={QUIET}
        >
          Talk to us
        </a>
      )}
    </div>
  );
}

/**
 * The link to talk to us, plain, as a list of links sets it (the footer's):
 * a click reports `clicked_link` to `contact` with `placement`, as the
 * closing band's does.
 */
export function TalkLink({ placement, className }: { placement: Placement; className: string }) {
  return (
    <a
      href={links.contact}
      onClick={() => trackEvent("clicked_link", { target: "contact", placement })}
      className={className}
    >
      Talk to us
    </a>
  );
}

/**
 * The header's Sign in, a quiet link to the console's sign-in beside Get
 * started. A Zitadel v4 customer who follows it finds v4's own sign-in under
 * the widget (apps/cloud-console's SignInNote).
 */
export function SignInLink() {
  return (
    <a
      href={links.signIn}
      onClick={() => trackEvent("clicked_link", { target: "sign_in", placement: "header" })}
      className="inline-flex h-9 shrink-0 items-center rounded-xl px-2.5 font-semibold text-sm text-text-secondary transition-colors hover:text-text-primary max-sm:hidden"
    >
      Sign in
    </a>
  );
}

/**
 * The header's one primary button, to the cloud's sign-up, filled, at the
 * bar's height: most people expect an account first, and the console's first
 * screen then offers the agent's prompt and the CLI. A click reports
 * `clicked_link`: the console's page views cannot say that the header sent
 * the visitor.
 */
export function GetStartedButton() {
  return (
    <a
      href={links.signUp}
      onClick={() => trackEvent("clicked_link", { target: "sign_up", placement: "header" })}
      className="ml-1 inline-flex h-9 shrink-0 items-center rounded-xl bg-text-primary px-3 font-semibold text-background text-sm transition-opacity hover:opacity-85 sm:px-3.5"
    >
      Get started
    </a>
  );
}

/**
 * A Planned page's request line (feature-story.tsx' FeatureFrame), over its
 * closing: what people ask for decides what ships next, so the page asks.
 * It opens zitadel.com's contact page with the feature named; a click reports
 * `clicked_link` to `feature_request`.
 */
export function FeatureRequest({
  slug,
  name,
  inV4 = false,
}: {
  slug: string;
  name: string;
  /** Prototype B: Zitadel v4 has it today, so the line says where. */
  inV4?: boolean;
}) {
  return (
    <section aria-label={`Request ${name}`} className="px-6 pb-14 md:pb-20">
      <div className="mx-auto flex max-w-6xl flex-col gap-4 rounded-xl border border-window-border bg-tint/[0.03] p-6 sm:flex-row sm:items-center sm:justify-between md:p-8">
        <p className="max-w-2xl text-pretty text-[0.9375rem] text-text-secondary leading-6">
          <strong className="font-medium text-text-primary">Need {name}?</strong> We ship new
          features fast, without promising dates, so you can start building on Zitadel today. What
          people ask for decides what comes next: tell us what you would use it for.
          {inV4 && (
            <>
              {" "}
              Need it in production now? Zitadel v4 has it today: <V4Links slug={slug} />.
            </>
          )}
        </p>
        <a
          href={`${links.contact}?feature=${encodeURIComponent(slug)}`}
          onClick={() =>
            trackEvent("clicked_link", {
              target: "feature_request",
              placement: "planned",
              feature: slug,
            })
          }
          className={`${BUTTON} ${OUTLINED} shrink-0 self-start sm:self-auto`}
        >
          Tell us you need it
          <Arrow />
        </a>
      </div>
    </section>
  );
}

const V4_LINK =
  "text-text-primary underline decoration-border-secondary underline-offset-4 transition-colors hover:decoration-text-primary";

/**
 * Prototype B: the two ways to Zitadel v4 from a planned feature it has
 * today: straight to v4's registration, or the comparison first. A click on
 * the first reports `clicked_link` to `v4_register`, with the feature.
 */
function V4Links({ slug }: { slug: string }) {
  return (
    <>
      <a
        href={links.v4Register}
        onClick={() =>
          trackEvent("clicked_link", { target: "v4_register", placement: "planned", feature: slug })
        }
        className={V4_LINK}
      >
        start with Zitadel v4
      </a>{" "}
      or{" "}
      <a href={links.chooseVersion} className={V4_LINK}>
        compare the versions
      </a>
    </>
  );
}

/**
 * Prototype B: the line under a planned feature's title when Zitadel v4 has
 * it today (platform.ts' `inV4`), for whoever needs it in production before
 * it ships here.
 */
export function V4Note({ slug, name }: { slug: string; name: string }) {
  return (
    <div className="px-6 pt-4">
      <p className="mx-auto max-w-6xl text-pretty text-[0.9375rem] text-text-secondary leading-6">
        <span className="font-medium text-text-primary">Need {name} in production now?</span>{" "}
        Zitadel v4 has it today: <V4Links slug={slug} />.
      </p>
    </div>
  );
}
