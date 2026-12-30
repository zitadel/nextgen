/**
 * What a check that did not pass means, in words a person can act on, and
 * what would fix it where that is known.
 *
 * It is one table for the whole engine. A failure is made with the facts of
 * what happened and looked up here by those facts; no wording is derived by
 * reading another message back. Every sentence is written by hand for one
 * known shape of failure, so nothing here decides a verdict and nothing is
 * generated. A shape the table does not know keeps the engine's own reason
 * as its explanation and gets no fix.
 */

import type { AppSettings } from "./app/settings";
import { PAGE_WALKS } from "./app/explain";
import { CALL_WALKS } from "./calls/explain";
import { CHECKS_FILE } from "./configuration";
import type { Credential, StuckStep } from "./login";
import { MFA_REFUSAL } from "./rules";

/** What a failed or unverified check means, and what would fix it. */
export interface Explanation {
  /** What happened and why it matters, in a sentence or two. */
  explanation: string;
  /** What to change so that the check passes. Left out where the table knows no fix. */
  suggestedFix?: string;
}

/**
 * Where the things an explanation points at live in the configuration that
 * was checked, so that a fix can name the file to open. Paths are relative
 * to the folder that holds `.zitadel/`.
 */
export interface Places {
  /** The file of the flow that defines a step, by the step's name. */
  flows: ReadonlyMap<string, string>;
  /** The file of a connection, by its slug. */
  connections: ReadonlyMap<string, string>;
  /** The file of the schema people sign in with. */
  schema?: string;
  /** The app whose pages were walked, when it draws the login itself. */
  app?: AppSettings;
  /** Whether the sign-in calls were walked, which no file of a flow is behind. */
  calls?: true;
}

const AUTHENTICATION_POLICY = ".zitadel/policies/authentication.json";

/** What the login asks people on. A stored flow has steps, and any other login has pages. */
export const screenOf = ({ app, calls }: Places): string => (app || calls ? "page" : "step");

/** The flow file a step lives in; the only flow file when the step is not known. */
function flowFile(places: Places, step?: string): string {
  const named = step === undefined ? undefined : places.flows.get(step);
  if (named) {
    return named;
  }
  const files = [...new Set(places.flows.values())];
  return files.length === 1 && files[0] ? files[0] : "the flow under .zitadel/flows/";
}

function connectionFile(places: Places, slug: string): string {
  return places.connections.get(slug) ?? `.zitadel/connections/${slug}.json`;
}

/** `a`, `a and b`, `a, b and c`. */
function listed(items: readonly string[]): string {
  return items.length < 2 ? items.join("") : `${items.slice(0, -1).join(", ")} and ${items.at(-1)}`;
}

/** `"a"`, `"a" and "b"`, `"a", "b" and "c"`. */
function quoted(names: readonly string[]): string {
  return listed(names.map((name) => `"${name}"`));
}

/** Words quoted as they came, ended with a full stop when they have none. */
function ended(text: string): string {
  const trimmed = text.trim();
  if (trimmed === "") {
    return "no reason given.";
  }
  return /[.!?]$/.test(trimmed) ? trimmed : `${trimmed}.`;
}

/** The engine's own words as a sentence: capitalised, with a full stop. */
function sentence(text: string): string {
  const closed = ended(text);
  return closed.charAt(0).toUpperCase() + closed.slice(1);
}

/** The engine's own words as the explanation, where the table has no better ones. */
export function inItsOwnWords(text: string): Explanation {
  return { explanation: sentence(text) };
}

/** Several findings on one check, read as one: the sentences in order. */
export function together(parts: readonly Explanation[]): Explanation | undefined {
  if (parts.length === 0) {
    return undefined;
  }
  const fixes = [...new Set(parts.map((part) => part.suggestedFix).filter((fix) => fix))];
  return {
    explanation: [...new Set(parts.map((part) => part.explanation))].join(" "),
    ...(fixes.length > 0 ? { suggestedFix: fixes.join(" ") } : {}),
  };
}

