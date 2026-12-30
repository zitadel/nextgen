/**
 * The verdicts the checks reach, kept apart from the walking so each rule
 * can be read, and tested, on its own.
 */
import { isDeepStrictEqual } from "node:util";

import { wayThrough } from "./ways";

/**
 * What a check came to. Only `passed` and `accepted` count towards a green
 * run:
 *
 * - `passed`: it ran, and what its title says holds.
 * - `failed`: it ran, and it does not hold.
 * - `unverified`: it could not reach a verdict, for want of a baseline, of
 *   anyone who could sign up to try with, or because the walk stopped before
 *   the point the check is about. It proves nothing, so it never counts as a
 *   pass.
 * - `accepted`: failed or unverified, and named in `accept` by someone who
 *   means it.
 */
export type CheckStatus = "passed" | "failed" | "unverified" | "accepted";

/**
 * What a whole run comes to. `passed` only when every check passed or was
 * accepted by name; `failed` when at least one failed; `unverified` when none
 * failed and at least one could not be verified. So a pass never rests on a
 * check that did not run.
 */
export function runVerdict(statuses: readonly CheckStatus[]): "passed" | "failed" | "unverified" {
  if (statuses.includes("failed")) {
    return "failed";
  }
  return statuses.includes("unverified") ? "unverified" : "passed";
}

/** A factor a session holds, as the handoff exchange reports it. */
export interface SessionFactor {
  method: string;
  /** A passkey's user verification: a PIN or a biometric. */
  userVerified?: boolean;
}

/**
 * How many factor types a session proves, counted as the server counts them:
 * knowledge and possession, so never more than 2. A password is knowledge, a
 * passkey possession, and a passkey's user verification knowledge too. The
 * identifier and a provider sign-in count as none.
 */
export function factorTypes(factors: SessionFactor[]): number {
  let knowledge = false;
  let possession = false;
  for (const factor of factors) {
    if (factor.method === "password") {
      knowledge = true;
    }
    if (factor.method === "passkey") {
      possession = true;
      knowledge = knowledge || factor.userVerified === true;
    }
  }
  return Number(knowledge) + Number(possession);
}

/** What a walk that tried to dodge the second factor came back with. */
export interface SkipAttempt {
  /** The person ended up signed in. */
  ok: boolean;
  factors: SessionFactor[];
  /** The step whose skip link the person took, when one offered it. */
  skippedAt?: string;
  /** How they tried to get around it, where there is no skip link to take. */
  skipped?: string;
  /** The step that refused to let the person on, and the server's reason. */
  refusal?: { step: string; error: string };
  failure?: string;
  /** They got in, though not with a session a check accepts. */
  signedIn?: boolean;
  /**
   * They did not get in, where nothing tells the refusal for a missing second
   * factor from another: on an app's own pages, or over the sign-in calls. It
   * counts once they tried to get around it.
   */
  turnedAway?: boolean;
}

/** What a rule concludes. Never `accepted`: only a person gives that. */
export interface Verdict {
  status: Exclude<CheckStatus, "accepted">;
  /** On a pass, what was seen. */
  note?: string;
  /** Otherwise why: what failed, or what kept the rule from a verdict. */
  reason?: string;
}

/**
 * The step error the server answers with when an action would complete the
 * flow and the verified factors do not meet the authentication policy. It is
 * the only refusal that shows MFA was enforced.
 */
export const MFA_REFUSAL = "error.unmet_authentication_requirements";

/**
 * Whether MFA held against someone taking the skip link. It holds when they
 * got in with two factor types all the same, or when the server refused them
 * for not meeting the authentication policy. It is broken when they got in on
 * fewer. Anything else proves nothing either way and is unverified: a walk
 * that broke before the skip, and also a refusal for any other reason after
 * it, such as a field the step rejected.
 */
export function judgeSkipAttempt(attempt: SkipAttempt): Verdict {
  const methods = attempt.factors
    .map((factor) => factor.method)
    .filter((method) => method !== "identifier");
  const skipped = attempt.skipped ?? `took the skip link on "${attempt.skippedAt}"`;
  if (attempt.ok) {
    if (factorTypes(attempt.factors) < 2) {
      return {
        status: "failed",
        reason: `signed in with only ${methods.join(" + ") || "the identifier"}`,
      };
    }
    return {
      status: "passed",
      note: attempt.skippedAt
        ? `${skipped} and still had to show ${methods.join(" + ")}`
        : `no step offers a way around the second factor; signed in with ${methods.join(" + ")}`,
    };
  }
  if (attempt.refusal?.error === MFA_REFUSAL) {
    return {
      status: "passed",
      note: attempt.skippedAt
        ? `${skipped} and was refused on "${attempt.refusal.step}" (${MFA_REFUSAL}), as it should be`
        : `no step offers a way around the second factor, and the server refused a session on one factor on "${attempt.refusal.step}" (${MFA_REFUSAL})`,
    };
  }
  const stopped = attempt.failure ?? "no reason given";
  if (attempt.signedIn) {
    return { status: "failed", reason: stopped };
  }
  if (attempt.skippedAt && attempt.turnedAway) {
    return {
      status: "passed",
      note: `${skipped} and did not get in (${stopped}), as it should be`,
    };
  }
  return {
    status: "unverified",
    reason: attempt.skippedAt
      ? `${skipped}, and the sign-in then stopped for a reason that is not the MFA refusal (${stopped}); that does not show MFA held`
      : `the sign-in stopped before any skip link could be tried (${stopped})`,
  };
}

