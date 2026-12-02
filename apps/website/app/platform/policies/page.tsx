import { type CSSProperties, Fragment } from "react";
import { FeatureSection, Points, SECTION_TITLE, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { PASSWORD_CASES, PASSWORD_POLICY, POLICY_CASES_FILE, SIGN_UP_POLICY } from "../../hoods";
import { featureOf, featurePath } from "../../platform";
import { policyTestRuns } from "../../showcase/runs";
import { CARD, RowsStill, TerminalStill } from "../../stills";

export const metadata = featureMetadata("policies");

// The page says how a policy works and what one can decide, as the founder
// asked after a first version opened on a file and confused (2026-12-01:
// "Should we not highlight how policies work and what they can do?"). They
// asked for the page when the rules sat at the foot of Sign-in methods.
// In order: how a policy works, the page's one light, as a check on a
// line: what is asked, your policy, the decision, drawn from the recorded
// cases and what the recorded run decided for each (hoods.tsx,
// showcase/runs.ts); what a policy can decide today, a card per operation
// with its settings; testing a rule before it applies, the cases' file
// beside the recorded `policy test`, passing and then failing once the
// minimum was lowered; and how a rule ships.
// What backs the words (apps/docs/content/docs/concepts/policies.mdx,
// guides/password-policy.mdx, guides/test-policies.mdx,
// packages/config/defaults/README-policies.md): a policy holds the rules
// Zitadel checks before an operation runs, one per operation. Two ship.
// The password policy, for `auth.factor.password.set`, is checked whenever
// a password is set, at sign-up and through the API, never against stored
// passwords, with `min_length` (1 to 64), `max_length` (up to 64) and
// `history_depth` (1 to 4, which applies once people can change their own
// password). The sign-up policy, for `user.create`, names the challenge a
// sign-up solves; its proof of work and limit on tries apply with or
// without its file. A test is evaluated by the operation's own check and
// stores nothing. A policy is pinned by a release, and a pull request's
// preview applies its own.
// Not built, named once in the "Not yet" line, from the roadmap
// (choose-version/features.ts): lockout after failed attempts and requiring
// a second factor. A session's length is no policy: it is set per sign-in
// (concepts/sessions-auth-attempts.mdx), and the same line says so.

const POLICY = JSON.parse(PASSWORD_POLICY) as { config: { min_length: number } };
const SIGN_UP = JSON.parse(SIGN_UP_POLICY) as { config: { challenge: string } };

// The recorded cases, each with the decision it expects, which the recorded
// run confirmed the server gave (policyTestRuns.pass: both held).
const CASES = (
  JSON.parse(PASSWORD_CASES) as {
    cases: { input: { password: string }; expect: { allowed: boolean; violations?: string[] } }[];
  }
).cases.map(({ input, expect }) => ({
  password: input.password,
  allowed: expect.allowed,
  reason: expect.violations?.[0],
}));

// A quiet label over a part of the check.
const LABEL = "font-mono text-text-muted text-xs leading-5";
// The line a request travels.
const LINE = "h-px min-w-6 flex-1 bg-border-secondary";

/** What is asked: a new password, as the case gives it. */
function Asked({ password }: { password: string }) {
  return (
    <span className={`${CARD} block shrink-0 px-4 py-2.5`}>
      <span className="block text-text-muted text-xs leading-5">New password</span>
      <span className="block font-mono text-sm text-text-primary leading-6">{password}</span>
    </span>
  );
}

/** The decision: let through, or refused with the setting that refused it. */
function Decision({ allowed, reason }: { allowed: boolean; reason?: string }) {
  return (
    <span className="flex shrink-0 items-center gap-2.5 rounded-full border border-window-border bg-window px-4 py-2 text-sm leading-6">
      <span aria-hidden="true" className="text-text-muted">
        {allowed ? "✓" : "✗"}
      </span>
      <span className="font-medium text-text-primary">{allowed ? "Allowed" : "Refused"}</span>
      {reason && <span className="font-mono text-text-secondary text-xs">{reason}</span>}
    </span>
  );
}

/** Your policy, the one check every request passes: its name and its setting. */
function Gate({ className = "", style }: { className?: string; style?: CSSProperties }) {
  return (
    <span className={`${CARD} flex flex-col justify-center px-6 py-5 ${className}`} style={style}>
      <span className="font-heading text-lg text-text-primary leading-7 tracking-[-0.01em]">
        Password policy
      </span>
      <span className="mt-2 flex items-baseline justify-between gap-6 border-window-border border-t pt-3 font-mono text-xs leading-6">
        <span className="text-text-secondary">min_length</span>
        <span className="text-text-primary">{POLICY.config.min_length}</span>
      </span>
    </span>
  );
}

/**
 * How a policy works, as a check on a line: on the left what is asked, in
 * the middle your policy, on the right the decision, a line per recorded
 * case through the one policy. Below a laptop the parts stand one under
 * another, each case with its decision beside it.
 */
function Check() {
  return (
    <div
      role="img"
      aria-label={`Two new passwords pass your password policy, a minimum length of ${POLICY.config.min_length}: the short one is refused, the long one is allowed.`}
      className="mx-auto w-full max-w-4xl"
    >
      <div className="hidden grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-y-4 lg:grid">
        <span className={LABEL}>A password is about to be set</span>
        <span className={`${LABEL} text-center`}>Your policy</span>
        <span className={`${LABEL} text-right`}>The decision</span>
        {CASES.map(({ password, allowed, reason }, index) => (
          <Fragment key={password}>
            <span className="flex items-center">
              <Asked password={password} />
              <span className={LINE} />
            </span>
            {/* The one policy, across every case's row. */}
            {index === 0 && (
              <Gate className="w-64 self-stretch" style={{ gridRow: `span ${CASES.length}` }} />
            )}
            <span className="flex items-center">
              <span className={LINE} />
              <Decision allowed={allowed} reason={reason} />
            </span>
          </Fragment>
        ))}
      </div>
      <div className="flex flex-col gap-4 lg:hidden">
        <Gate />
        {CASES.map(({ password, allowed, reason }) => (
          <div key={password} className="flex flex-wrap items-center gap-3">
            <Asked password={password} />
            <Decision allowed={allowed} reason={reason} />
          </div>
        ))}
      </div>
    </div>
  );
}

export default function PoliciesPage() {
  return (
    <FeatureFrame
      slug="policies"
      docs={{ title: "Policies", href: "/docs/concepts/policies" }}
      wide
    >
      <section
        id="how"
        aria-labelledby="how-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 py-14 md:px-12 md:py-20">
          <header className="mx-auto flex max-w-2xl flex-col items-center gap-5 text-center">
            <h2 id="how-title" className={SECTION_TITLE}>
              A policy is a check before something happens.
            </h2>
            <p className="max-w-xl text-pretty text-lg text-text-secondary leading-8">
              Before a password is set or someone signs up, Zitadel looks at your policy. It lets
              the request through, or refuses it and says why.
            </p>
          </header>
          <div className="mt-12 md:mt-16">
            <Check />
          </div>
        </div>
      </section>

      <FeatureSection
        id="decide"
        title="Choose what gets checked at registration."
        line="A password rule checks the credential a user sets. A sign-up rule checks the request before Zitadel creates the account."
      >
        <Tiles columns="1-1">
          <Tile
            lead="Passwords."
            line="Checked whenever a password is set, at sign-up and through the API. Passwords people already have keep working."
            bare
          >
            <div className="flex flex-1 flex-col">
              <RowsStill
                title="When a password is set"
                rows={[
                  [
                    "min_length",
                    `The fewest characters, ${POLICY.config.min_length} to start with`,
                  ],
                  ["max_length", "The most characters, up to 64"],
                  ["history_depth", "Earlier passwords it may not repeat"],
                ]}
              />
            </div>
          </Tile>
          <Tile
            lead="Sign-ups."
            line="Checked before a sign-up creates a user: a proof of work in the browser and a limit on tries, on from the start."
            bare
          >
            <div className="flex flex-1 flex-col">
              <RowsStill
                title="When someone signs up"
                rows={[["challenge", `What a sign-up must solve: ${SIGN_UP.config.challenge}`]]}
              />
            </div>
          </Tile>
        </Tiles>
      </FeatureSection>

      <FeatureSection
        id="test"
        title="Catch a weaker password rule in code review."
        line="Commit an example that should pass and one that should fail alongside the policy. CI can run both against the server’s evaluator before the pull request deploys."
      >
        <Tiles columns="1-1">
          <Tile
            lead="The cases you expect."
            line="Each is an input and the decision it should get."
            bare
          >
            {POLICY_CASES_FILE}
          </Tile>
          <Tile
            lead="A weakened rule, caught."
            line="With the minimum lowered to 6, the first case fails, before anything ships."
            bare
          >
            {/* As tall as the cases' window beside it, so the two captions
                stand on one line. */}
            <div className="flex flex-1 flex-col gap-4">
              <TerminalStill runs={[policyTestRuns.pass]} />
              <TerminalStill runs={[policyTestRuns.weakened]} />
            </div>
          </Tile>
        </Tiles>
      </FeatureSection>

      <FeatureSection id="ship" title="Try the rule on a preview, then trace its decisions.">
        <Points
          items={[
            {
              lead: "Investigate a denied request.",
              line: "By default a denied policy check emits a policy.evaluate.denied event. Support can look up the decision when a sign-up fails.",
              more: { href: featurePath("events"), label: "Explore Events" },
            },
            {
              lead: "With a release.",
              line: "Deploy the policy with the flow it protects. Restoring the prior release also restores that release’s rule.",
              more: {
                href: featurePath("releases"),
                label: `See ${featureOf("releases").name}`,
              },
            },
            {
              lead: "On a preview first.",
              line: "A pull request's preview applies its rules on its own URLs only.",
            },
          ]}
        />
        {/* What is not built, said once, from the roadmap. */}
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">
            Not yet: lockout and a required second factor.
          </strong>{" "}
          Locking an account after failed attempts and requiring a second factor are planned. The
          password history applies once people can change their own password. A session's length is
          set per sign-in, not by a policy: 24 hours, or another length up to 30 days.
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
