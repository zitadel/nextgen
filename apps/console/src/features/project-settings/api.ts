import { api } from "@/api/zitadel";
import type { Deployment } from "@/features/deployments/deployment";
import {
  hasOriginIssuers,
  type ProjectIssuers,
  readProjectIssuers,
} from "@/features/deployments/oauth";
import { MAX_PAGE_SIZE, readAllPages } from "@/lib/paging";

import type { RoleAssignment, Member } from "./members";
import type { PasswordPolicyConfig } from "./password-policy";

/** The name of the password policy, which is the handle a release pins it under. */
const PASSWORD_SET = "password";

/**
 * The password policy the project enforces: the revision the release on its
 * primary origins pins, which `setUserPassword` from the console and a sign-in
 * there apply (root ADR 085). A revision published since serves nothing until
 * a release that pins it is deployed, so the newest one is not read.
 *
 * `live` is the live primary deployment (`livePrimaryDeployment`). The
 * result is `undefined` when nothing is deployed to a primary origin; `config`
 * is `undefined` when that release pins no password policy, which enforces
 * none.
 */
export async function readDeployedPasswordPolicy(
  projectId: string,
  live: Promise<Deployment | undefined>,
): Promise<{ config: PasswordPolicyConfig | undefined } | undefined> {
  const deployment = await live;
  if (deployment === undefined) {
    return undefined;
  }
  // `livePrimaryDeployment` asks for the release embedded.
  const pointer = deployment.release?.pointers.find(
    (candidate) => candidate.kind === "policy" && candidate.handle === PASSWORD_SET,
  );
  if (pointer === undefined) {
    return { config: undefined };
  }
  const revision = await api.getPolicyRevision(pointer.revision_id, { project_id: projectId });
  // The release pins it under the password policy's name, so another policy's
  // revision is a server fault, not a project without a password policy.
  if (revision.policy !== PASSWORD_SET) {
    throw new Error(`the release pins a ${revision.policy} revision as the password policy`);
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
 * primary deployment (`livePrimaryDeployment`).
 */
export async function readOriginIssuers(
  projectId: string,
  live: Promise<Deployment | undefined>,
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
      const page = await api.queryRoleAssignments(
        { limit: MAX_PAGE_SIZE, page_token: pageToken },
        { project_id: projectId },
      );
      return { items: page.role_assignments, next: page.next_page_token };
    }),
  ]);
  return { members, roleAssignments };
}
