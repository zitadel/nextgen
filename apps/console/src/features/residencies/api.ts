import { api } from "@/api/zitadel";
import { sessionCached } from "@/lib/session-cache";

import { hasCells, initialResidency, type Residency } from "./model";

/**
 * `listResidencies`, shared by its callers for a few minutes: the cells a
 * deployment has change when an operator adds one, not between two screens.
 */
const listResidenciesCached = sessionCached(
  async (): Promise<Residency[]> => (await api.listResidencies()).residencies,
  5 * 60_000,
);

/**
 * The cells a project can be created in, or none on a deployment without
 * cells. Public, so the claim page reads it before anyone signs in. A failed
 * read answers none: a region, a residency picker and the deletion notice are
 * decoration, and a screen never fails for them (`model.ts`).
 */
export async function fetchResidencies(): Promise<Residency[]> {
  try {
    return await listResidenciesCached();
  } catch {
    return [];
  }
}

/**
 * The default residency of the signed-in person's personal team: the team a
 * project they create belongs to, whose default places it when no residency
 * is named. `undefined` when the team names none, or cannot be read.
 */
export async function fetchPersonalTeamResidency(): Promise<string | undefined> {
  try {
    const { teams } = await api.listMyPlatformTeams();
    const personal = teams.find((team) => team.personal);
    if (!personal) return undefined;
    return (await api.getPlatformTeam(personal.id)).default_residency;
  } catch {
    return undefined;
  }
}

/**
 * Sets a platform team's default residency (`updatePlatformTeam`): the cell
 * its new projects are created in when none is named.
 */
export async function setTeamDefaultResidency(teamId: string, residency: string): Promise<void> {
  await api.updatePlatformTeam(teamId, { default_residency: residency });
}

/** The cells a new project can go to, and the one it starts with. */
export interface ResidencyChoice {
  residencies: Residency[];
  initial: string | undefined;
}

/**
 * What the new project's region picker offers: the deployment's cells, and
 * the personal team's default (else the platform's) to start from. `null`
 * on a deployment without cells, which has no picker.
 */
export async function fetchResidencyChoice(): Promise<ResidencyChoice | null> {
  const residencies = await fetchResidencies();
  if (!hasCells(residencies)) return null;
  return {
    residencies,
    initial: initialResidency(residencies, await fetchPersonalTeamResidency()),
  };
}
