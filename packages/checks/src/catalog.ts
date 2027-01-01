/**
 * What each check is called: its id, its group and its title. A run and a
 * list of the checks (`listChecks`) both take them from here, so the list
 * never names a check the run calls something else.
 */
import type { Places } from "./explain";
import type { Holder } from "./profiles";
import { describePromise, type DeclaredPromise } from "./promises";
import { connectionOf, howOf } from "./ways";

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

const holderKey = ({ profile, of }: Holder): string => `${of ? `${of}:` : ""}${profile.key}`;

/** `Someone who holds only a password`, `Someone of "partner-user" who holds only a password`. */
export const someone = ({ profile, of }: Holder): string =>
  `Someone ${of ? `of "${of}" ` : ""}who holds ${profile.phrase}`;

/** In the names below, `way` is `password` or the connection, as `ways.ts` names it. */
export const signUpName = (way: string): CheckName => ({
  id: `signup:${way}`,
  group: "new",
  title: `A new person can sign up ${howOf(way)}`,
});

export const signInAgainName = (way: string): CheckName => ({
  id: `signin:${way}`,
  group: "new",
  title: `…and sign in again${connectionOf(way) ? ` ${howOf(way)}` : ""}`,
});

export const existingName = (way: string): CheckName => ({
  id: `existing:${way}`,
  group: "existing",
  title: `Someone who signed up ${howOf(way)} before the change can still sign in`,
});

/** `baseline` says whether there is a configuration before the change to compare with. */
export const profileName = (holder: Holder, baseline: boolean): CheckName => ({
  id: `profile:${holderKey(holder)}`,
  group: "profiles",
  title: `${someone(holder)} can ${baseline ? "still " : ""}sign in`,
});

/** The sign-in calls offer no skip link, as a page may, so there the first factor alone is tried. */
export const floorName = ({ app }: Pick<Places, "app">): CheckName => ({
  id: "mfa",
  group: "security",
  title: `Nobody gets in on one factor when MFA is on (tries ${
    app ? "the skip link" : "the first one again"
  })`,
});

export const revertExistingName = (way: string): CheckName => ({
  id: `revert:existing:${way}`,
  group: "revert",
  title: `Someone who signed up ${howOf(way)} before the change still gets in after a revert`,
});

export const revertProfileName = (holder: Holder): CheckName => ({
  id: `revert:profile:${holderKey(holder)}`,
  group: "revert",
  title: `${someone(holder)} still gets in after a revert`,
});

export const revertNewName = (way: string): CheckName => ({
  id: `revert:new:${way}`,
  group: "revert",
  title: `Someone who signed up ${howOf(way)} under the change still gets in after a revert`,
});

export const promiseName = ({ id, promise }: DeclaredPromise): CheckName => ({
  id,
  group: "declared",
  title: `Promised (${promise.name}): ${describePromise(promise)}`,
});
