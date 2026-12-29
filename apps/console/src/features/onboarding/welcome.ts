import { onSignup } from "@zitadel/sdk-core/zitadel";

import { zitadel } from "@/api/zitadel";
import { sessionCached } from "@/lib/session-cache";
import { getPlatformProjectId } from "@/runtime/runtime";

/** What someone who signs up starts with: a team of their own and a first project. */
const welcome = onSignup(async ({ person, zitadel }) => {
  const team = await zitadel.teams.create({ name: `${person.name}'s team` });
  await zitadel.projects.create({ name: "My first project", team });
});

/**
 * Runs {@link welcome} once per sign-in: the `_authed` guard asks on every
 * navigation. Only the platform has teams of its people, so a console signed
 * in to an ordinary project has nobody to welcome.
 */
export const welcomeOnce = sessionCached(async () => {
  if (getPlatformProjectId()) await welcome(zitadel);
}, Number.POSITIVE_INFINITY);

/**
 * The team a claimed project goes to: one the person administers, else a new
 * one. Someone who arrives with a project to claim needs a team, not another
 * project, so this is not {@link welcome}.
 */
export async function teamForClaim() {
  const teams = await zitadel.teams.list();
  const theirs = teams.find((team) => team.role === "admin");
  if (theirs) return theirs;
  const { name } = await zitadel.me();
  return zitadel.teams.create({ name: `${name}'s team`, onlyIfNone: teams.length === 0 });
}
