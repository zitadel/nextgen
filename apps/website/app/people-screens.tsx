import type { ReactNode } from "react";
import { origin } from "./links";
import { Unbroken } from "./sections";
import { CARD } from "./stills";
import { Window } from "./window";

// The three screens a person sees while their agent does the work (section
// 01): a user's consent in your own sign-in, the answer to "who allowed
// it?" in your chat, and the approval of a change that lets people in. All
// three are the MVP's (its cut, keep, build table: consent, the who-allowed
// view, approval with a passkey on Zitadel's origin), on the sample product
// Shop (session.ts). Stills: nothing in them is to be operated.

/** A person or an agent as a letter in a circle, in the theme's ink. */
function Avatar({ letter }: { letter: string }) {
  return (
    <span
      aria-hidden="true"
      className="flex size-8 shrink-0 items-center justify-center rounded-full bg-tint/[0.08] font-semibold text-text-primary text-xs"
    >
      {letter}
    </span>
  );
}

const SMALL_BUTTON =
  "inline-flex h-8 items-center rounded-md px-3 font-semibold text-xs leading-4 whitespace-nowrap";
const QUIET_BUTTON = `${SMALL_BUTTON} border border-window-border text-text-primary`;
const FILLED_BUTTON = `${SMALL_BUTTON} bg-text-primary text-background`;

/** A screen's list of what is asked, between hairlines. */
function Asks({ items }: { items: readonly { line: string; note?: string }[] }) {
  return (
    <ul className="mt-4 divide-y divide-window-border border-window-border border-y">
      {items.map(({ line, note }) => (
        <li key={line} className="py-2.5 text-sm text-text-primary leading-5">
          {line}
          {note && <span className="block text-text-muted text-xs leading-5">{note}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Your user allows an agent into Shop, in Shop's own sign-in. */
function ConsentScreen() {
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
      <Asks
        items={[
          { line: "See your orders" },
          { line: "Refund your orders", note: "Over $500, Shop asks a person first" },
        ]}
      />
      <div className="mt-4 flex justify-end gap-2">
        <span className={QUIET_BUTTON}>Deny</span>
        <span className={FILLED_BUTTON}>Allow</span>
      </div>
    </div>
  );
}

/** The answer to "who allowed it?", as a view in your chat. */
function AnswerScreen() {
  return (
    <div className={`${CARD} flex w-full max-w-sm flex-col gap-3 px-4 py-4`}>
      <p className="max-w-[85%] self-end rounded-xl bg-tint/[0.06] px-3 py-2 text-sm text-text-primary leading-5">
        Who let the support agent refund $900 for Dana?
      </p>
      <div className="rounded-lg border border-window-border px-4 py-3">
        <p className="font-medium text-sm text-text-primary leading-5">Who allowed it</p>
        <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-xs leading-5">
          <dt className="text-text-muted">Allowed</dt>
          <dd className="text-text-primary">
            <Unbroken text="by Dana, 2 Dec, in Shop's sign-in" />
          </dd>
          <dt className="text-text-muted">Limit</dt>
          <dd className="text-text-primary">over $500 asks a person</dd>
          <dt className="text-text-muted">Approved</dt>
          <dd className="text-text-primary">by Priya, with a passkey, 02:14</dd>
        </dl>
        <div className="mt-3 flex justify-end">
          <span className={QUIET_BUTTON}>Revoke</span>
        </div>
      </div>
    </div>
  );
}

/** A change that lets people in waits on Zitadel's own page for a passkey. */
function ApprovalScreen() {
  return (
    <Window title={new URL(origin).host} className="w-full max-w-sm">
      <div className="px-5 py-5">
        <div className="flex items-start gap-3">
          <Avatar letter="Z" />
          <div className="min-w-0">
            <p className="font-medium text-sm text-text-primary leading-5">
              Your agent asks to connect Acme's Okta
            </p>
            <p className="text-text-muted text-xs leading-5">Project shop · team Acme</p>
          </div>
        </div>
        <Asks
          items={[
            { line: "People with an @acme.com address sign in with Acme's Okta" },
            { line: "Nobody else sees the Acme button" },
          ]}
        />
        <div className="mt-4 flex justify-end gap-2">
          <span className={QUIET_BUTTON}>Decline</span>
          <span className={FILLED_BUTTON}>Approve with passkey</span>
        </div>
      </div>
    </Window>
  );
}

const SCREENS: readonly { title: string; line: string; label: string; picture: ReactNode }[] = [
  {
    title: "Your users decide what their agents may do.",
    line: "When an agent asks for your API or MCP server, your user sees what it asks for in your own sign-in, allows it, and can take it back.",
    label: "Shop's sign-in: Claude asks to see and refund Dana's orders, with Deny and Allow.",
    picture: <ConsentScreen />,
  },
  {
    title: "You ask what happened. You get the record.",
    line: "Your agent traces any action back to who allowed it and which limit applied, and answers in your chat.",
    label:
      "A chat: who allowed the support agent's $900 refund for Dana. Dana allowed it, the limit asked a person, Priya approved it with a passkey.",
    picture: <AnswerScreen />,
  },
  {
    title: "What lets people in waits for a person.",
    line: "Once your project is claimed, a new connection or anything else that lets people in or locks them out waits for someone you trust to approve it with a passkey.",
    label:
      "Zitadel's approval page: your agent asks to connect Acme's Okta, with Decline and Approve with passkey.",
    picture: <ApprovalScreen />,
  },
];

/**
 * The three screens side by side from a laptop up, one under another below:
 * each a still in a panel over its statement and one sentence. The panels
 * share a row's height and the statements start on one line.
 */
export function PeopleScreens() {
  return (
    <div className="grid gap-10 lg:grid-cols-3 lg:grid-rows-[auto_auto] lg:gap-x-6 lg:gap-y-6">
      {SCREENS.map(({ title, line, label, picture }) => (
        <div key={title} className="grid gap-5 lg:row-span-2 lg:grid-rows-subgrid lg:gap-0">
          <div
            role="img"
            aria-label={label}
            className="flex items-center justify-center rounded-[1.25rem] border border-border-primary bg-tint/[0.02] px-4 py-8 sm:px-8"
          >
            <div inert className="flex w-full justify-center">
              {picture}
            </div>
          </div>
          <div className="flex flex-col gap-2 lg:pt-6">
            <h3 className="text-balance font-heading text-text-primary text-xl leading-7 tracking-[-0.01em]">
              {title}
            </h3>
            <p className="text-pretty text-text-secondary leading-7">{line}</p>
          </div>
        </div>
      ))}
    </div>
  );
}
