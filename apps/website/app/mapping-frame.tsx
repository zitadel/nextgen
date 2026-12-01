"use client";

import { useId, useState } from "react";
import { Fold, RunsFold } from "./blocks";
import { CHECK, CONTROL, JsonText, JsonWindow } from "./playground";
import {
  CLAIMS,
  type Claim,
  claimMapping,
  firstSignIn,
  labelOf,
  type MappingState,
  type Outcome,
  PROPERTIES,
  type Property,
  RECORDED,
  REQUIRED,
  type Sent,
  UNIQUE,
  VERIFIED_CLAIMS,
} from "./showcase/acme-mapping";
import type { Run } from "./showcase/runs";
import { WINDOW_INSET, Window } from "./window";

// The claims a property can map to: every string claim, not the flag that
// verifies the email.
const STRING_CLAIMS = CLAIMS.filter((claim) => claim !== "email_verified");

// A mapping's row, the header's too: whether Acme ID sends the claim, the
// claim, its value, an arrow, and the field it fills. On a phone the field
// takes a line of its own under the claim.
const ROW = `grid grid-cols-[auto_7.5rem_minmax(0,1fr)] items-center gap-x-3 gap-y-2 sm:grid-cols-[auto_7.75rem_minmax(0,1fr)_1rem_minmax(0,10.5rem)] ${WINDOW_INSET}`;

/** The arrow from a claim to its field: in its own column from a tablet up. */
function To() {
  return (
    <span aria-hidden="true" className="text-center text-text-muted text-xs max-sm:hidden">
      →
    </span>
  );
}

/** A small word beside a field's name: what the schema says of it. */
function Mark({ children }: { children: string }) {
  return (
    <span className="rounded border border-border-primary px-1 font-mono text-[0.625rem] text-text-muted leading-4">
      {children}
    </span>
  );
}

/**
 * One field of the user, read as a line: Acme ID sends this claim with this
 * value, and it fills this field. The claim is the one you pick, which edits
 * claim_mapping; its switch and value are what Acme ID sends of it.
 */
function FieldRow({
  property,
  claim,
  sent,
  value,
  inSchema,
  onClaim,
  onSent,
  onValue,
  onSchema,
}: {
  property: Property;
  claim: Claim | undefined;
  sent: boolean;
  value: string;
  inSchema: boolean;
  onClaim: (claim: Claim | undefined) => void;
  onSent: (sent: boolean) => void;
  onValue: (value: string) => void;
  onSchema: (inSchema: boolean) => void;
}) {
  const id = useId();
  const required = REQUIRED.includes(property);
  return (
    <div className={`${ROW} py-3`}>
      <input
        type="checkbox"
        checked={claim !== undefined && sent}
        disabled={claim === undefined}
        aria-label={claim ? `Acme ID sends ${claim}` : `No claim fills ${property}`}
        onChange={(event) => onSent(event.target.checked)}
        className={`${CHECK} disabled:cursor-default disabled:opacity-40`}
      />
      <select
        value={claim ?? ""}
        onChange={(event) => onClaim((event.target.value || undefined) as Claim | undefined)}
        aria-label={`The claim that fills ${property}`}
        className={`min-w-0 ${CONTROL}`}
      >
        <option value="">no claim</option>
        {STRING_CLAIMS.map((option) => (
          <option key={option} value={option}>
            {option}
          </option>
        ))}
      </select>
      {claim ? (
        <input
          type="text"
          value={value}
          disabled={!sent}
          spellCheck={false}
          autoComplete="off"
          aria-label={`The value of ${claim}`}
          onChange={(event) => onValue(event.target.value)}
          className={`min-w-0 ${CONTROL}`}
        />
      ) : (
        <span className="text-text-muted text-xs leading-5">Nothing fills it.</span>
      )}
      <To />
      <div className="col-span-3 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 sm:col-span-1">
        <span aria-hidden="true" className="text-text-muted text-xs sm:hidden">
          →
        </span>
        <span
          className={`truncate font-mono text-xs leading-5 ${inSchema ? "text-text-primary" : "text-text-muted line-through"}`}
        >
          {property}
        </span>
        {required && <Mark>required</Mark>}
        {UNIQUE.includes(property) && <Mark>unique</Mark>}
        {!required && (
          <label
            htmlFor={id}
            className="flex w-full cursor-pointer items-center gap-1.5 text-[0.6875rem] text-text-muted leading-4 max-sm:ml-auto max-sm:w-auto"
          >
            <input
              id={id}
              type="checkbox"
              checked={inSchema}
              onChange={(event) => onSchema(event.target.checked)}
              className={`${CHECK} size-3.5`}
            />
            In the schema
          </label>
        )}
      </div>
    </div>
  );
}

