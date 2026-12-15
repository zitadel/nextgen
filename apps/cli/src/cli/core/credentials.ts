import { Environment, type EnvironmentKey } from "@/lib/environment";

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
 * The project a person signed in with `zitadel login` acts on when nothing
 * names one: their home project, the platform project their account lives in
 * (`domain.PlatformProjectID` on the server). The server signs people in to
 * the platform with OAuth only where the platform project has this id.
 */
export const HOME_PROJECT_ID = "proj_platform";

/**
 * The variable a person's token is read from, ahead of the sign-in
 * `zitadel login` keeps: a personal access token, for a CI job or an agent
 * with no person to sign in. It is read from the process environment alone,
 * never from a project's `.env` files, because the token is the person's and
 * not the project's.
 */
const PERSON_TOKEN_VARIABLE = "ZITADEL_TOKEN";

/**
 * The project a project secret is for, as its prefix names it:
 * `zsk_<project>.<jwe>`.
 *
 * @param secret - The secret.
 * @returns The project's id, or undefined when the secret names none.
 */
export function projectOfSecret(secret: string): string | undefined {
  const named = /^zsk_(proj_[A-Za-z0-9_-]{1,64})\.[^.]/.exec(secret);
  return named?.[1];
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
 * The token a run was given in `ZITADEL_TOKEN` for a server that came from
 * `source`, and whether it was held back: it is never sent to a server only a
 * file in the folder names.
 *
 * @param env - The process environment.
 * @param source - Where the server came from; undefined when nothing named it (the cloud).
 * @returns The token, if it may be sent, and whether one was given but held back.
 */
export function givenPersonToken(
  env: NodeJS.ProcessEnv,
  source: string | undefined,
): { token: string | undefined; withheld: boolean } {
  const given = env[PERSON_TOKEN_VARIABLE]?.trim();
  if (given === undefined || given === "") {
    return { token: undefined, withheld: false };
  }
  if (source === undefined || SERVER_SOURCES_A_GIVEN_TOKEN_GOES_TO.has(source)) {
    return { token: given, withheld: false };
  }
  return { token: undefined, withheld: true };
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
