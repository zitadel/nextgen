import type { CSSProperties } from "react";
import {
  FeatureSection,
  Points,
  SECTION_TITLE,
  SplitSection,
  Tile,
  Tiles,
} from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { type BrandChoice, COLORS } from "../../showcase/brand-tokens";
import { passkeyFirstRuns, switchboardRuns } from "../../showcase/runs";
import { ENTRY_SCREENS } from "../../showcase/sessions";
import { LoginStill, TerminalStill } from "../../stills";

export const metadata = featureMetadata("sign-in-methods");

// The page is about the ways people sign in, passkeys before passwords,
// switched on for each kind of user, in three statements over stills. The
// first shows three of the sets of methods the recorded run deployed, each
// as the login's first screen (showcase/sessions.ts); the second the
// passkey-first setup's run; the third the guard's own refusal
// (showcase/runs.ts). The points are what the docs say works today
// (apps/docs/content/docs/guides/password-policy.mdx) and what the recorded
// sign-up's events show.
// It opens on what the founder asked the consumer story to be: people sign
// in with what they already have, a passkey or an account elsewhere, so
// nobody needs a new password. The picture is the login's own first screen
// with both on (the passkey-first preset's entry step with Google,
// showcase/sessions.ts), a caption on a line to each of its two buttons.
// The docs back both captions (apps/docs/content/docs/guides/
// sign-in-methods.mdx, social-sign-in.mdx): a passkey made at sign-up with
// no password, kept on the person's device or password manager; a first
// sign-in with a provider creating the user from its claims.
// Not built, named once in the "Not yet" line: account linking (the
// sso-conflict step asks the person to sign in as before), password
// recovery (choose-version/features.ts' roadmap), and people managing
// their own account (the founder's word, 2026-11-30).

// The app's own look for the lead's screen: a colour, round corners and
// serif headings, as Embedded login's page shows a brand.
const BRAND: BrandChoice = { color: COLORS[0].value, corners: "round", headings: "serif" };

// Where the screen's two buttons stand, from its top edge, in this brand:
// the lines from the captions meet them there. Measured on the rendered
// screen; measure again if the login's atoms change their spacing.
const BUTTONS = { "--passkey": "7.0625rem", "--google": "10.0625rem" } as CSSProperties;

type Caption = { lead: string; line: string };

const PASSKEY: Caption = {
  lead: "The device in their hand.",
  line: "A passkey, made at sign-up with no password. It stays on their phone, laptop or password manager.",
};

const ACCOUNT: Caption = {
  lead: "The account they already have.",
  line: "Google or any OpenID Connect provider. The first sign-in creates the user from what it knows.",
};

/** A button's caption: a bold lead over one sentence. */
function Words({ lead, line, className = "" }: Caption & { className?: string }) {
  return (
    <span className={`flex flex-col gap-2 ${className}`}>
      <span className="font-heading text-text-primary text-xl leading-7 tracking-[-0.01em] xl:text-2xl xl:leading-8">
        {lead}
      </span>
      <span className="text-pretty text-[0.9375rem] text-text-secondary leading-6">{line}</span>
    </span>
  );
}

/** The line from a caption to its button, ending on a dot at the button. */
function Lead({ side }: { side: "left" | "right" }) {
  return (
    <span aria-hidden="true" className="flex w-10 shrink-0 items-center xl:w-16">
      {side === "right" && <span className="size-1.5 shrink-0 rounded-full bg-brand" />}
      <span className="h-px flex-1 bg-border-secondary" />
      {side === "left" && <span className="size-1.5 shrink-0 rounded-full bg-brand" />}
    </span>
  );
}

