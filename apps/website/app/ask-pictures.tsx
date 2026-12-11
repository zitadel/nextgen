import type { ReactNode } from "react";
import { Avatar, DoneCard, Tick } from "./done";
import { ENTRY_SCREENS, loginWithAcmeSso } from "./showcase/sessions";
import { CARD, LoginStill } from "./stills";
import { Window } from "./window";

// What each of the five asks (asks.tsx) ends in, as stills on the sample
// product Shop (session.ts): the login your agent added and the account it
// led to, a user's consent as they allowed it, the answer in your chat, a
// customer's sign-in and the account it led to, and a partner portal
// signed in. Each caught at the moment it worked (the founder, 2026-12-11).
// The logins are the login's own atoms (showcase/login-preview.tsx); the
// rest is drawn here. Nothing in them is to be operated.

const SMALL_BUTTON =
  "inline-flex h-8 items-center gap-1.5 rounded-md px-3 font-semibold text-xs leading-4 whitespace-nowrap";
const QUIET_BUTTON = `${SMALL_BUTTON} border border-window-border text-text-primary`;
const FILLED_BUTTON = `${SMALL_BUTTON} bg-text-primary text-background`;

// The login's first screen as passkey-first leaves it with Google on, and
// with Acme's provider under its action (showcase/sessions.ts).
const PASSKEY_AND_GOOGLE = ENTRY_SCREENS.PWG;
const [WITH_ACME] = loginWithAcmeSso.screens;

/** A login still in a browser on Shop's address. */
function LoginWindow({ label, which }: { label: string; which: "passkey" | "acme" }) {
  const screen = which === "passkey" ? PASSKEY_AND_GOOGLE : WITH_ACME;
  // On a developer's machine while it is built, on Shop's own domain once a
  // customer signs in.
  const address = which === "passkey" ? "localhost:3000/sign-in" : "shop.com/sign-in";
  return (
    <Window title={address} className="w-full">
      <div className="px-2 py-5 sm:px-6 sm:py-6">
        {screen && <LoginStill screen={screen} label={label} />}
      </div>
    </Window>
  );
}

/**
 * An app signed in: its address, its bar with its mark and name and the
 * person signed in, and under it the line that says how, in the success
 * ink, over what the app shows them.
 */
function AppWindow({
  address,
  mark,
  name,
  badge,
  me,
  how,
  children,
}: {
  address: string;
  mark: string;
  name: string;
  /** Beside the name, such as the team the person signed in to. */
  badge?: string;
  me: string;
  how: string;
  children: ReactNode;
}) {
  return (
    <Window title={address} className="w-full">
      <div className="flex items-center gap-3 border-window-border border-b px-4 py-3">
        <span
          aria-hidden="true"
          className="flex size-6 items-center justify-center rounded-md bg-tint/[0.1] font-semibold text-[0.625rem] text-text-primary"
        >
          {mark}
        </span>
        <span className="font-medium text-sm text-text-primary leading-5">{name}</span>
        {badge && (
          <span className="rounded-full border border-window-border px-2 text-[0.6875rem] text-text-secondary leading-5">
            {badge}
          </span>
        )}
        <span className="ml-auto">
          <Avatar letter={me} small />
        </span>
      </div>
      <div className="flex flex-col gap-3 px-4 pt-5 pb-6 sm:px-5">
        <span className="flex items-center gap-2 font-medium text-success text-xs leading-4">
          <Tick small />
          {how}
        </span>
        {children}
      </div>
    </Window>
  );
}

/** A welcome in the display face, as an app greets someone signed in. */
function Welcome({ children }: { children: ReactNode }) {
  return (
    <p className="font-heading text-text-primary text-xl leading-7 tracking-[-0.01em]">
      {children}
    </p>
  );
}

