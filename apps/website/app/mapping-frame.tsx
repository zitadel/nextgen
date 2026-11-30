"use client";

import { Fragment, type ReactNode, useId, useState } from "react";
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
  UNIQUE,
  VERIFIED_CLAIMS,
} from "./showcase/acme-mapping";
import { WINDOW_INSET, Window } from "./window";

// The claims a property can map to: every string claim, not the flag that
// verifies the email.
const STRING_CLAIMS = CLAIMS.filter((claim) => claim !== "email_verified");

const CONTROL =
  "rounded-md border border-border-primary bg-background px-2 py-1 font-mono text-text-primary text-xs leading-5 outline-none transition-colors focus-visible:outline-2 focus-visible:outline-text-primary focus-visible:outline-offset-1 disabled:opacity-40 motion-reduce:transition-none";
const CHECK =
  "size-4 shrink-0 cursor-pointer accent-text-primary focus-visible:outline-2 focus-visible:outline-text-primary focus-visible:outline-offset-2";

/** A JSON value, coloured as the docs' code is: keys, strings, and true or false. */
function JsonText({ value }: { value: unknown }) {
  const lines = JSON.stringify(value, null, 2).split("\n");
  return lines.map((line, index) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one rendering, never reordered
    <Fragment key={index}>
      {index > 0 && "\n"}
      {line.split(/("(?:[^"\\]|\\.)*"(?:\s*:)?|\btrue\b|\bfalse\b)/).map((part, at) => {
        if (part.endsWith(":"))
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <Fragment key={at}>
              <span className="text-(--zl-shiki-token-keyword)">{part.slice(0, -1)}</span>:
            </Fragment>
          );
        if (part.startsWith('"'))
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <span key={at} className="text-(--zl-shiki-token-string)">
              {part}
            </span>
          );
        if (part === "true" || part === "false")
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the tokens of one line
            <span key={at} className="text-(--zl-shiki-token-constant)">
              {part}
            </span>
          );
        return part;
      })}
    </Fragment>
  ));
}

/** A window of JSON, its lines wrapping inside it. */
function JsonWindow({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <Window title={title}>
      <pre
        className={`whitespace-pre-wrap break-words py-4 font-mono text-(--zl-shiki-foreground) text-[0.6875rem] leading-5 sm:text-xs ${WINDOW_INSET}`}
      >
        <code>{children}</code>
      </pre>
    </Window>
  );
}

/** One claim Acme ID sends: a switch for whether it sends it, its name, and its value to edit. */
function ClaimRow({
  claim,
  value,
  onUnsend,
  onValue,
}: {
  claim: Claim;
  value: string | boolean | undefined;
  onUnsend: () => void;
  onValue: (value: string | boolean) => void;
}) {
  const id = useId();
  const sent = value !== undefined;
  const [kept, setKept] = useState<string | boolean>(
    value ?? (claim === "email_verified" ? true : ""),
  );
  const shown = sent ? value : kept;
  return (
    <div
      className={`grid grid-cols-[auto_7.5rem_minmax(0,1fr)] items-center gap-x-3 py-2 ${WINDOW_INSET}`}
    >
      <input
        type="checkbox"
        checked={sent}
        aria-label={`Acme ID sends ${claim}`}
        onChange={(event) => {
          if (event.target.checked) {
            onValue(kept);
          } else {
            if (value !== undefined) setKept(value);
            onUnsend();
          }
        }}
        className={CHECK}
      />
      <label
        htmlFor={id}
        className={`truncate font-mono text-xs leading-5 ${sent ? "text-text-primary" : "text-text-muted line-through"}`}
      >
        {claim}
      </label>
      {claim === "email_verified" ? (
        <select
          id={id}
          value={String(shown)}
          disabled={!sent}
          onChange={(event) => onValue(event.target.value === "true")}
          className={CONTROL}
        >
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      ) : (
        <input
          id={id}
          type="text"
          value={String(shown)}
          disabled={!sent}
          spellCheck={false}
          autoComplete="off"
          onChange={(event) => onValue(event.target.value)}
          className={`min-w-0 ${CONTROL}`}
        />
      )}
    </div>
  );
}