export default function SignInMethodsPage() {
  return (
    <FeatureFrame
      slug="sign-in-methods"
      docs={{
        title: "Turn password and passkey sign-in on and off",
        href: "/docs/guides/sign-in-methods",
      }}
      wide
    >
      <section
        aria-labelledby="two-buttons-title"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="brand-stage brand-noise mx-auto max-w-6xl overflow-hidden rounded-3xl border border-border-primary px-6 py-14 md:px-12 md:py-20">
          <h2 id="two-buttons-title" className={`mx-auto max-w-2xl text-center ${SECTION_TITLE}`}>
            Two buttons. No new password.
          </h2>
          {/* The screen with a caption for each button: beside it, on a line
              to its button, from a laptop up; under it below. */}
          <div
            style={BUTTONS}
            className="relative mx-auto mt-12 w-full max-w-xs md:mt-16 xl:max-w-sm"
          >
            <LoginStill
              screen={ENTRY_SCREENS.PG}
              label="The login with two buttons: Continue with passkey and Continue with Google"
              choice={BRAND}
              className="max-w-none"
            />
            <div className="absolute top-(--passkey) right-full hidden -translate-y-1/2 items-center lg:flex">
              <Words {...PASSKEY} className="w-56 text-right xl:w-64" />
              <Lead side="left" />
            </div>
            <div className="absolute top-(--google) left-full hidden -translate-y-1/2 items-center lg:flex">
              <Lead side="right" />
              <Words {...ACCOUNT} className="w-56 xl:w-64" />
            </div>
          </div>
          <ul className="mx-auto mt-10 grid max-w-xl gap-8 sm:grid-cols-2 lg:hidden">
            {[PASSKEY, ACCOUNT].map((caption) => (
              <li key={caption.lead}>
                <Words {...caption} />
              </li>
            ))}
          </ul>
        </div>
      </section>

      <FeatureSection
        id="methods"
        title="You choose how people sign in."
        line="Passkeys, passwords and Google are switches on each kind of user. Any mix of them is one change away."
      >
        <Tiles columns="1-1-1">
          <Tile lead="Passkeys only." line="Sign-in is one step, with no password to type." cut>
            <LoginStill screen={ENTRY_SCREENS.P} label="The login with passkeys only" />
          </Tile>
          <Tile lead="Passwords only." line="An email, then a password." cut>
            <LoginStill screen={ENTRY_SCREENS.W} label="The login with passwords only" />
          </Tile>
          <Tile
            lead="All three."
            line="A passkey first, another way under it, and Google beside them."
            cut
          >
            <LoginStill
              screen={ENTRY_SCREENS.PWG}
              label="The login with passkeys, passwords and Google"
            />
          </Tile>
        </Tiles>
      </FeatureSection>

      <SplitSection
        id="passkey-first"
        title="You put passkeys first."
        line="Sign-in opens on a passkey, and a password is one tap away for anyone without one."
        points={[
          { lead: "One ask.", line: "Setup's passkey-first preset writes the flow for you." },
          { lead: "A release.", line: "It goes live as a release you can roll back." },
        ]}
        flip
      >
        <TerminalStill runs={passkeyFirstRuns} />
      </SplitSection>

      <SplitSection
        id="guard"
        title="You can't lock everyone out."
        line="Switching off the last way to sign in is refused until another one is on."
      >
        <TerminalStill runs={[switchboardRuns.passkeyGuard]} />
      </SplitSection>

      <FeatureSection id="rules" title="The rules are yours too.">
        <Points
          items={[
            {
              lead: "Your password rules.",
              line: "Ask for 20 characters, and new passwords need them once you deploy. Passwords people already have keep working.",
            },
            {
              lead: "For each kind of user.",
              line: "Every user type has its own switches, so partners can sign in differently from customers.",
            },
            {
              lead: "Checked on the server.",
              line: "Zitadel checks every passkey and password on its server, and every sign-up for bots.",
            },
          ]}
        />
        {/* What is not built, said once, and what happens today. */}
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">
            Not yet: linking accounts, and a way back in.
          </strong>{" "}
          A provider account whose email already belongs to a user isn't linked to it: the person is
          asked to sign in the way they did before. A "Forgot your password?" link and people
          managing their own account are planned.
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
