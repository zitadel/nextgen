import type { ConfigFacts } from "./configuration";
import type { Holds } from "./login";
import type { CheckStatus } from "./rules";

/** The credentials a configuration lets a user come to hold. */
export interface CredentialMethods {
  /** The user schema enables passwords. */
  password: boolean;
  /** The user schema enables passkeys, and some step lets a person create one. */
  passkey: boolean;
  /** A passkey can be all someone has: sign-up lets them finish without a password. */
  passkeyAlone: boolean;
}

/**
 * A returning user, defined by what they hold and not by how they signed up.
 * Whoever signed up under the configuration before the change holds what its
 * sign-up gives today. A profile also covers the people an older
 * configuration, an import or an administrator left with less: someone with
 * only a password in a project that has since made a passkey part of signing
 * up. Comparing a change with the configuration before it never meets them.
 */
export interface Profile {
  /** Names the profile in a check id: `profile:password+passkey`. */
  key: string;
  holds: Holds;
  /** How a report names them: `only a password`. */
  phrase: string;
}

const PROFILES: readonly Profile[] = [
  { key: "password", holds: { password: true, passkey: false }, phrase: "only a password" },
  {
    key: "password+passkey",
    holds: { password: true, passkey: true },
    phrase: "a password and a passkey",
  },
  { key: "passkey", holds: { password: false, passkey: true }, phrase: "only a passkey" },
];

/** How a report names each profile, by its key. */
export const PROFILE_PHRASES: Readonly<Record<string, string>> = Object.fromEntries(
  PROFILES.map((profile) => [profile.key, profile.phrase]),
);

/**
 * The profiles a configuration gives rise to. Which of them a project really
 * has users in is not something a configuration says, so they are assumed:
 *
 * - only a password, wherever the schema allows passwords: it is what an
 *   import and every sign-up before passkeys left people with;
 * - a password and a passkey, wherever a step also lets people create one;
 * - only a passkey, where sign-up lets someone finish without a password.
 *
 * A project that knows better says so: a profile a promise in
 * `checks.json` is about (`named`) is kept whatever the configuration
 * allows today, since the people in it signed up under an older one.
 */
export function deriveProfiles(
  methods: CredentialMethods,
  named: readonly string[] = [],
): Profile[] {
  return PROFILES.filter(({ key, holds }) => {
    if (named.includes(key)) {
      return true;
    }
    if (holds.password) {
      return methods.password && (!holds.passkey || methods.passkey);
    }
    return methods.passkey && methods.passkeyAlone;
  });
}

/**
 * A returning user by what they hold, and by the schema their account is
 * under where that is not the one new people sign up under.
 */
export interface Holder {
  profile: Profile;
  /** The `objectType` of that schema. */
  of?: string;
  /** The configuration as it is for the people of their schema. */
  facts: ConfigFacts;
}

/**
 * The returning users a configuration gives rise to: the profiles of every
 * schema that lets people sign in.
 *
 * @param named - The profiles promises are about. A promise names no schema,
 *   so it is about the people of each.
 */
export function holders(facts: ConfigFacts, named: readonly string[] = []): Holder[] {
  return [
    ...deriveProfiles(facts.methods, named).map((profile) => ({ profile, facts })),
    ...facts.others.flatMap((other) =>
      deriveProfiles(other.methods, named).map((profile) => ({
        profile,
        of: other.userType,
        facts: other,
      })),
    ),
  ];
}

/** A flow definition, as far as telling who can sign up with what needs it. */
export interface FlowShape {
  purposes?: Record<string, string | undefined>;
  steps?: {
    name?: string;
    fields?: unknown[];
    actions?: { name?: string; kind?: string }[];
    transitions?: Record<string, { target?: string; purpose?: string } | undefined> | null;
  }[];
}

/**
 * What a flow's sign-up asks people to come by. `password`: some way through
 * it asks for one. `alone`: another lets a person finish holding a passkey and
 * no password, since a step that creates a passkey can be reached from the
 * start without passing one that asks for a password. Only what the person
 * does counts, so a provider sign-in on the way is not followed: whoever takes
 * it holds a provider account as well.
 */
export function signUpAsks(flow: FlowShape): { password: boolean; alone: boolean } {
  const asks = { password: false, alone: false };
  const steps = new Map((flow.steps ?? []).map((step) => [step.name, step]));
  const queue = [flow.purposes?.register];
  const seen = new Set<string>();
  while (queue.length > 0) {
    const name = queue.shift();
    const step = name === undefined || seen.has(name) ? undefined : steps.get(name);
    if (name === undefined || !step) {
      continue;
    }
    seen.add(name);
    if ((step.fields ?? []).some(isPasswordField)) {
      asks.password = true;
      continue;
    }
    const actions = step.actions ?? [];
    if (actions.some((action) => action.kind === "passkey_register")) {
      asks.alone = true;
    }
    for (const action of actions) {
      const transition = action.name ? step.transitions?.[action.name] : undefined;
      // A link to another purpose leaves sign-up.
      if (transition?.target && !transition.purpose) {
        queue.push(transition.target);
      }
    }
  }
  return asks;
}

