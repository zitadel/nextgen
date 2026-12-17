import { api } from "@/api/zitadel";

/**
 * What the project's primary origins serve (`GET /configuration`): the
 * revision last applied, when, the message and commit it came with, each
 * resource with its revision, and the origins that serve it. An apply
 * (`zitadel deploy`) is the only way it changes, so the console only reads it.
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
  return configuration.revision === null ? undefined : configuration;
}

/** The digest's prefix, which every revision starts with. */
const REVISION_PREFIX = "sha256:";

/** How many hex digits of the digest a person reads, as git abbreviates a commit. */
const SHORT_DIGITS = 12;

/**
 * A revision as a person reads it: its first hex digits, as `zitadel deploy`
 * prints it. A value without the digest's prefix is shown whole.
 */
export function shortRevision(revision: string): string {
  return revision.startsWith(REVISION_PREFIX)
    ? revision.slice(REVISION_PREFIX.length, REVISION_PREFIX.length + SHORT_DIGITS)
    : revision;
}

/** A commit as a person reads it: its first seven digits, as git abbreviates it. */
export function shortCommit(sha: string): string {
  return sha.slice(0, 7);
}
