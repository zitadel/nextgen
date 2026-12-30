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
  /** The file of a connection, by its slug. */
  connections: ReadonlyMap<string, string>;
  /** The file of the schema people sign in with. */
  schema?: string;
  /** The app whose pages were walked, when it draws the login itself. */
  app?: AppSettings;
}

const AUTHENTICATION_POLICY = ".zitadel/policies/authentication.json";

function connectionFile(places: Places, slug: string): string {
  return places.connections.get(slug) ?? `.zitadel/connections/${slug}.json`;
}

/** `a`, `a and b`, `a, b and c`. */
function listed(items: readonly string[]): string {
  return items.length < 2 ? items.join("") : `${items.slice(0, -1).join(", ")} and ${items.at(-1)}`;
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
  /** Nobody new can sign up. */
  closed?: true;
  stuck?: StuckStep;
  /** The connection the person came to sign in with. */
  provider?: {
    slug: string;
    /** Whether the configuration the walk ran under has the connection. */
    configured: boolean;
  };
  places: Places;
}

export interface WalkRow {
  /** The shape of failure the row is for; names it in the tests. */
  shape: string;
  when(failure: WalkFailure): boolean;
  say(failure: WalkFailure): Explanation;
}

/** The names of the shapes each table of walks knows, in the order it tries them. */
export const PAGE_SHAPES: readonly string[] = PAGE_WALKS.map((row) => row.shape);
export const CALL_SHAPES: readonly string[] = CALL_WALKS.map((row) => row.shape);

/** Explain a walk that did not end the way its check needs. */
export function explainWalk(failure: WalkFailure): Explanation & { shape?: string } {
  const rows = failure.places.app ? PAGE_WALKS : CALL_WALKS;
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
            : "the sign-in ended without a second factor and the server let it through"
        }.`,
        ...(places.app ? { suggestedFix: SECOND_FACTOR_FIRST } : {}),
      };
    case "missing_property": {
      const schema = places.schema ?? "the user schema";
      return {
        explanation: `The new user has no "${finding.property}", which ${schema} requires: no page of sign-up asks for it${
          finding.provider ? ` and ${finding.provider} does not supply it` : ""
        }.`,
        suggestedFix: `Ask for "${finding.property}" when people sign up, or take it out of "required" in ${schema}.`,
      };
    }
    case "claim":
      return explainClaim(finding, places);
  }
}

function explainClaim(finding: Extract<Finding, { kind: "claim" }>, places: Places): Explanation {
  const { property, claim, provider, providerName, askedOn } = finding;
  const file = connectionFile(places, provider);
  const consequence = askedOn
    ? ` and the person has to type it on page "${askedOn}"`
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
      askedOn ? `: page "${askedOn}" had the person type it` : ""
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
  if (attempt.status === "failed") {
    return {
      explanation: `MFA is on, and the server gave someone a session with only ${session}.`,
    };
  }
  const stopped = attempt.failure ?? "no reason given";
  return {
    explanation: skippedAt
      ? `After ${
          places.app
            ? `the skip link on page "${skippedAt}"`
            : "someone gave the first factor again"
        } the sign-in stopped for another reason than the MFA refusal (${stopped}), so this run does not show that MFA holds.`
      : `The sign-in stopped before ${
          places.app ? "any skip link could be tried" : "anyone came to a second factor"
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
        explanation: `The person got in without creating a ${broken.credential} (signed in with ${broken.session}): no page on the way had them create one.`,
        suggestedFix: places.app
          ? `Have the app offer to create a ${broken.credential} to these people when they sign in.`
          : broken.credential === "passkey"
            ? `Require a second factor ("mfa_enforced" in ${AUTHENTICATION_POLICY}): the sign-in then has everyone without one create a passkey.`
            : "Have the app offer to choose a password to these people.",
      };
    case "not_from_provider": {
      const file = broken.connection ? connectionFile(places, broken.connection) : undefined;
      return {
        explanation: broken.askedOn
          ? `"${broken.property}" did not come from the provider: the person had to type it on page "${broken.askedOn}".`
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