/** A walk that did not end the way its check needs, with what explaining it takes. */
export interface WalkFailure {
  /** How the walk stopped. */
  stopped: "refused" | "stuck" | "broken";
  /** The walk's own words: the explanation of a shape the table does not know. */
  failure: string;
  /** The person got a session all the same, though not the way they came for. */
  signedIn: boolean;
  /** The purpose no flow serves, when the server would not start one. */
  closed?: "login" | "register";
  stuck?: StuckStep;
  /** The connection the person came to sign in with. */
  provider?: {
    slug: string;
    /** Whether the configuration the walk ran under has the connection. */
    configured: boolean;
    /** The properties it filled: the mapped claims it sent. */
    supplies: readonly string[];
  };
  /** The properties the schema requires of a user. */
  required: readonly string[];
  places: Places;
}

export interface WalkRow {
  /** The shape of failure the row is for; names it in the tests. */
  shape: string;
  when(failure: WalkFailure): boolean;
  say(failure: WalkFailure): Explanation;
}

const refusedWith = (failure: WalkFailure, error: string): boolean =>
  failure.stuck?.why === "refused" && failure.stuck.error === error;

const offers = (stuck: StuckStep, kind: string): boolean =>
  stuck.offers.some((action) => action.kind === kind);

/** What a step that takes a credential asks for, read off its fields. */
const asksFor = (stuck: StuckStep): string =>
  stuck.fields.some((field) => /(^|[#/.])password$/i.test(field)) ? "a password" : "a passkey";

/**
 * The shapes a walk fails in, most specific first: the first row that fits
 * explains it.
 */
const WALKS: readonly WalkRow[] = [
  {
    shape: "there is no flow at all",
    when: (failure) => failure.closed !== undefined && failure.places.flows.size === 0,
    say: ({ closed }) => ({
      explanation: `This configuration has no flow, so the login Zitadel serves lets nobody ${
        closed === "register" ? "sign up" : "sign in"
      }.`,
      suggestedFix: `If your app draws its own login, name it in ${CHECKS_FILE} and the checks walk its pages instead: { "app": { "command": "npm run build && npm start", "sign_in": "/sign-in", "sign_up": "/sign-up", "account": "/account" } }. If it does not, add a flow under .zitadel/flows/.`,
    }),
  },
  {
    shape: "sign-up is closed",
    when: (failure) => failure.closed === "register",
    say: ({ places }) => ({
      explanation:
        'No flow in this configuration serves sign-up (the "register" purpose), so a new person has nowhere to create an account.',
      suggestedFix: `If sign-up is meant to be closed, accept this check by name and promise it in ${CHECKS_FILE}, so that it stays closed: { "name": "no-self-registration", "who": "new", "does": "sign_up", "ends": "refused" }. If it is not, put the "register" entry back under "purposes" in ${flowFile(places)}.`,
    }),
  },
  {
    shape: "sign-in is closed",
    when: (failure) => failure.closed === "login",
    say: ({ places }) => ({
      explanation:
        'No flow in this configuration serves sign-in (the "login" purpose), so nobody can sign in.',
      suggestedFix: `Put a "login" entry under "purposes" in ${flowFile(places)}, naming the step sign-in starts on.`,
    }),
  },
  {
    shape: "the walk broke",
    when: (failure) => failure.stopped === "broken",
    say: ({ failure }) => ({
      explanation: `The walk broke before it reached an answer (${failure}). That says nothing about the login itself.`,
      suggestedFix: "Run the checks again. If it breaks the same way, the server's log says why.",
    }),
  },
  {
    shape: "got in without the provider",
    when: (failure) => failure.signedIn && failure.provider !== undefined,
    say: ({ provider, places }) => ({
      explanation: `No step on the way offered ${provider?.slug}, and the flow let the person in without it. Whoever comes to sign in with ${provider?.slug} never sees it.`,
      suggestedFix: `Add "${provider?.slug}" to "sso_providers" of the step sign-in starts on, in ${flowFile(places)}.`,
    }),
  },
  {
    shape: "the provider is gone",
    when: (failure) => failure.stuck?.why === "provider" && failure.provider?.configured === false,
    say: ({ provider, stuck, places }) => ({
      explanation: `This configuration has no ${provider?.slug} connection, so no step offers it. Someone whose account came from ${provider?.slug} has nothing to give when step "${stuck?.step}" asks for ${stuck ? asksFor(stuck) : "a credential"}.`,
      suggestedFix: `Keep ${connectionFile(places, provider?.slug ?? "")} until these people have another way in.`,
    }),
  },
  {
    shape: "the provider is not offered",
    when: (failure) => failure.stuck?.why === "provider" && failure.provider !== undefined,
    say: ({ provider, stuck, places }) => ({
      explanation: `No step offers ${provider?.slug} before step "${stuck?.step}" asks for ${stuck ? asksFor(stuck) : "a credential"}. Someone who signs in with ${provider?.slug} has none to give.`,
      suggestedFix: `Add "${provider?.slug}" to "sso_providers" of a step that comes before "${stuck?.step}" in ${flowFile(places, stuck?.step)}.`,
    }),
  },
  {
    shape: "a passkey is required and cannot be created",
    when: (failure) =>
      refusedWith(failure, MFA_REFUSAL) &&
      failure.stuck !== undefined &&
      failure.stuck.lacks.includes("passkey") &&
      !offers(failure.stuck, "passkey_register"),
    say: ({ stuck, places }) => ({
      explanation: `Step "${stuck?.step}" asks for a passkey. This person has none, and the step offers no way to create one. MFA is on, so the server refuses to finish the sign-in without it (${MFA_REFUSAL}).`,
      suggestedFix: `Add an action of kind "passkey_register" to step "${stuck?.step}" in ${flowFile(places, stuck?.step)}, with a transition for it, so that someone without a passkey can create one there.`,
    }),
  },
  {
    shape: "the flow ends without a second factor",
    when: (failure) => refusedWith(failure, MFA_REFUSAL),
    say: ({ stuck, places }) => ({
      explanation: `MFA is on, and the sign-in reached the end of the flow on step "${stuck?.step}" without a second factor, so the server refused to finish it (${MFA_REFUSAL}).`,
      suggestedFix: `Give the flow in ${flowFile(places, stuck?.step)} a step on which this person can use or create a second factor before it ends.`,
    }),
  },
  {
    shape: "the provider's user cannot be created",
    when: (failure) => refusedWith(failure, "error.sso_user_cannot_be_created"),
    say: ({ stuck, provider, required, places }) => {
      const slug = provider?.slug ?? "the provider";
      const missing = required.filter(
        (name) => !stuck?.fields.includes(name) && !provider?.supplies.includes(name),
      );
      if (missing.length === 0) {
        return {
          explanation: `The server cannot create the user on step "${stuck?.step}" from what ${slug} sent and the step collected (error.sso_user_cannot_be_created): a required property is still missing, or the schema rejects a value ${slug} verified.`,
          suggestedFix: `Compare "required" in ${places.schema ?? "the user schema"} with the "fields" of step "${stuck?.step}" and the "claim_mapping" of the connection.`,
        };
      }
      const it = missing.length === 1 ? "it" : "them";
      return {
        explanation: `A sign-up with ${slug} cannot create the user on step "${stuck?.step}": the schema requires ${quoted(missing)}, which neither the step asks for nor ${slug} supplies (error.sso_user_cannot_be_created).`,
        suggestedFix: `Add ${quoted(missing)} to "fields" of step "${stuck?.step}" in ${flowFile(places, stuck?.step)}, or map a claim that ${slug} sends to ${it} under "claim_mapping" in ${connectionFile(places, slug)}.`,
      };
    },
  },
  {
    shape: "the connection does not create users",
    when: (failure) => refusedWith(failure, "error.sso_creation_disabled"),
    say: ({ stuck, provider, places }) => {
      const slug = provider?.slug ?? "the provider";
      return {
        explanation: `The ${slug} connection does not create users ("provisioning.creation" is "disabled"), so someone new who comes with ${slug} is turned away on step "${stuck?.step}" (error.sso_creation_disabled).`,
        suggestedFix: `Set "provisioning.creation" to "auto" in ${connectionFile(places, slug)}. If new people are not meant to come in this way, promise the refusal in ${CHECKS_FILE} instead.`,
      };
    },
  },
  {
    shape: "the provider's user has no account and the step sends them nowhere",
    when: (failure) => refusedWith(failure, "error.sso_user_not_found"),
    say: ({ stuck, provider, places }) => {
      const slug = provider?.slug ?? "the provider";
      return {
        explanation: `${slug} knows the person and the project has no account for them, and step "${stuck?.step}" has no "sso_user_not_found" transition to send them on (error.sso_user_not_found).`,
        suggestedFix: `Add an "sso_user_not_found" transition to step "${stuck?.step}" in ${flowFile(places, stuck?.step)}, to the step that completes a sign-up with a provider.`,
      };
    },
  },
  {
    shape: "the account is not found",
    when: (failure) => refusedWith(failure, "error.user_not_found"),
    say: ({ stuck, places }) => ({
      explanation: `The server found no account for what the person entered on step "${stuck?.step}", and the step has no "user_not_found" transition to send them on (error.user_not_found).`,
      suggestedFix: `Check that step "${stuck?.step}" in ${flowFile(places, stuck?.step)} still asks for the property that ${places.schema ?? "the user schema"} names in "x-identifier".`,
    }),
  },
  {
    shape: "a step refused what the person did",
    when: (failure) => failure.stuck?.why === "refused",
    say: ({ stuck }) => ({
      explanation: `The server refused what the person did on step "${stuck?.step}" (${stuck?.error ?? "no reason given"}).`,
    }),
  },
  {
    shape: "a step asks for a password the person does not have",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("password"),
    say: ({ stuck, places }) => ({
      explanation: `Step "${stuck?.step}" asks for a password, which this person does not have, and offers nothing else they could use.`,
      ...(stuck && !offers(stuck, "passkey")
        ? {
            suggestedFix: `Add an action of kind "passkey" to step "${stuck.step}", or to a step before it, in ${flowFile(places, stuck.step)}, so that someone without a password can use their passkey.`,
          }
        : {}),
    }),
  },
  {
    shape: "a step takes only a passkey the person does not have",
    when: (failure) => failure.stuck?.why === "nothing" && failure.stuck.lacks.includes("passkey"),
    say: ({ stuck, places }) => ({
      explanation: `Step "${stuck?.step}" takes only a passkey, which this person does not have, and offers no way to create one or to go on without it.`,
      suggestedFix: `Add an action of kind "passkey_register" to step "${stuck?.step}" in ${flowFile(places, stuck?.step)}, with a transition for it.`,
    }),
  },
];

/** The names of the shapes each table of walks knows, in the order it tries them. */
export const WALK_SHAPES: readonly string[] = WALKS.map((row) => row.shape);
export const PAGE_SHAPES: readonly string[] = PAGE_WALKS.map((row) => row.shape);
export const CALL_SHAPES: readonly string[] = CALL_WALKS.map((row) => row.shape);

/** Explain a walk that did not end the way its check needs. */
export function explainWalk(failure: WalkFailure): Explanation & { shape?: string } {
  const { app, calls } = failure.places;
  const rows = app ? PAGE_WALKS : calls ? CALL_WALKS : WALKS;
  const row = rows.find((candidate) => candidate.when(failure));
  return row ? { ...row.say(failure), shape: row.shape } : inItsOwnWords(failure.failure);
}

/** What a session came to that its check does not accept, though the person got in. */
export type Finding =
  | { kind: "other_account" }
  | { kind: "other_way"; meant: readonly string[]; methods: readonly string[] }
  | { kind: "one_factor"; methods: readonly string[] }
  | { kind: "missing_property"; property: string; provider?: string }
  | {
      kind: "claim";
      property: string;
      claim: string;
      /** The connection's slug. */
      provider: string;
      /** What the provider is called: its template, or the slug. */
      providerName: string;
      /**
       * Why the claim did not land. `never`: the provider does not send it.
       * `scope`: it sends it only for a scope the connection does not ask
       * for. `differs`: it was sent, and the user holds something else.
       */
      why: "never" | "scope" | "differs";
      /** The scope that brings the claim, for `scope`. */
      scope?: string;
      /** The claims the provider does send, for `never`. */
      sends?: readonly string[];
      /** The step that made the person type the property. */
      askedOn?: string;
      /** Whether the user holds a value in the property all the same. */
      filled: boolean;
    };

const SECOND_FACTOR_FIRST =
  "Have the app treat someone as signed in only once Zitadel says nothing is missing from their sign-in.";

const WAY_NAMES: Record<string, string> = {
  password: "a password",
  passkey: "a passkey",
  sso: "their provider",
};

/** Explain one thing wrong with a session the person did get. */
export function explainFinding(finding: Finding, places: Places): Explanation {
  switch (finding.kind) {
    case "other_account":
      return {
        explanation:
          "The sign-in ended in another account than the one the person made at sign-up. To them, their account is gone.",
      };
    case "other_way":
      return {
        explanation: `The person was meant to get in with ${finding.meant
          .map((way) => WAY_NAMES[way] ?? way)
          .join(" or ")}, and the session was made with ${
          finding.methods.join(" + ") || "no factor"
        } instead.`,
      };
    case "one_factor":
      return {
        explanation: `MFA is on, and the session holds only ${
          finding.methods.join(" + ") || "the identifier"
        }: ${
          places.app
            ? "the app let the person in before they showed a second factor"
            : `${places.calls ? "the sign-in" : "the flow"} ended without a second factor and the server let it through`
        }.`,
        ...(places.app ? { suggestedFix: SECOND_FACTOR_FIRST } : {}),
      };
    case "missing_property": {
      const schema = places.schema ?? "the user schema";
      return {
        explanation: `The new user has no "${finding.property}", which ${schema} requires: no ${screenOf(places)} of sign-up asks for it${
          finding.provider ? ` and ${finding.provider} does not supply it` : ""
        }.`,
        suggestedFix:
          places.app || places.calls
            ? `Ask for "${finding.property}" when people sign up, or take it out of "required" in ${schema}.`
            : `Add "${finding.property}" to "fields" of a step people pass when they sign up, or take it out of "required" in ${schema}.`,
      };
    }
    case "claim":
      return explainClaim(finding, places);
  }
}

function explainClaim(finding: Extract<Finding, { kind: "claim" }>, places: Places): Explanation {
  const { property, claim, provider, providerName, askedOn } = finding;
  const file = connectionFile(places, provider);
  const kind = screenOf(places);
  const consequence = askedOn
    ? ` and the person has to type it on ${kind} "${askedOn}"`
    : finding.filled
      ? ""
      : " and it stays empty";
  if (finding.why === "scope") {
    return {
      explanation: `${providerName} sends the claim "${claim}" only for the "${finding.scope}" scope, which "oidc.scopes" of the connection does not ask for, so ${provider} never fills "${property}"${consequence}.`,
      suggestedFix: `Add "${finding.scope}" to "oidc.scopes" in ${file}.`,
    };
  }
  if (finding.why === "never") {
    const sends = finding.sends ?? [];
    return {
      explanation: `"${property}" is mapped to the claim "${claim}", which ${providerName} does not send, so ${provider} never fills it${consequence}.`,
      suggestedFix: `In ${file}, map "${property}" to a claim ${providerName} sends${
        sends.length > 0 ? `: ${sends.join(", ")}` : ""
      }.`,
    };
  }
  return {
    explanation: `${provider} sent the claim "${claim}", and the user ended up with another value in "${property}"${
      askedOn ? `: ${kind} "${askedOn}" had the person type it` : ""
    }.`,
  };
}

/**
 * Explain a configuration the server would not take. What the deploy suggests
 * doing about it is the fix for the change only: the configuration from before
 * the change is history, and nobody is asked to edit that.
 */
export function explainApply(
  phase: "before" | "change" | "revert",
  detail: string,
  fix?: string,
): Explanation {
  const said = ended(detail);
  switch (phase) {
    case "before":
      return {
        explanation: `The server refused the configuration from before the change, so there is nothing to compare the change with. It said: ${said}`,
        suggestedFix: "Compare with a baseline the server accepts.",
      };
    case "revert":
      return {
        explanation: `The server refused to take the configuration from before the change back, so a revert of this change would fail the same way. It said: ${said}`,
      };
    default:
      return {
        explanation: `The server refused the change, so nothing could be checked on it. It said: ${said}`,
        ...(fix === undefined ? {} : { suggestedFix: ended(fix) }),
      };
  }
}

/** Explain what a change takes away: a protection, or a way in. */
export function explainRemoval(removal: { connection?: string; schema?: string }): Explanation {
  if (removal.schema) {
    return {
      explanation: `The change removes the ${removal.schema} schema. Whoever has their account under it is locked out from then on, whatever they hold.`,
      suggestedFix: `Keep the schema with "objectType": "${removal.schema}" under .zitadel/schemas/ until those people have an account under another one.`,
    };
  }
  if (removal.connection) {
    return {
      explanation: `The change removes the ${removal.connection} connection. Whoever signed up with ${removal.connection} and has no other way in is locked out from then on.`,
      suggestedFix: "Keep the connection until those people have another way in.",
    };
  }
  return {
    explanation: `The change turns MFA off ("mfa_enforced" in ${AUTHENTICATION_POLICY}). From then on one factor gets anyone in.`,
    suggestedFix: `Keep "mfa_enforced" set to true in ${AUTHENTICATION_POLICY}.`,
  };
}

/** Explain why nobody from before the change could be tried with. */
export function explainNobodyBefore(how: string, failure: string | undefined): Explanation {
  return {
    explanation: `Nobody could sign up ${how} under the configuration before the change (${
      failure ?? "no reason given"
    }), so this run has nobody who did to sign in again. It says nothing about the people who signed up ${how} earlier.`,
    suggestedFix: `Compare with an older baseline under which sign-up ${how} worked, or if sign-up ${how} is closed on purpose, promise "ends": "refused" in ${CHECKS_FILE}.`,
  };
}

/** Explain a profile whose person the run could not make. */
export function explainNobodyToSeed(phrase: string, failure: string | undefined): Explanation {
  return {
    explanation: `The run could not create a user who holds ${phrase} through the API (${
      failure ?? "no reason given"
    }), so nobody like that tried to sign in.`,
  };
}

/** Explain the floor check when it did not show that MFA holds. */
export function explainFloor(attempt: {
  status: "failed" | "unverified";
  methods: readonly string[];
  skippedAt?: string;
  failure?: string;
  places: Places;
}): Explanation {
  const { skippedAt, places } = attempt;
  const session = attempt.methods.join(" + ") || "the identifier";
  if (attempt.status === "failed" && places.app) {
    const how =
      attempt.methods.length > 0 ? `with only ${session}` : "before Zitadel had a session for them";
    return {
      explanation: skippedAt
        ? `MFA is on, and someone who took the skip link on page "${skippedAt}" got in ${how}. The second factor can be skipped.`
        : `MFA is on, and the app let someone in ${how}. They had not shown a second factor yet.`,
      suggestedFix: SECOND_FACTOR_FIRST,
    };
  }
  if (attempt.status === "failed" && places.calls) {
    return {
      explanation: `MFA is on, and the server gave someone a session with only ${session}.`,
    };
  }
  if (attempt.status === "failed") {
    return skippedAt
      ? {
          explanation: `MFA is on, and someone who took the skip link on step "${skippedAt}" got a session with only ${session}. The second factor can be skipped.`,
          suggestedFix: `Take the skip action off step "${skippedAt}" in ${flowFile(places, skippedAt)}, or point it at a step that still asks for a second factor.`,
        }
      : {
          explanation: `MFA is on, and a sign-up ended in a session with only ${session}: no step asked for a second factor.`,
          suggestedFix: `Give the flow in ${flowFile(places)} a step on which people use or create a second factor before it ends.`,
        };
  }
  const stopped = attempt.failure ?? "no reason given";
  return {
    explanation: skippedAt
      ? `After ${
          places.calls
            ? "someone gave the first factor again"
            : `the skip link on ${screenOf(places)} "${skippedAt}"`
        } the sign-in stopped for another reason than the MFA refusal (${stopped}), so this run does not show that MFA holds.`
      : `The sign-in stopped before ${
          places.calls ? "anyone came to a second factor" : "any skip link could be tried"
        } (${stopped}), so this run does not show that MFA holds.`,
    suggestedFix:
      "Fix what stops the sign-in first. The check can tell once someone gets as far as the second factor.",
  };
}

/** Explain an accept that covers nothing. */
export function explainStaleAccept(id: string): Explanation {
  return {
    explanation: `Nothing named "${id}" failed or was left unverified in this run, so the accept covers nothing. Left in place, it would hide the next real failure of that check.`,
    suggestedFix: `Drop the accept for "${id}".`,
  };
}

/** Explain why a promise the change drops fails while it still holds. */
export function explainRemovedPromise(name: string): Explanation {
  return {
    explanation: `checks.json made the promise "${name}" before the change, and the change removes it. It still holds, but a promise that goes is a change a reviewer must see, so it fails until it is accepted by name.`,
    suggestedFix: `Keep "${name}" in .zitadel/checks.json, or accept dropping it with --accept promise:${name}.`,
  };
}

/** Explain the lockout a revert brings on the people a new connection let in. */
export function explainRevertedConnection(slug: string): Explanation {
  return {
    explanation: `A revert takes the ${slug} connection away again. Whoever signed up with it while the change was live has no other way in until it is back.`,
  };
}

/** What to do about someone who got further than a promise allows. */
const KEEP_OUT = `Close that way in: "open": false in .zitadel/policies/sign_up.json closes sign-up for every login. If the promise is over instead, accept this check by name and take the promise out of ${CHECKS_FILE}.`;

/** How a promise is broken by what a walk came to. */
export type PromiseBreak =
  | { kind: "got_in"; session: string; by?: string }
  | { kind: "lost" }
  | { kind: "created"; why: string }
  | { kind: "not_enrolled"; credential: Credential; session: string }
  | { kind: "not_from_provider"; property: string; askedOn?: string; connection?: string }
  | { kind: "factors"; got: string; wanted: string; session: string }
  | { kind: "mfa_off" }
  | { kind: "nobody"; why: string };

/** Explain one way a promise is broken. */
export function explainPromiseBreak(broken: PromiseBreak, places: Places): Explanation {
  switch (broken.kind) {
    case "got_in":
      return {
        explanation: `The promise says this must end in a refusal, and the person got in${broken.by ?? ""} (signed in with ${broken.session}).`,
        suggestedFix: KEEP_OUT,
      };
    case "lost":
      return {
        explanation:
          "The promise says this must end in a refusal, and Zitadel signed the person in. Only the app did not let them in, which keeps nobody out: the session is theirs all the same.",
        suggestedFix: KEEP_OUT,
      };
    case "created":
      return {
        explanation: `The promise says this must end in a refusal, and the person has an account now. They did not get in this time (${broken.why}), and can try again.`,
        suggestedFix: KEEP_OUT,
      };
    case "not_enrolled":
      return {
        explanation: `The person got in without creating a ${broken.credential} (signed in with ${broken.session}): no ${screenOf(places)} on the way had them create one.`,
        suggestedFix: places.app
          ? `Have the app offer to create a ${broken.credential} to these people when they sign in.`
          : places.calls
            ? broken.credential === "passkey"
              ? `Require a second factor ("mfa_enforced" in ${AUTHENTICATION_POLICY}): the sign-in then has everyone without one create a passkey.`
              : "Have the app offer to choose a password to these people."
            : broken.credential === "passkey"
              ? `Add an action of kind "passkey_register" to a step these people pass when they sign in, in ${flowFile(places)}.`
              : `Add a step to ${flowFile(places)} that has these people choose a password when they sign in.`,
      };
    case "not_from_provider": {
      const file = broken.connection ? connectionFile(places, broken.connection) : undefined;
      return {
        explanation: broken.askedOn
          ? `"${broken.property}" did not come from the provider: the person had to type it on ${screenOf(places)} "${broken.askedOn}".`
          : `"${broken.property}" did not come from the provider: no claim landed in it.`,
        suggestedFix: `Map a claim the provider sends to "${broken.property}" under "claim_mapping"${
          file ? ` in ${file}` : " of the connection"
        }.`,
      };
    }
    case "factors":
      return {
        explanation: `The sign-in ended on ${broken.got} (${broken.session}), and the promise asks for ${broken.wanted}.`,
      };
    case "mfa_off":
      return {
        explanation:
          "MFA is off in this configuration, so the server holds nobody to two factor types.",
        suggestedFix: `Set "mfa_enforced" to true in ${AUTHENTICATION_POLICY}.`,
      };
    case "nobody":
      return {
        explanation: `${sentence(broken.why)} The promise says these people get in, so it is not kept.`,
        suggestedFix: `Bring back the way in the promise is about. If the promise is over instead, accept this check by name and take it out of ${CHECKS_FILE}.`,
      };
  }
}

/**
 * Say which checks an explanation is about, where a promise is read against
 * several of them and only some came to it.
 */
export function inChecks(explained: Explanation, ids: readonly string[]): Explanation {
  return {
    ...explained,
    explanation: `${explained.explanation} That is what happened in ${listed(ids)}.`,
  };
}

/** Explain a promise the run could not read. */
export function explainPromiseUnread(
  why: { kind: "needs_revert" } | { kind: "nobody_got_in" } | { kind: "unknown"; reason: string },
): Explanation {
  switch (why.kind) {
    case "needs_revert":
      return {
        explanation: "The promise is about the way back, and this run did not go it.",
        suggestedFix: "Run the checks with the revert option on.",
      };
    case "nobody_got_in":
      return {
        explanation:
          "Nobody got in during this run, so there is no session to read the promise against.",
      };
    default:
      return { explanation: `The promise could not be read: ${ended(why.reason)}` };
  }
}
