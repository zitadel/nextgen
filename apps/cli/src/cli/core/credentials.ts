import { Environment, type EnvironmentKey } from "@/lib/environment";
import { PERSON_TOKEN_VARIABLE } from "@/lib/sign-in";

import { type Refusal, refusalError } from "./refusal";

/**
 * The credentials a command can authenticate with, and the variable each one
 * is read from. A command declares which one it needs (`static credential` on
 * {@link import("./environment-command").EnvironmentCommand}); the other is
 * never tried in its place, because a token that works but carries the wrong
 * reach is worse than a command that stops and names the variable it wants.
 */
export const CREDENTIALS = {
  project: "ZITADEL_PROJECT_SECRET",
  preview: "ZITADEL_PUBLISHABLE_KEY",
} as const satisfies Record<string, EnvironmentKey>;

export type CredentialKind = keyof typeof CREDENTIALS;

/**
 * The id of the platform's own project. It is the platform, not a project a
 * command acts on: its accounts are the platform commands, such as
 * `zitadel platform user list`, and nothing else in
 * it is a project command's to change.
 */
const PLATFORM_PROJECT_ID = "proj_platform";

/** How `--project` or `zitadel project use` is refused the platform's own project. */
const PLATFORM_IS_NO_PROJECT_REFUSAL = {
  code: "E_VALIDATION",
  message: "{project} is the platform, not a project",
  hint: "The platform's own accounts are listed with `zitadel platform user list`, `zitadel platform team list` and `zitadel platform session list`. Name one of your projects instead; `zitadel project list` lists them.",
  next: [{ id: "project:list" }],
} as const satisfies Refusal;

/**
 * The project a project secret is for, as its prefix names it:
 * `zsk_<project>.<jwe>`, or the older `zsk_<cell>_<project>.<jwe>`.
 *
 * @param secret - The secret.
 * @returns The project's id, or undefined when the secret names none.
 */
export function projectOfSecret(secret: string): string | undefined {
  const named = /^zsk_(?:[a-z0-9]{1,16}_)?(proj_[A-Za-z0-9_-]{1,64})\.[^.]/.exec(secret);
  return named?.[1];
}

/**
 * Refuses the platform's own project where a command was asked to act on a
 * project: it is the platform, which the platform commands act on.
 *
 * @param projectId - The project named, if one was.
 * @throws {ZitadelError} `E_VALIDATION` when it is the platform's own project.
 */
export function refusePlatformProject(projectId: string | undefined): void {
  if (projectId === PLATFORM_PROJECT_ID) {
    throw refusalError(PLATFORM_IS_NO_PROJECT_REFUSAL, { project: projectId });
  }
}

/**
 * Where a server may come from for `ZITADEL_TOKEN` to be sent to it: named on
 * the command line, in the process environment, or with
 * `zitadel project use`. A file in the folder is not one of them, because
 * anyone who can commit to the folder writes it, and the token is not bound
 * to any server.
 */
const SERVER_SOURCES_A_GIVEN_TOKEN_GOES_TO: ReadonlySet<string> = new Set([
  "--server",
  "process environment",
  Environment.CHOSEN_PROJECT,
]);

/** How `ZITADEL_TOKEN` is refused a server only a file in the folder names. */
const GIVEN_TOKEN_NOT_FOR_A_FOLDER_SERVER_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "ZITADEL_TOKEN is not sent to {server}, which only {source} names",
  hint: "A file in the folder can name any server, so ZITADEL_TOKEN goes only to a server named with --server, in the process environment, or with `zitadel project use`. Pass --server {server} if that is the one, or run `zitadel login` in a terminal to sign in to it.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * The variables a person token is looked up in, for a server that came from
 * `source`: without `ZITADEL_TOKEN` when only a file in the folder named the
 * server. A sign-in kept for that very server is still found, because it is
 * kept per server.
 *
 * @param env - The process environment.
 * @param source - Where the server came from; undefined when the person typed it.
 * @returns The variables to look in, and whether `ZITADEL_TOKEN` was held back.
 */
export function personTokenEnv(
  env: NodeJS.ProcessEnv,
  source: string | undefined,
): { env: NodeJS.ProcessEnv; withheld: boolean } {
  const given = env[PERSON_TOKEN_VARIABLE]?.trim();
  if (
    given === undefined ||
    given === "" ||
    source === undefined ||
    SERVER_SOURCES_A_GIVEN_TOKEN_GOES_TO.has(source)
  ) {
    return { env, withheld: false };
  }
  return { env: { ...env, [PERSON_TOKEN_VARIABLE]: undefined }, withheld: true };
}

/**
 * Refuses a run whose `ZITADEL_TOKEN` was held back from a server only a file
 * in the folder names, and that has no other way to act as the person.
 *
 * @param server - The server.
 * @param source - The file that named it.
 * @throws {ZitadelError} `E_CREDENTIAL_MISSING`, always.
 */
export function refuseGivenTokenTo(server: string, source: string): never {
  throw refusalError(GIVEN_TOKEN_NOT_FOR_A_FOLDER_SERVER_REFUSAL, { server, source });
}
