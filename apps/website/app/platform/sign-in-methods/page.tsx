import type { ReactNode } from "react";
import { FeatureSection, Tile, Tiles } from "../../feature-sections";
import { FeatureFrame, featureMetadata } from "../../feature-story";
import { ENTRY_SCREENS } from "../../showcase/sessions";
import { CARD, LoginStill } from "../../stills";

export const metadata = featureMetadata("sign-in-methods");

// The page is about choice: you pick the sign-in methods that fit your
// users, one or several, as the founder put it (2026-12-01: "its more about
// having choices as a customer to pick the right method(s) that fit your
// customers needs"; the methods to show: passkeys with biometrics, username
// and password, "email is just a form of username", and one-time codes).
// No provider is on it: Google and other accounts are Social login's page
// and a customer's provider is Single sign-on's, which this page overlapped
// while it led with a Google button.
// Under the title, "Choose how your users sign in." (platform.ts), the
// choices stand side by side as three cards of one size, each a small
// drawing over the method's name, what it is and who it fits: the passkey
// on the page's one light, as the device's own prompt; the password as a
// filled field over the policy's own setting; one-time codes, in the
// works, as dashed slots with no Planned tag, on the founder's word
// ("remove the planned, this is WIP"). Then mixing them: the sets of
// methods the recorded run deployed, each as the login's first screen,
// whole and starting on one line (showcase/sessions.ts). Two things are
// not on the page, on the founder's word (2026-12-01): that switching off
// the last method is refused, an admin's matter; and the rules (password
// length, session length, bot checks), which are the Policies page's.
// What backs the words: a passkey is a credential on the person's device or
// password manager, checked with WebAuthn, and made at sign-up with no
// password step (apps/docs/content/docs/guides/sign-in-methods.mdx); the
// server sends the device its user-verification requirement with each
// challenge (apps/api/internal/api/auth_attempt.go), and the device asks
// in its own way. A new password is checked against the policy, whose
// default is `"min_length": 15` (guides/password-policy.mdx); the login
// asks for an email as the username.
// Not shipped yet (choose-version/features.ts still lists them on the
// roadmap): authenticator apps and one-time codes by email or SMS, in
// their own card; and, named once in the "Not yet" line, security keys
// and password recovery, which comes next.
// The cards' drawings are the site's, not recordings: the device's prompt
// is the device's own and looks different on each, and nothing of a code
// step exists to record.

/**
 * A choice: a card with the method's drawing over its name, what it is in
 * one sentence, and at its foot who it fits. The cards are one size, so the
 * three read as a choice; `lit` puts one on the page's light.
 */
function Choice({
  name,
  line,
  fits,
  lit = false,
  children,
}: {
  name: string;
  line: string;
  fits: string;
  lit?: boolean;
  children: ReactNode;
}) {
  return (
    <article
      className={`flex flex-col overflow-hidden rounded-3xl border border-border-primary ${
        lit ? "brand-stage brand-noise" : "bg-tint/[0.02]"
      }`}
    >
      {children}
      <div className="flex flex-1 flex-col px-6 pb-7 md:px-8 md:pb-8">
        <h2 className="font-heading text-2xl text-text-primary leading-8 tracking-[-0.02em]">
          {name}
        </h2>
        <p className="mt-2 text-pretty text-[0.9375rem] text-text-secondary leading-6">{line}</p>
        <dl className="mt-auto pt-6">
          <div className="grid grid-cols-[2.5rem_minmax(0,1fr)] gap-x-4 border-border-primary border-t pt-4 text-sm leading-6">
            <dt className="text-text-muted">Fits</dt>
            <dd className="text-pretty text-text-primary">{fits}</dd>
          </div>
        </dl>
      </div>
    </article>
  );
}

// The room each card's drawing takes, so the three names start on one line.
const DRAWING = "relative flex h-64 items-center justify-center overflow-hidden px-6";

/** A fingerprint, in the ink of its text colour. */
function Fingerprint({ className }: { className: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 48 48"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.25"
      strokeLinecap="round"
      className={className}
    >
      <path d="M9 21a15 15 0 0 1 30 0v5c0 5-1 9.500-3 13.500" />
      <path d="M9 21v7c0 3-.500 5.500-1.500 8" />
      <path d="M15.500 22a8.500 8.500 0 0 1 17 0v5c0 6-1.500 11-4.500 15" />
      <path d="M15.500 22v7c0 4-1 8-3 11.500" />
      <path d="M24 21v8.500c0 5.500-1.500 9.500-4.500 13.500" />
    </svg>
  );
}

/**
 * The passkey's moment: the device's own prompt, the fingerprint in the
 * brand's orange, at the centre of rings that fade into the light.
 */
