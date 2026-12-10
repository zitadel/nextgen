import { api } from "@/api/zitadel";
import { MAX_PAGE_SIZE } from "@/lib/paging";

/** A project's active teams, by name when `nameContains` is given: the team switcher's list and search's matches. */
export async function queryActiveTeams(
  projectId: string,
  { nameContains, limit }: { nameContains?: string; limit: number },
): Promise<{ id: string; name: string }[]> {
  const page = await api.queryTeams(
    {
      limit,
      filter: [
        { field: "status", operation: "equals", value: "active" },
        ...(nameContains
          ? [{ field: "name" as const, operation: "contains" as const, value: nameContains }]
          : []),
      ],
    },
    { project_id: projectId },
  );
  return page.teams.map(({ id, name }) => ({ id, name }));
}

/**
 * Every team a user is an active member of, read to the last page: a user
 * row's embedded `teams` stops at a cap, and is absent when the list could not
 * expand it.
 */
export async function fetchMemberTeamIds(userId: string): Promise<Set<string>> {
  const teams = await api.listUserTeams.all(userId, { limit: MAX_PAGE_SIZE });
  return new Set(
    teams.filter((team) => team.membership_status === "active").map((team) => team.id),
  );
}
