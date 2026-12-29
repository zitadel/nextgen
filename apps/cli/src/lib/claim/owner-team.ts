import { Paging } from "@zitadel/api/runtime/paging";

import { pagedFunctions, type ZitadelClient } from "@/lib/backend/client";

/** A team of the person's that can own a project. */
type OwnerTeam = { readonly id: string; readonly name: string };

/**
 * The teams the person behind `client` can give a project to: those they are
 * an admin of. Someone who has none gets one, so the answer is never empty.
 *
 * @param client - The server, called as the person.
 * @param write - Gives the request options of a write; a session's carry its CSRF token.
 * @param read - The request options of a read.
 * @returns The teams, ordered by name.
 */
export async function ownerTeams(
  client: ZitadelClient,
  write?: () => Promise<RequestInit>,
  read?: RequestInit,
): Promise<[OwnerTeam, ...OwnerTeam[]]> {
  const pages = client.listMyPlatformTeams.pages({ limit: 100 }, read);
  const { items: teams } = await new Paging(pagedFunctions.listMyPlatformTeams).collect(pages, {
    all: true,
  });
  const [first, ...others] = teams.filter((team) => {
    return team.role === "admin";
  });
  if (first !== undefined) {
    return [first, ...others];
  }
  const me = await client.getMyPlatformUser(read);
  const name = `${me.display || me.identifier || me.id}'s team`;
  return [
    await client.createPlatformTeam({ name, only_if_none: teams.length === 0 }, await write?.()),
  ];
}
