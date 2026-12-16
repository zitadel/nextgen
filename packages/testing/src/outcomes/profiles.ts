import type { Holds } from "./journey";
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
 * Whether sign-up lets a person finish holding a passkey and no password: a
 * step that creates a passkey can be reached from the start of sign-up
 * without passing one that asks for a password. Only what the person does
 * counts, so a provider sign-in on the way is not followed: whoever takes it
 * holds a provider account as well.
 */
export function signUpWithoutPassword(flow: FlowShape): boolean {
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
      continue;
    }
    const actions = step.actions ?? [];
    if (actions.some((action) => action.kind === "passkey_register")) {
      return true;
    }
    for (const action of actions) {
      const transition = action.name ? step.transitions?.[action.name] : undefined;
      // A link to another purpose leaves sign-up.
      if (transition?.target && !transition.purpose) {
        queue.push(transition.target);
      }
    }
  }
  return false;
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
}

/**
 * What a profile's check comes to once the same kind of person has also
 * tried under the configuration before the change. The check is about the
 * change: it fails when the change locks out someone who got in before it.
 * Someone who could not get in before either is not locked out by the
 * change, so the check passes and says so in a warning, under a title that
 * does not claim they get in. Without a baseline there is nothing to compare
 * with, and a lockout fails.
 */
export function comparedWithBefore(
  after: { status: CheckStatus; reason?: string },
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
  return {
    status: "passed",
    lockedOutBefore: true,
    warning: `not caused by this change: they could not sign in before it either (${after.reason})`,
  };
}
