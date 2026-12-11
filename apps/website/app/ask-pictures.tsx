import { Avatar, DoneCard, Tick } from "./done";
import { ENTRY_SCREENS, loginWithAcmeSso } from "./showcase/sessions";
import { CARD, LoginStill } from "./stills";
import { Window } from "./window";

// What each of the five asks (asks.tsx) ends in, as stills on the sample
// product Shop (session.ts): the login your agent added, a user's consent
// as they allowed it, the answer in your chat, a customer's sign-in and a
// partner portal signed in. Each caught at the moment it worked (the
// founder, 2026-12-11). The logins are the login's own atoms
// (showcase/login-preview.tsx); the rest is drawn here. Nothing in them is
// to be operated.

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
    <Window title={address} className="w-full max-w-md">
      <div className="px-2 py-5 sm:px-8 sm:py-6">
        {screen && <LoginStill screen={screen} label={label} />}
      </div>
    </Window>
  );
}

/** Ask 1: Shop's login, passkeys first, Google under it. */
export function SignInPicture() {
  return (
    <LoginWindow
      which="passkey"
      label="Shop's login: Continue with passkey, Sign in another way, and Google."
    />
  );
}

export const SIGN_IN_DONE = (
  <DoneCard title="Welcome, Dana" note="Signed in with a passkey, no password" />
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
    mark={<Avatar letter="C" />}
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

/** Ask 4: Shop's login with Acme's provider under its action. */
export function CustomerSsoPicture() {
  return (
    <LoginWindow
      which="acme"
      label="Shop's login with a button to continue with Acme SSO under Continue."
    />
  );
}

export const WHO_ALLOWED_DONE = (
  <DoneCard title="Every step was allowed" note="Nobody went around the limit" />
);

export const CUSTOMER_SSO_DONE = (
  <DoneCard title="Signed in as sam@acme.com" note="Team Acme, with Acme's Okta" />
);

/** Ask 5: the partner portal, signed in through Shop's project. */
export function PortalPicture() {
  return (
    <Window title="partners.shop.com" className="w-full max-w-md">
      <div className="flex items-center gap-3 border-window-border border-b px-4 py-3">
        <span
          aria-hidden="true"
          className="flex size-6 items-center justify-center rounded-md bg-tint/[0.1] font-semibold text-[0.625rem] text-text-primary"
        >
          P
        </span>
        <span className="font-medium text-sm text-text-primary leading-5">Partner portal</span>
        <span className="ml-auto">
          <Avatar letter="D" small />
        </span>
      </div>
      <div className="flex flex-col gap-3 px-4 pt-5 pb-10 sm:px-5">
        <span className="flex items-center gap-2 font-medium text-success text-xs leading-4">
          <Tick small />
          Signed in with Shop
        </span>
        <p className="font-heading text-text-primary text-xl leading-7 tracking-[-0.01em]">
          Welcome, Dana
        </p>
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
      </div>
    </Window>
  );
}

export const PORTAL_DONE = (
  <DoneCard
    mark={<Avatar letter="A" />}
    title="Support agent"
    note="acts for Dana · refunds only"
  />
);
