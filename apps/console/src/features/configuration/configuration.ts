import { api } from "@/api/zitadel";

/**
 * What the project's primary origins serve (`GET /configuration`): its
 * version, since when, the message and commit it came with, each resource
 * with its revision, and the origins that serve it. Every save changes it;
 * this module only reads it.
 */
export type LiveConfiguration = Awaited<ReturnType<typeof api.getConfiguration>>;

/** One resource the configuration serves, with the revision of it. */
export type ServedResource = LiveConfiguration["resources"][number];

/**
 * The configuration the project's primary origins serve, or `undefined` while
 * nothing has been applied to the project.
 */
export async function readLiveConfiguration(
  projectId: string,
): Promise<LiveConfiguration | undefined> {
  const configuration = await api.getConfiguration(projectId);
  return configuration.version === null ? undefined : configuration;
}

/** A commit as a person reads it: its first seven digits, as git abbreviates it. */
export function shortCommit(sha: string): string {
  return sha.slice(0, 7);
}