/** A property a connection fills from a provider claim. */
export interface ClaimVerdict {
  ok: boolean;
  /** One line for the report: what landed, or what is wrong. */
  line: string;
}

/**
 * Whether a mapped claim landed in its property. A claim the provider never
 * sends fails even when the property is optional and stays empty: the mapping
 * can never fill it.
 */
export function judgeClaim(input: {
  property: string;
  claim: string;
  provider: string;
  /** What the provider sent for the claim; `undefined` when it does not send it. */
  sent: unknown;
  /** What the user holds in the property after the sign-in. */
  stored: unknown;
  /** What made the person type the property, when something did: `step "email"`. */
  askedOn?: string;
}): ClaimVerdict {
  const { property, claim, provider, sent, stored, askedOn } = input;
  const typed = askedOn ? `; the person had to type it on ${askedOn}` : "";
  if (sent === undefined) {
    const holds =
      stored === undefined
        ? "so it is never filled"
        : `but the user holds ${JSON.stringify(stored)}`;
    return {
      ok: false,
      line: `"${property}" should come from the "${claim}" claim, which ${provider} does not send, ${holds}${typed}`,
    };
  }
  // An object comes back with its keys in the order the database keeps them.
  if (isDeepStrictEqual(stored, sent)) {
    return { ok: true, line: `${property} ← claim ${claim} ✓` };
  }
  return {
    ok: false,
    line: `"${property}" should come from the "${claim}" claim (${JSON.stringify(
      sent,
    )}), but the user holds ${JSON.stringify(stored)}${typed}`,
  };
}

/** What a change takes away that people relied on, by the id that accepts it. */
export interface Removal {
  /** Passed to `accept` (`--accept`) by someone who means it. */
  id: string;
  title: string;
  detail: string;
  /** The connection taken away, when that is what the change removes. */
  connection?: string;
  /** The user schema taken away, by its `objectType`, when that is it. */
  schema?: string;
  /** Whether a check is of the people this shuts out, so that accepting it accepts them too. */
  covers?(id: string): boolean;
}

/** What a configuration has that a change can take away. */
export interface Removable {
  mfa: boolean;
  connections: readonly { slug: string }[];
  /** The `objectType` of the schema new people sign up under. */
  userType?: string;
  /** The same of each other schema, and whether it lets its people sign in. */
  others: readonly { userType?: string; methods: { password: boolean; passkey: boolean } }[];
  /** The `objectType` of every schema there is. */
  schemas: ReadonlySet<string>;
}

/**
 * What the change removes compared with the configuration before it. A
 * removed protection or way in also removes the check that would have tested
 * it, so it is reported from the baseline and has to be accepted by name.
 */
export function removals(before: Removable, after: Removable): Removal[] {
  const found: Removal[] = [];
  if (before.mfa && !after.mfa) {
    found.push({
      id: "mfa-off",
      title: "The change turns MFA off",
      detail: "MFA was required before the change and is not after it: people get in on one factor",
    });
  }
  const kept = new Set(after.connections.map((connection) => connection.slug));
  for (const { slug } of before.connections) {
    if (!kept.has(slug)) {
      found.push({
        id: `connection-off:${slug}`,
        title: `The change removes the ${slug} connection`,
        detail: `people who signed up with ${slug} can no longer get in that way`,
        connection: slug,
        covers: (id) => id === `existing:${wayThrough(slug)}`,
      });
    }
  }
  // Nobody loses a way in with a schema that had turned every way off.
  const others = before.others.filter(({ methods }) => methods.password || methods.passkey);
  for (const { userType } of [before, ...others]) {
    if (userType !== undefined && !after.schemas.has(userType)) {
      found.push({
        id: `schema-off:${userType}`,
        title: `The change removes the ${userType} schema`,
        detail: `people who have their account under ${userType} can no longer sign in`,
        schema: userType,
        covers: (id) =>
          userType === before.userType
            ? /^(existing:|profile:[^:]+$)/.test(id)
            : id.startsWith(`profile:${userType}:`),
      });
    }
  }
  return found;
}

/**
 * Which `accept` entry, if any, covers a check that failed or could not be
 * verified. Accepting a removed connection or schema also covers the people
 * who got in by it, but only when this run found it removed: a stale accept
 * must not hide a lockout.
 */
export function acceptedBy(
  id: string,
  accept: readonly string[],
  removed: readonly Removal[],
): string | undefined {
  if (accept.includes(id)) {
    return id;
  }
  return removed.find((removal) => accept.includes(removal.id) && removal.covers?.(id))?.id;
}
