/**
 * The verdicts the checks reach, kept apart from the walking so each rule
 * can be read, and tested, on its own.
 */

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

export interface Verdict {
  ok: boolean;
  note?: string;
  failure?: string;
}

/**
 * Whether MFA held against someone taking the skip link. It holds when the
 * server refused them after the skip, or when they got in but only with two
 * factor types. It is broken when they got in on fewer. Anything else, such
 * as a walk that broke before the skip, proves nothing and so does not pass.
 */
export function judgeSkipAttempt(attempt: SkipAttempt): Verdict {
  const methods = attempt.factors
    .map((factor) => factor.method)
    .filter((method) => method !== "identifier");
  if (attempt.ok) {
    if (factorTypes(attempt.factors) < 2) {
      return {
        ok: false,
        failure: `signed in with only ${methods.join(" + ") || "the identifier"}`,
      };
    }
    return {
      ok: true,
      note: attempt.skippedAt
        ? `took the skip link on "${attempt.skippedAt}" and still had to show ${methods.join(" + ")}`
        : `no step offers a way around the second factor; signed in with ${methods.join(" + ")}`,
    };
  }
  if (attempt.skippedAt && attempt.refusal) {
    return {
      ok: true,
      note: `refused on "${attempt.refusal.step}" (${attempt.refusal.error}), as it should be`,
    };
  }
  return {
    ok: false,
    failure: `could not tell: the sign-in broke before the skip was refused (${
      attempt.failure ?? "no reason given"
    })`,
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
 * Whether a failing check was accepted by name. Accepting a removed
 * connection also accepts that the people who used it cannot sign in with it.
 */
export function isAccepted(id: string, accept: readonly string[]): boolean {
  if (accept.includes(id)) {
    return true;
  }
  const existing = /^existing:(.+)$/.exec(id);
  return existing !== null && accept.includes(`connection-off:${existing[1]}`);
}

/** A check the project declared must keep passing, and how the run went for it. */
export function judgeRequirement(
  id: string,
  result: { ok: boolean; title: string; failure?: string } | undefined,
  known: readonly string[],
): Verdict {
  if (!result) {
    return {
      ok: false,
      failure: `no check "${id}" ran for this configuration (checks that ran: ${known.join(", ")})`,
    };
  }
  if (!result.ok) {
    return {
      ok: false,
      failure: `"${result.title}" failed: ${result.failure ?? "no reason given"}`,
    };
  }
  return { ok: true, note: `"${result.title}" passed` };
}