/** The claim that says a field arrived verified, as `sso enable` wrote it: sent or not, true or false. */
function VerifiedRow({
  property,
  claim,
  sent,
  value,
  onSent,
  onValue,
}: {
  property: Property;
  claim: Claim;
  sent: boolean;
  value: boolean;
  onSent: (sent: boolean) => void;
  onValue: (value: boolean) => void;
}) {
  return (
    <div className={`${ROW} py-3`}>
      <input
        type="checkbox"
        checked={sent}
        aria-label={`Acme ID sends ${claim}`}
        onChange={(event) => onSent(event.target.checked)}
        className={CHECK}
      />
      <span
        className={`truncate font-mono text-xs leading-5 ${sent ? "text-text-primary" : "text-text-muted line-through"}`}
      >
        {claim}
      </span>
      <select
        value={String(value)}
        disabled={!sent}
        aria-label={`The value of ${claim}`}
        onChange={(event) => onValue(event.target.value === "true")}
        className={`min-w-0 ${CONTROL}`}
      >
        <option value="true">true</option>
        <option value="false">false</option>
      </select>
      <To />
      <span className="col-span-3 text-text-muted text-xs leading-5 sm:col-span-1">
        <span aria-hidden="true" className="sm:hidden">
          →{" "}
        </span>
        verifies {property}
      </span>
    </div>
  );
}

/** The outcome in one line, a refusal in the error's ink. */
function OutcomeLine({ outcome }: { outcome: Outcome }) {
  if (outcome.kind === "created")
    return <p className="text-text-primary">A first sign-in creates the user, with no form.</p>;
  if (outcome.kind === "form") {
    const unverified = outcome.asks
      .filter((ask) => ask.unverified)
      .map((ask) => labelOf(ask.property));
    const missing = outcome.asks
      .filter((ask) => !ask.unverified)
      .map((ask) => labelOf(ask.property));
    return (
      <p className="text-text-primary">
        {missing.length > 0 &&
          `The sign-up form asks for ${missing.join(" and ")}, and Acme ID fills the rest.`}
        {unverified.length > 0 &&
          `The sign-up form shows ${unverified.join(" and ")} prefilled, to confirm: a required unique field must arrive verified.`}
      </p>
    );
  }
  return (
    <div className="font-mono text-[0.6875rem] text-diff-removed leading-5">
      {outcome.at === "sign-in" && (
        <p className="mb-1 font-sans text-sm text-text-primary leading-6">
          The login stops the account:
        </p>
      )}
      {outcome.lines.map((line) => (
        <p key={line} className="whitespace-pre-wrap">
          {line}
        </p>
      ))}
    </div>
  );
}

/**
 * Social login's picture, the mapping, in two steps with an arrow between.
 * First, a first sign-in through the made-up Acme ID as rows, one per field
 * of the user: the claim that fills it, which you pick and which edits
 * claim_mapping, whether Acme ID sends that claim and with what value, and
 * whether the schema has the field. Then what comes of it: the user as `user
 * get` prints it, and one line. The connection file's mapping is in a fold
 * under the picture, beside the recorded `runs`. It opens, server-rendered,
 * on the recorded sign-in; every edit is worked out by
 * showcase/acme-mapping.ts' rules. With `still`, for the front page, it is
 * the recorded state alone.
 */
