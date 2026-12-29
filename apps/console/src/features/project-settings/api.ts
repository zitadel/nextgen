import { api } from "@/api/zitadel";
import type { Deployment } from "@/features/deployments/deployment";
import {
  hasOriginIssuers,
  type ProjectIssuers,
  readProjectIssuers,
} from "@/features/deployments/oauth";
import { MAX_PAGE_SIZE, readAllPages } from "@/lib/paging";

import type { RoleAssignment, Member } from "./members";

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
      const page = await api.queryRoleAssignments(projectId, {
        limit: MAX_PAGE_SIZE,
        page_token: pageToken,
      });
      return { items: page.role_assignments, next: page.next_page_token };
    }),
  ]);
  return { members, roleAssignments };
}