/** One property of the user: its name, the claim that fills it, and whether the schema has it. */
function PropertyRow({
  property,
  claim,
  inSchema,
  onClaim,
  onSchema,
}: {
  property: Property;
  claim: Claim | undefined;
  inSchema: boolean;
  onClaim: (claim: Claim | undefined) => void;
  onSchema: (inSchema: boolean) => void;
}) {
  const id = useId();
  const required = REQUIRED.includes(property);
  return (
    <div
      className={`grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 py-2.5 ${WINDOW_INSET}`}
    >
      <label
        htmlFor={id}
        className={`flex min-w-0 items-center gap-1.5 font-mono text-xs leading-5 ${inSchema ? "text-text-primary" : "text-text-muted line-through"}`}
      >
        <span className="truncate">{property}</span>
        {required && (
          <>
            <span aria-hidden="true" className="text-diff-removed">
              *
            </span>
            <span className="sr-only">required</span>
          </>
        )}
        {UNIQUE.includes(property) && (
          <span className="rounded border border-border-primary px-1 text-[0.625rem] text-text-muted leading-4">
            unique
          </span>
        )}
      </label>
      <select
        id={id}
        value={claim ?? ""}
        onChange={(event) => onClaim((event.target.value || undefined) as Claim | undefined)}
        aria-label={`The claim that fills ${property}`}
        className={CONTROL}
      >
        <option value="">no claim</option>
        {STRING_CLAIMS.map((option) => (
          <option key={option} value={option}>
            {option}
          </option>
        ))}
      </select>
      {required ? (
        <span className="col-span-2 text-[0.6875rem] text-text-muted leading-4">
          The identifier: required, so always in the schema.
        </span>
      ) : (
        <label className="col-span-2 flex w-fit cursor-pointer items-center gap-2 text-[0.6875rem] text-text-muted leading-4">
          <input
            type="checkbox"
            checked={inSchema}
            onChange={(event) => onSchema(event.target.checked)}
            className={CHECK}
          />
          In the schema
        </label>
      )}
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
 * Social login's picture, the mapping: what the made-up Acme ID sends at a
 * first sign-in, each claim switchable and editable; the user schema's
 * properties, each filled from the claim you pick, which edits claim_mapping;
 * and what comes of it: the connection file's mapping, the user as `user
 * get` prints it, and one line. It opens, server-rendered, on the recorded
 * sign-in; every edit is worked out by showcase/acme-mapping.ts' rules.
 * With `still`, for the front page, it is the recorded state alone.
 */
export function MappingFrame({ still = false }: { still?: boolean }) {
  const [state, setState] = useState<MappingState>(RECORDED);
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
  const results = (
    <div className="flex min-w-0 flex-col gap-4">
      {connectionWindow}
      {userWindow}
      <div aria-live="polite" className="min-h-12 text-pretty text-sm leading-6">
        <OutcomeLine outcome={outcome} />
      </div>
    </div>
  );

  if (still)
    return (
      <div className="grid items-start gap-4 sm:grid-cols-2">
        {userWindow}
        {connectionWindow}
      </div>
    );

  const update = (change: (current: MappingState) => MappingState) => setState(change);
  return (
    <div>
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.1fr)] lg:items-start">
        <Window title="Acme ID sends">
          <fieldset className="divide-y divide-window-border py-1">
            <legend className="sr-only">The claims Acme ID sends at a first sign-in</legend>
            {CLAIMS.map((claim) => (
              <ClaimRow
                key={claim}
                claim={claim}
                value={state.sent[claim]}
                onUnsend={() =>
                  update((current) => {
                    const next = { ...current.sent };
                    delete next[claim];
                    return { ...current, sent: next };
                  })
                }
                onValue={(value) =>
                  update((current) => ({ ...current, sent: { ...current.sent, [claim]: value } }))
                }
              />
            ))}
          </fieldset>
        </Window>
        <Window title="Your user · human-user">
          <fieldset className="divide-y divide-window-border py-1">
            <legend className="sr-only">
              The user schema's properties and the claims that fill them
            </legend>
            {PROPERTIES.map((property) => (
              <PropertyRow
                key={property}
                property={property}
                claim={state.mapping[property]}
                inSchema={state.inSchema[property]}
                onClaim={(claim) =>
                  update((current) => ({
                    ...current,
                    mapping: { ...current.mapping, [property]: claim },
                  }))
                }
                onSchema={(inSchema) =>
                  update((current) => ({
                    ...current,
                    inSchema: { ...current.inSchema, [property]: inSchema },
                  }))
                }
              />
            ))}
          </fieldset>
        </Window>
        {results}
      </div>
      <p className="mt-4 text-pretty text-text-muted text-xs leading-5">
        As it opens, a recorded sign-in with CLI 0.10.0. Edit it, and the result follows Zitadel's
        mapping rules.
      </p>
    </div>
  );
}
