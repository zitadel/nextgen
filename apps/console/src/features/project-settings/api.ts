import { api } from "@/api/zitadel";
import type { LiveConfiguration } from "@/features/configuration/configuration";
import {
  hasOriginIssuers,
  type ProjectIssuers,
  readProjectIssuers,
} from "@/features/configuration/oauth";
import { MAX_PAGE_SIZE, readAllPages } from "@/lib/paging";

import type { RoleAssignment, Member } from "./members";
import type { PasswordPolicyConfig } from "./password-policy";

/** The name of the password policy, which is the handle the configuration serves it under. */
const PASSWORD_SET = "password";

/**
 * The password policy the project enforces: the revision the live
 * configuration serves, which `setUserPassword` from the console and a sign-in
 * there apply (root ADR 085). A revision published since serves nothing until
 * the next apply, so the newest one is not read.
 *
 * `live` is the live configuration (`readLiveConfiguration`). The result is
 * `undefined` when nothing has been applied to the project; `config` is
 * `undefined` when the configuration holds no password policy, which enforces
 * none.
 */
export async function readDeployedPasswordPolicy(
  projectId: string,
  live: Promise<LiveConfiguration | undefined>,
): Promise<{ config: PasswordPolicyConfig | undefined } | undefined> {
  const configuration = await live;
  if (configuration === undefined) {
    return undefined;
  }
  const resource = configuration.resources.find(
    (candidate) => candidate.kind === "policy" && candidate.handle === PASSWORD_SET,
  );
  if (resource === undefined) {
    return { config: undefined };
  }
  const revision = await api.getPolicyRevision(projectId, resource.revision_id);
  // The configuration serves it under the password policy's name, so another
  // policy's revision is a server fault, not a project without a password
  // policy.
  if (revision.policy !== PASSWORD_SET) {
    throw new Error(
      `the configuration serves a ${revision.policy} revision as the password policy`,
    );
  }
  return { config: revision.config };
}

/**
 * What the project's origins answer as OAuth issuers: `unreadable` when the
 * reads failed, `platform` for the platform project, whose origins are no
 * issuers (`hasOriginIssuers`).
 */
export type OriginIssuersRead = ProjectIssuers | "unreadable" | "platform";

/**
 * What the project's primary origins answer as OAuth issuers, from the live
 * configuration (`readLiveConfiguration`).
 */
export async function readOriginIssuers(
  projectId: string,
  live: Promise<LiveConfiguration | undefined>,
): Promise<OriginIssuersRead> {
  if (!hasOriginIssuers(projectId)) return "platform";
  try {
    return await readProjectIssuers(projectId, await live);
  } catch {
    return "unreadable";
  }
}

/**
 * Everything the members table groups: the people with a role on the project
 * (`GET /projects/{id}/members`) and the project's role assignments. Both are read to
 * the end, because a row gathers a person's or a team's entries from every
 * page of either.
 */
export async function readProjectMembers(
  projectId: string,
): Promise<{ members: Member[]; roleAssignments: RoleAssignment[] }> {
  const [members, roleAssignments] = await Promise.all([
    readAllPages(async (pageToken) => {
      const page = await api.listProjectMembers(projectId, {
        limit: MAX_PAGE_SIZE,
        page_token: pageToken,
      });
      return { items: page.members, next: page.next_page_token };
    }),
    readAllPages(async (pageToken) => {
      const page = await api.queryRoleAssignments(projectId, {
        limit: MAX_PAGE_SIZE,
        page_token: pageToken,
      });
      return { items: page.role_assignments, next: page.next_page_token };
    }),
  ]);
  return { members, roleAssignments };
}