export function MappingFrame({ still = false, runs }: { still?: boolean; runs?: readonly Run[] }) {
  const [state, setState] = useState<MappingState>(RECORDED);
  // What each claim last held, so switching one back on brings its value back.
  const [kept, setKept] = useState<Sent>(RECORDED.sent);
  const outcome = firstSignIn(state);
  const connection = {
    claim_mapping: claimMapping(state.mapping),
    verified_claims: VERIFIED_CLAIMS,
  };

  const connectionWindow = (
    <JsonWindow title=".zitadel/idps/acme-id.json">
      <JsonText value={connection} />
    </JsonWindow>
  );
  const userWindow = (
    <JsonWindow title={outcome.kind === "form" ? "Before the form" : "user get --json"}>
      {outcome.kind === "refused" ? (
        <span className="text-text-muted">No user.</span>
      ) : (
        <JsonText
          value={
            outcome.kind === "created"
              ? { attributes: outcome.attributes, identifier: outcome.attributes.email }
              : { attributes: outcome.attributes }
          }
        />
      )}
    </JsonWindow>
  );

  if (still)
    return (
      <div className="grid items-start gap-4 sm:grid-cols-2">
        {userWindow}
        {connectionWindow}
      </div>
    );

  const update = (change: (current: MappingState) => MappingState) => setState(change);
  const setValue = (claim: Claim, value: string | boolean) => {
    setKept((current) => ({ ...current, [claim]: value }));
    update((current) => ({ ...current, sent: { ...current.sent, [claim]: value } }));
  };
  const setSent = (claim: Claim, sent: boolean) =>
    update((current) => {
      const next = { ...current.sent };
      if (sent) next[claim] = kept[claim] ?? (claim === "email_verified" ? true : "");
      else delete next[claim];
      return { ...current, sent: next };
    });

  return (
    <div>
      <div className="grid gap-4 lg:grid-cols-[minmax(0,8fr)_auto_minmax(0,5fr)] lg:items-start lg:gap-5">
        <div className="flex min-w-0 flex-col gap-3">
          <Window title="A first sign-in through Acme ID">
            <div
              aria-hidden="true"
              className={`${ROW} border-window-border border-b py-2.5 font-mono text-[0.6875rem] text-text-muted leading-4 max-sm:hidden`}
            >
              <span className="col-span-3">Acme ID sends</span>
              <span />
              <span>Your user's field</span>
            </div>
            <fieldset className="divide-y divide-window-border">
              <legend className="sr-only">
                The fields of the user, each with the claim that fills it and what Acme ID sends
              </legend>
              {PROPERTIES.flatMap((property) => {
                const claim = state.mapping[property];
                const verifier = VERIFIED_CLAIMS[property];
                const value = claim ? (state.sent[claim] ?? kept[claim] ?? "") : "";
                const rows = [
                  <FieldRow
                    key={property}
                    property={property}
                    claim={claim}
                    sent={claim !== undefined && state.sent[claim] !== undefined}
                    value={String(value)}
                    inSchema={state.inSchema[property]}
                    onClaim={(next) =>
                      update((current) => ({
                        ...current,
                        mapping: { ...current.mapping, [property]: next },
                      }))
                    }
                    onSent={(sent) => claim && setSent(claim, sent)}
                    onValue={(next) => claim && setValue(claim, next)}
                    onSchema={(inSchema) =>
                      update((current) => ({
                        ...current,
                        inSchema: { ...current.inSchema, [property]: inSchema },
                      }))
                    }
                  />,
                ];
                if (verifier)
                  rows.push(
                    <VerifiedRow
                      key={verifier}
                      property={property}
                      claim={verifier}
                      sent={state.sent[verifier] !== undefined}
                      value={(state.sent[verifier] ?? kept[verifier]) !== false}
                      onSent={(sent) => setSent(verifier, sent)}
                      onValue={(next) => setValue(verifier, next)}
                    />,
                  );
                return rows;
              })}
            </fieldset>
          </Window>
        </div>
        <span
          aria-hidden="true"
          className="flex items-center justify-center text-text-muted text-xl leading-none lg:mt-40"
        >
          <span className="lg:hidden">↓</span>
          <span className="max-lg:hidden">→</span>
        </span>
        <div className="flex min-w-0 flex-col gap-3">
          {userWindow}
          <div aria-live="polite" className="min-h-12 text-pretty text-sm leading-6">
            <OutcomeLine outcome={outcome} />
          </div>
        </div>
      </div>
      <p className="mt-4 text-pretty text-text-muted text-xs leading-5">
        As it opens, a recorded sign-in with CLI 0.10.0. Edit it, and the result follows Zitadel's
        mapping rules.
      </p>
      <div className="mt-5 flex flex-wrap items-start gap-x-8 gap-y-3">
        <Fold label="The connection file it edits" className="open:w-full open:max-w-xl">
          {connectionWindow}
        </Fold>
        {runs && runs.length > 0 && <RunsFold runs={runs} className="open:w-full open:max-w-3xl" />}
      </div>
    </div>
  );
}
