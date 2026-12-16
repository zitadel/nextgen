/**
 * The verdicts the checks reach, kept apart from the walking so each rule
 * can be read, and tested, on its own.
 */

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
  /** The step that refused to let the person on, and the server's reason. */
  refusal?: { step: string; error: string };
  failure?: string;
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
        ? `took the skip link on "${attempt.skippedAt}" and still had to show ${methods.join(" + ")}`
        : `no step offers a way around the second factor; signed in with ${methods.join(" + ")}`,
    };
  }
  if (attempt.refusal?.error === MFA_REFUSAL) {
    return {
      status: "passed",
      note: attempt.skippedAt
        ? `took the skip link on "${attempt.skippedAt}" and was refused on "${attempt.refusal.step}" (${MFA_REFUSAL}), as it should be`
        : `no step offers a way around the second factor, and the server refused a session on one factor on "${attempt.refusal.step}" (${MFA_REFUSAL})`,
    };
  }
  const stopped = attempt.failure ?? "no reason given";
  return {
    status: "unverified",
    reason: attempt.skippedAt
      ? `took the skip link on "${attempt.skippedAt}", and the sign-in then stopped for a reason that is not the MFA refusal (${stopped}); that does not show MFA held`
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
  /** The step that made the person type the property, when one did. */
  askedOn?: string;
}): ClaimVerdict {
  const { property, claim, provider, sent, stored, askedOn } = input;
  const typed = askedOn ? `; the person had to type it on step "${askedOn}"` : "";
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
  if (JSON.stringify(stored) === JSON.stringify(sent)) {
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
}

/**
 * What the change removes compared with the configuration before it. A
 * removed protection or way in also removes the check that would have tested
 * it, so it is reported from the baseline and has to be accepted by name.
 */
export function removals(
  before: { mfa: boolean; connections: { slug: string }[] },
  after: { mfa: boolean; connections: { slug: string }[] },
): Removal[] {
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
      });
    }
  }
  return found;
}

/**
 * Which `accept` entry, if any, covers a check that failed or could not be
 * verified. Accepting a removed connection also covers the people who used
 * it, but only when this run found that connection removed: a stale accept
 * must not hide a lockout.
 */
export function acceptedBy(
  id: string,
  accept: readonly string[],
  removed: ReadonlySet<string>,
): string | undefined {
  if (accept.includes(id)) {
    return id;
  }
  const existing = /^existing:(.+)$/.exec(id);
  const removal = existing ? `connection-off:${existing[1]}` : undefined;
  return removal && removed.has(removal) && accept.includes(removal) ? removal : undefined;
}

/** What a declared check needs to run at all, by the prefix of its id. */
const NEEDS: { prefix: string; flag: "baseline" | "revert" }[] = [
  { prefix: "existing:", flag: "baseline" },
  { prefix: "revert:", flag: "revert" },
];

/** Ids a project can declare in `checks.json`: what people can do, and MFA. */
const REQUIRABLE = /^(signup|signin|existing|revert):.+$|^mfa$/;

/**
 * A check the project declared must keep passing, and how the run went for
 * it. The promise is kept only when that check passed. When the run could
 * not check it, for want of `--baseline` or `--revert` or because the check
 * itself came back unverified, the promise is unverified, never kept.
 */
export function judgeRequirement(input: {
  id: string;
  /** The result with that id, when the run produced one. */
  result?: { status: CheckStatus; title: string; reason?: string };
  /** The ids of the checks that ran, to name when the id matches none. */
  known: readonly string[];
  baseline: boolean;
  revert: boolean;
}): Verdict {
  const { id, result, known } = input;
  if (!REQUIRABLE.test(id)) {
    return {
      status: "failed",
      reason: `"${id}" cannot be required; require what people can do (signup:…, signin:…, existing:…, revert:…) or mfa`,
    };
  }
  const need = NEEDS.find((candidate) => id.startsWith(candidate.prefix));
  if (need && !input[need.flag]) {
    return {
      status: "unverified",
      reason: `needs --${need.flag}: without it this run cannot show that "${id}" still holds`,
    };
  }
  if (!result && id === "mfa") {
    return { status: "failed", reason: "MFA is not on in this configuration (mfa_enabled)" };
  }
  if (!result) {
    return {
      status: "failed",
      reason: `no check "${id}" ran for this configuration (checks that ran: ${known.join(", ")})`,
    };
  }
  if (result.status === "passed") {
    return { status: "passed", note: `"${result.title}" passed` };
  }
  if (result.status === "unverified") {
    return {
      status: "unverified",
      reason: `"${result.title}" could not be verified: ${result.reason ?? "no reason given"}`,
    };
  }
  return {
    status: "failed",
    reason: `"${result.title}" failed: ${result.reason ?? "no reason given"}`,
  };
}
