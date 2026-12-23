/**
 * What each check is called: its id, its group and its title. A run and a
 * list of the checks (`listChecks`) both take them from here, so the list
 * never names a check the run calls something else.
 */
import type { Profile } from "./profiles";
import { describePromise, howOf, type DeclaredPromise } from "./promises";

export type CheckGroup =
  | "apply"
  | "new"
  | "existing"
  | "profiles"
  | "security"
  | "removed"
  | "declared"
  | "revert";

/** A check as it is known before it has run. */
export interface CheckName {
  /** Stable name of the check, for `accept`. */
  id: string;
  group: CheckGroup;
  title: string;
}

/** The configurations a run applies, by the id of the check that applies each. */
export type ApplyId = "apply:before" | "apply:change" | "apply:revert";

/** What each apply is of, as its title and the deploy's message say it. */
export const APPLIED: Record<ApplyId, string> = {
  "apply:before": "the configuration before the change",
  "apply:change": "the change",
  "apply:revert": "the configuration before the change again",
};

export const applyName = (id: ApplyId): CheckName => ({
  id,
  group: "apply",
  title: `Apply ${APPLIED[id]}`,
});

export const signUpName = (key: string): CheckName => ({
  id: `signup:${key}`,
  group: "new",
  title: `A new person can sign up ${howOf(key)}`,
});

export const signInAgainName = (key: string): CheckName => ({
  id: `signin:${key}`,
  group: "new",
  title: key === "password" ? "…and sign in again" : `…and sign in again with ${key}`,
});

export const existingName = (key: string): CheckName => ({
  id: `existing:${key}`,
  group: "existing",
  title: `Someone who signed up ${howOf(key)} before the change can still sign in`,
});

/** `baseline` says whether there is a configuration before the change to compare with. */
export const profileName = (profile: Profile, baseline: boolean): CheckName => ({
  id: `profile:${profile.key}`,
  group: "profiles",
  title: `Someone who holds ${profile.phrase} can ${baseline ? "still " : ""}sign in`,
});

/** The sign-in calls offer no skip link, so what is tried there is the first factor alone. */
export const floorName = ({ calls }: { calls?: true }): CheckName => ({
  id: "mfa",
  group: "security",
  title: `Nobody gets in on one factor when MFA is on (tries ${
    calls ? "the first one again" : "the skip link"
  })`,
});

export const revertExistingName = (key: string): CheckName => ({
  id: `revert:existing:${key}`,
  group: "revert",
  title: `Someone who signed up ${howOf(key)} before the change still gets in after a revert`,
});

export const revertProfileName = (profile: Profile): CheckName => ({
  id: `revert:profile:${profile.key}`,
  group: "revert",
  title: `Someone who holds ${profile.phrase} still gets in after a revert`,
});

export const revertNewName = (key: string): CheckName => ({
  id: `revert:new:${key}`,
  group: "revert",
  title: `Someone who signed up ${howOf(key)} under the change still gets in after a revert`,
});

export const promiseName = ({ id, promise }: DeclaredPromise): CheckName => ({
  id,
  group: "declared",
  title: `Promised (${promise.name}): ${describePromise(promise)}`,
});