/** An account's facts, a term beside its value. */
function Facts({ rows }: { rows: readonly (readonly [string, ReactNode])[] }) {
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 border-window-border border-t pt-3 text-xs leading-5">
      {rows.map(([term, value]) => (
        <div key={term} className="contents">
          <dt className="text-text-muted">{term}</dt>
          <dd className="min-w-0 truncate text-text-primary">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * The way in and where it led: the login behind, and in front, lower and
 * to the right, the app it signed the person in to. It covers only the
 * login's foot, so the way in the ask added stays in view: `deep` where
 * that way is the login's first button, shallow where it is further down.
 */
function AfterSignIn({
  login,
  app,
  deep = false,
}: {
  login: ReactNode;
  app: ReactNode;
  deep?: boolean;
}) {
  return (
    <div className="flex w-full max-w-xl flex-col">
      <div className="w-[92%] sm:w-[80%]">{login}</div>
      <div
        className={`relative z-10 ml-auto w-[88%] sm:w-[68%] ${
          deep ? "-mt-28 sm:-mt-36" : "-mt-16 sm:-mt-20"
        }`}
      >
        {app}
      </div>
    </div>
  );
}

/** Ask 1: Shop's login, passkeys first, and Dana's account it led to. */
export function SignInPicture() {
  return (
    <AfterSignIn
      deep
      login={
        <LoginWindow
          which="passkey"
          label="Shop's login: Continue with passkey, Sign in another way, and Google."
        />
      }
      app={
        <AppWindow
          address="localhost:3000/account"
          mark="S"
          name="Shop"
          me="D"
          how="Signed in with a passkey"
        >
          <Welcome>Welcome back, Dana</Welcome>
          <Facts
            rows={[
              ["Email", "dana@example.com"],
              ["Passkey", "This Mac, added just now"],
              ["Password", "None"],
            ]}
          />
        </AppWindow>
      }
    />
  );
}

export const SIGN_IN_DONE = (
  <DoneCard large title="Passkey saved" note="Dana signs in without a password" />
);

/** Ask 2: Dana allowed Claude into her Shop account, in Shop's own sign-in. */
export function ConsentPicture() {
  return (
    <div className={`${CARD} w-full max-w-sm px-5 py-5`}>
      <div className="flex items-start gap-3">
        <Avatar letter="C" />
        <div className="min-w-0">
          <p className="font-medium text-sm text-text-primary leading-5">
            Claude wants to use your Shop account
          </p>
          <p className="text-text-muted text-xs leading-5">Signed in as dana@example.com</p>
        </div>
      </div>
      <ul className="mt-4 divide-y divide-window-border border-window-border border-y">
        <li className="py-2.5 text-sm text-text-primary leading-5">See your orders</li>
        <li className="py-2.5 text-sm text-text-primary leading-5">
          Refund your orders
          <span className="block text-text-muted text-xs leading-5">
            Over $500, Shop asks a person first
          </span>
        </li>
      </ul>
      <div className="mt-4 flex justify-end gap-2">
        <span className={QUIET_BUTTON}>Deny</span>
        <span className={FILLED_BUTTON}>
          <Tick small />
          Allowed
        </span>
      </div>
    </div>
  );
}

export const CONSENT_DONE = (
  <DoneCard
    large
    mark={<Avatar letter="C" large />}
    title="Shop is connected"
    note={
      <span className="mt-0.5 flex flex-wrap gap-1">
        {["list_orders", "refund_order"].map((tool) => (
          <code key={tool} className="rounded bg-tint/[0.06] px-1.5 font-mono text-[0.6875rem]">
            {tool}
          </code>
        ))}
      </span>
    }
  />
);

/** One step of the who-allowed chain: who, over what they did. */
function ChainStep({
  letter,
  name,
  did,
  first = false,
  last = false,
}: {
  letter: string;
  name: string;
  did: string;
  first?: boolean;
  last?: boolean;
}) {
  return (
    <li className="relative flex flex-col items-center gap-1.5 px-1 text-center">
      {/* The line back to the step before, behind the avatars. */}
      {!first && (
        <span
          aria-hidden="true"
          className="absolute top-4 right-1/2 h-px w-full bg-border-secondary"
        />
      )}
      {/* On the window's ground, so the line stops at the avatar's edge. */}
      <span className="relative z-10 rounded-full bg-window">
        <Avatar letter={letter} />
      </span>
      <span className="flex items-center gap-1 font-medium text-text-primary text-xs leading-4">
        {name}
        {last && <Tick small />}
      </span>
      <span className="text-[0.6875rem] text-text-muted leading-4">{did}</span>
    </li>
  );
}

/**
 * Ask 3: the answer in your chat under the ask (asks.tsx), as Zitadel's MCP
 * App draws it in a host that shows MCP Apps: the who-allowed view (ui://zitadel/who-allowed, the
 * MVP's apps/api/internal/mcp/views), the chain from Dana to Priya's
 * approval over its record.
 */
export function WhoAllowedPicture() {
  return (
    <div className={`${CARD} flex w-full max-w-md flex-col gap-3 px-4 py-4`}>
      <div className="overflow-hidden rounded-lg border border-window-border">
        <div className="flex items-center gap-2 border-window-border border-b bg-tint/[0.03] px-3 py-2">
          <Avatar letter="Z" small />
          <span className="font-medium text-text-primary text-xs leading-4">Who allowed this?</span>
        </div>
        <ol className="grid grid-cols-3 px-2 pt-4 pb-3">
          <ChainStep letter="D" name="Dana" did="let it refund" first />
          <ChainStep letter="A" name="Support agent" did="asked to refund $900" />
          <ChainStep letter="P" name="Priya" did="approved, passkey" last />
        </ol>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 border-window-border border-t px-4 py-3 text-xs leading-5">
          <dt className="text-text-muted">Allowed</dt>
          <dd className="text-text-primary">by Dana, 2 Dec, refunds only</dd>
          <dt className="text-text-muted">Limit</dt>
          <dd className="text-text-primary">over $500 asks a person</dd>
          <dt className="text-text-muted">Approved</dt>
          <dd className="text-text-primary">by Priya, with a passkey, 02:14</dd>
        </dl>
      </div>
    </div>
  );
}

/** Ask 4: Shop's login with Acme's provider, and Sam's account it led to. */
export function CustomerSsoPicture() {
  return (
    <AfterSignIn
      login={
        <LoginWindow
          which="acme"
          label="Shop's login with a button to continue with Acme SSO under Continue."
        />
      }
      app={
        <AppWindow
          address="shop.com/account"
          mark="S"
          name="Shop"
          badge="Acme"
          me="S"
          how="Signed in with Acme's Okta"
        >
          <Welcome>Welcome, Sam</Welcome>
          <Facts
            rows={[
              ["Email", "sam@acme.com"],
              ["Team", "Acme"],
              ["Role", "Buyer"],
            ]}
          />
        </AppWindow>
      }
    />
  );
}

export const WHO_ALLOWED_DONE = (
  <DoneCard large title="Every step was allowed" note="Nobody went around the limit" />
);

export const CUSTOMER_SSO_DONE = (
  <DoneCard large title="Acme is connected" note="Everyone at acme.com signs in with Okta" />
);

/** Ask 5: the partner portal, signed in through Shop's project. */
export function PortalPicture() {
  return (
    <div className="w-full max-w-md">
      <AppWindow
        address="partners.shop.com"
        mark="P"
        name="Partner portal"
        me="D"
        how="Signed in with Shop"
      >
        <Welcome>Welcome, Dana</Welcome>
        <ul className="grid grid-cols-3 gap-2">
          {[
            ["12", "open orders"],
            ["3", "returns"],
            ["$4,180", "this week"],
          ].map(([figure, what]) => (
            <li
              key={what}
              className="flex flex-col rounded-lg border border-window-border px-3 py-2"
            >
              <span className="font-heading text-base text-text-primary leading-6">{figure}</span>
              <span className="text-[0.6875rem] text-text-muted leading-4">{what}</span>
            </li>
          ))}
        </ul>
      </AppWindow>
    </div>
  );
}

export const PORTAL_DONE = (
  <DoneCard
    large
    mark={<Avatar letter="A" large />}
    title="Support agent"
    note="acts for Dana · refunds only"
  />
);