function PasskeyDrawing() {
  return (
    <div
      role="img"
      aria-label="A device's prompt to sign in with a passkey: a fingerprint, a face or a PIN"
      className={DRAWING}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 800 800"
        className="pointer-events-none absolute top-1/2 left-1/2 size-[44rem] -translate-x-1/2 -translate-y-1/2 text-border-secondary [mask-image:linear-gradient(to_bottom,transparent_32%,black_42%,black_52%,transparent_66%)]"
      >
        {[150, 215, 285, 360].map((radius, index) => (
          <circle
            key={radius}
            cx="400"
            cy="400"
            r={radius}
            fill="none"
            stroke="currentColor"
            strokeOpacity={0.9 - index * 0.22}
          />
        ))}
      </svg>
      <div className={`${CARD} relative flex w-52 flex-col items-center px-5 py-5 text-center`}>
        <Fingerprint className="size-12 text-brand" />
        <p className="mt-3 font-medium text-sm text-text-primary leading-5">
          Sign in with your passkey
        </p>
        <p className="font-mono text-[0.6875rem] text-text-muted leading-5">localhost:3000</p>
        <p className="mt-3 w-full rounded-lg bg-tint/[0.06] py-1.5 text-text-secondary text-xs leading-5">
          Fingerprint, face or PIN
        </p>
      </div>
    </div>
  );
}

/** A password as a person leaves it, sixteen characters long, over the policy's own default. */
function PasswordDrawing() {
  return (
    <div
      role="img"
      aria-label="A password field filled in, over the policy's setting: a minimum length of 15"
      className={DRAWING}
    >
      <div className="w-full max-w-64">
        <p className="text-text-muted text-xs leading-5">Password</p>
        <p className="mt-1.5 flex h-11 items-center rounded-lg border border-window-border bg-window px-3.5 text-text-primary text-xl leading-none tracking-[0.18em] shadow-(--window-shadow)">
          ••••••••••••••••
        </p>
        <p className="mt-3 font-mono text-[0.6875rem] text-text-muted leading-5">
          "min_length": 15
        </p>
      </div>
    </div>
  );
}

/** The place of a one-time code: six empty slots, dashed while the step is being built. */
function CodeDrawing() {
  return (
    <div role="img" aria-label="Six empty places for a one-time code" className={DRAWING}>
      <div className="flex gap-2">
        {[0, 1, 2, 3, 4, 5].map((slot) => (
          <span
            key={slot}
            className="h-12 w-9 rounded-lg border border-text-muted/40 border-dashed sm:w-10"
          />
        ))}
      </div>
    </div>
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
        id="methods"
        aria-label="The sign-in methods to choose from"
        className="scroll-mt-20 overflow-x-clip px-6 pt-10 pb-16 md:pt-16 md:pb-28"
      >
        <div className="mx-auto grid max-w-6xl gap-4 lg:grid-cols-3">
          <Choice
            name="Passkeys"
            line="At sign-up the user creates a passkey on their device or in a password manager. They unlock it with a fingerprint, face or device PIN when they return."
            fits="People who sign in often, on their own phone or laptop."
            lit
          >
            <PasskeyDrawing />
          </Choice>
          <Choice
            name="Username and password"
            line="Users sign in with their email and password. The default policy requires at least 15 characters when they set a password."
            fits="Customers who need to sign in on a shared or unfamiliar device."
          >
            <PasswordDrawing />
          </Choice>
          <Choice
            name="One-time codes"
            line="Authenticator codes and codes delivered by email or SMS are planned for Next. Zitadel v4 supports them today."
            fits="Apps that require a code as part of sign-in."
          >
            <CodeDrawing />
          </Choice>
        </div>
      </section>

      <FeatureSection
        id="mix"
        title="Choose a sign-in method for each user type."
        line="Enable passkeys, passwords or both in each user schema. Customers can start with a passkey while partners keep their password flow."
      >
        <Tiles columns="1-1-1">
          <Tile lead="Passkeys only." line="One step, with nothing to type." top>
            <LoginStill screen={ENTRY_SCREENS.P} label="The login with passkeys only" />
          </Tile>
          <Tile lead="Passwords only." line="An email as the username, then a password." top>
            <LoginStill screen={ENTRY_SCREENS.W} label="The login with passwords only" />
          </Tile>
          <Tile
            lead="Both."
            line="A passkey first, and a password one tap away. Setup's passkey-first preset starts you here."
            top
          >
            <LoginStill screen={ENTRY_SCREENS.PW} label="The login with passkeys and passwords" />
          </Tile>
        </Tiles>
        {/* What is not built, said once, from the roadmap. */}
        <p className="mt-12 max-w-3xl text-pretty text-[0.9375rem] text-text-secondary leading-6 md:mt-16">
          <strong className="font-medium text-text-primary">Not yet: a way back in.</strong> A
          "Forgot your password?" link comes next, and security keys are planned.
        </p>
      </FeatureSection>
    </FeatureFrame>
  );
}
