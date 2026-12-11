import type { ReactNode } from "react";
import { ASKS, type AskId } from "./ask-rows";
import {
  CONSENT_DONE,
  CUSTOMER_SSO_DONE,
  ConsentPicture,
  CustomerSsoPicture,
  PORTAL_DONE,
  PortalPicture,
  SIGN_IN_DONE,
  SignInPicture,
  WHO_ALLOWED_DONE,
  WhoAllowedPicture,
} from "./ask-pictures";
import { Keywords } from "./keywords";

// Section 01: the five asks (ask-rows.ts), each shown where it ends. A row
// is the ask's name, one sentence and its keywords beside a panel with the
// ask as you would type it over the still of what came of it and, on its
// edge, the card that says it worked (ask-pictures.tsx).

/** Each ask's still, and the card on its edge where it has one. */
const PICTURES: Record<AskId, { picture: ReactNode; done?: ReactNode }> = {
  "sign-in": { picture: <SignInPicture />, done: SIGN_IN_DONE },
  consent: { picture: <ConsentPicture />, done: CONSENT_DONE },
  "who-allowed": { picture: <WhoAllowedPicture />, done: WHO_ALLOWED_DONE },
  "customer-sso": { picture: <CustomerSsoPicture />, done: CUSTOMER_SSO_DONE },
  portal: { picture: <PortalPicture />, done: PORTAL_DONE },
};

/**
 * One ask's panel: the ask at the agent's prompt, the still under it, and
 * the card that says it worked standing on the panel's lower edge.
 */
function Panel({ ask }: { ask: (typeof ASKS)[number] }) {
  const { picture, done } = PICTURES[ask.id];
  return (
    <div className="flex min-w-0 flex-col">
      <div
        className={`relative rounded-[1.25rem] border border-border-primary bg-tint/[0.02] px-3 pt-5 sm:px-8 sm:pt-6 ${
          done ? "pb-20 sm:pb-16" : "pb-6 sm:pb-8"
        }`}
      >
        <p className="flex font-mono text-text-primary text-xs leading-5 md:text-[0.8125rem]">
          <span aria-hidden="true" className="w-[2ch] shrink-0 select-none text-brand">
            ›
          </span>
          <span className="min-w-0">
            <span className="sr-only">You ask your agent: </span>
            {ask.ask}
          </span>
        </p>
        <div role="img" aria-label={ask.label} className="mt-5 flex justify-center">
          <div inert className="flex w-full justify-center">
            {picture}
          </div>
        </div>
        {done && (
          <div
            aria-hidden="true"
            className="absolute right-3 -bottom-8 max-w-[calc(100%-1.5rem)] sm:right-8"
          >
            {done}
          </div>
        )}
      </div>
    </div>
  );
}

/**
 * The five asks down the page, the text and the panel trading sides from
 * row to row from a laptop up, the text over its panel below.
 */
export function Asks() {
  return (
    <ol className="flex flex-col">
      {ASKS.map((ask, index) => {
        const flipped = index % 2 === 1;
        return (
          <li
            key={ask.title}
            className={`grid items-center gap-8 border-border-primary border-t py-12 first:border-t-0 first:pt-0 last:pb-0 md:py-16 lg:gap-16 ${
              flipped
                ? "lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]"
                : "lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"
            }`}
          >
            <div className={`flex flex-col gap-4 ${flipped ? "lg:order-2" : ""}`}>
              <h3 className="text-balance font-heading text-2xl text-text-primary leading-8 tracking-[-0.015em]">
                {ask.title}
              </h3>
              <p className="max-w-md text-pretty text-text-secondary leading-7">{ask.line}</p>
              <Keywords names={ask.keywords} label={`What "${ask.title}" uses`} className="mt-2" />
            </div>
            <Panel ask={ask} />
          </li>
        );
      })}
    </ol>
  );
}