function isPasswordField(field: unknown): boolean {
  const name =
    typeof field === "string" ? field : ((field as { name?: unknown } | null)?.name ?? "");
  return typeof name === "string" && /(^|[#/.])password$/i.test(name);
}

/** The session methods a profile's holder can get in with. */
export function waysIn(holds: Holds): string[] {
  return [...(holds.password ? ["password"] : []), ...(holds.passkey ? ["passkey"] : [])];
}

/** How a sign-in went for a profile's holder under the configuration before the change. */
export interface ProfileBefore {
  ok: boolean;
  failure?: string;
  /** How the walk stopped when it did not get them in; `broken` says nothing about them. */
  stopped?: "refused" | "stuck" | "broken";
  /** They were turned away for a reason that says nothing about them either. */
  inconclusive?: true;
  /** Whether they got a session at all. */
  signedIn?: boolean;
  /** The step the walk could not get past. */
  stuck?: { step: string };
  /** The step that refused them. */
  refusal?: { step: string };
}

/** How a sign-in went under the change, as far as comparing it with before needs. */
export interface ProfileAfter {
  status: CheckStatus;
  reason?: string;
  /** What the walk came to; absent when there was no walk. */
  outcome?: {
    signedIn: boolean;
    stopped?: "refused" | "stuck" | "broken";
    inconclusive?: true;
    stuck?: { step: string };
  };
}

/**
 * Where and how a walk locked someone out, or `undefined` when it did not:
 * it got them a session (which may be the wrong one), or it broke on
 * something that says nothing about them, such as a server error.
 */
function lockout(walk: {
  signedIn?: boolean;
  stopped?: "refused" | "stuck" | "broken";
  stuck?: { step: string };
  refusal?: { step: string };
}): string | undefined {
  if (walk.signedIn || (walk.stopped !== "refused" && walk.stopped !== "stuck")) {
    return undefined;
  }
  return `${walk.stopped} at ${walk.stuck?.step ?? walk.refusal?.step ?? "the start"}`;
}

/** Whether a walk that got nobody in leaves open whether they are locked out. */
const provesNothing = (
  walk: Pick<ProfileBefore, "stopped" | "inconclusive"> | undefined,
): boolean => walk?.stopped === "broken" || walk?.inconclusive === true;

/**
 * What a profile's check comes to once the same kind of person has also
 * tried under the configuration before the change. The check is about the
 * change: it fails when the change locks out someone who got in before it.
 *
 * Someone the change locks out exactly as the configuration before it did,
 * refused or stuck at the same step, is not locked out by the change, so the
 * check passes and says so in a warning, under a title that does not claim
 * they get in. Nothing else is read as "as before":
 *
 * - a walk that broke on a server error, before or after, or that ended for
 *   a reason that is not about them, such as too many requests, proves no
 *   lockout, so the check cannot say whether the change caused one: unverified;
 * - someone who gets a session that is wrong for them (another account,
 *   another factor) is not locked out, and fails as the walk did;
 * - someone stopped somewhere else than before is stopped by the change.
 *
 * Without a baseline there is nothing to compare with, and a lockout fails.
 */
export function comparedWithBefore(
  after: ProfileAfter,
  before: ProfileBefore | undefined,
): {
  status: CheckStatus;
  reason?: string;
  note?: string;
  warning?: string;
  /** Set when they were locked out before the change as well. */
  lockedOutBefore?: boolean;
} {
  if (!before || after.status === "unverified" || after.status === "accepted") {
    return after;
  }
  if (after.status === "passed") {
    return before.ok
      ? after
      : {
          ...after,
          note: `could not sign in before the change (${before.failure ?? "no reason given"}), and can now`,
        };
  }
  if (before.ok) {
    return { ...after, reason: `could sign in before the change, and now: ${after.reason}` };
  }
  const earlier = `before the change: ${before.failure ?? "no reason given"}`;
  const now = after.outcome ? lockout(after.outcome) : undefined;
  const then = lockout(before);
  if (!after.outcome?.signedIn && [after.outcome, before].some(provesNothing)) {
    return {
      status: "unverified",
      reason: `a walk broke or ended for a reason that is not about them, so whether the change locks them out is not known (now: ${after.reason ?? "no reason given"}; ${earlier})`,
    };
  }
  if (now === undefined || then === undefined) {
    return { ...after, reason: `${after.reason ?? "no reason given"} (${earlier})` };
  }
  if (now !== then) {
    return {
      ...after,
      reason: `could not sign in before the change either, but the change stops them elsewhere: ${after.reason ?? "no reason given"} (${earlier})`,
    };
  }
  return {
    status: "passed",
    lockedOutBefore: true,
    warning: `not caused by this change: they could not sign in before it either (${after.reason})`,
  };
}
