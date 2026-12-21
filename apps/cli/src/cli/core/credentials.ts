import { Environment, type EnvironmentKey } from "@/lib/environment";
import { SignIn } from "@/lib/sign-in";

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
 * The variable a person's token is read from, ahead of the sign-in
 * `zitadel login` keeps: a personal access token, for a CI job or an agent
 * with no person to sign in. It is read from the process environment alone,
 * never from a project's `.env` files, because the token is the person's and
 * not the project's.
 */
const PERSON_TOKEN_VARIABLE = "ZITADEL_TOKEN";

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

/** A person's token, and where it came from. */
export interface PersonToken {
  /** The token. */
  token: string;
  /** `ZITADEL_TOKEN`, or the sign-in `zitadel login` kept. */
  via: "ZITADEL_TOKEN" | "sign-in";
}

/**
 * The person's token at `server`: `ZITADEL_TOKEN`, else the sign-in
 * `zitadel login` kept. `ZITADEL_TOKEN` goes only to a server named on the
 * command line, in the process environment or with `zitadel project use`,
 * never to one only a file in the folder names; the sign-in is kept per
 * server and goes to its own. A dry run sends nothing, so it takes the
 * sign-in's token as it was stored rather than refresh it; a machine with no
 * config directory has nobody signed in.
 *
 * @param server - The server, as the environment names it.
 * @param source - Where the server came from; undefined when nothing named it.
 * @param run - The run's environment, abort signal and whether it is a dry
 *   run, and `address`: where the request goes, when that is not `server` as
 *   named. `LocalRuntime.addressFor` answers a local server this project
 *   started at the address it was recorded at, whichever spelling
 *   (`localhost`, `127.0.0.1`, `[::1]`) named it. The sign-in is the one kept
 *   for that address, else the one kept for `server` as named, where
 *   `zitadel login` keeps it when it was given that spelling: the request goes
 *   to the address either way. `ZITADEL_TOKEN`'s rule still goes by `server`
 *   and `source`.
 * @returns The token, or undefined when there is neither.
 * @throws {ZitadelError} When `ZITADEL_TOKEN` was held back and nobody signed in there.
 */
export async function personTokenAt(
  server: string,
  source: string | undefined,
  run: { env: NodeJS.ProcessEnv; signal: AbortSignal; dryRun?: boolean; address?: string },
): Promise<PersonToken | undefined> {
  const given = givenPersonToken(run.env, source);
  if (given.token !== undefined) {
    return { token: given.token, via: "ZITADEL_TOKEN" };
  }
  const signIn = await keptSignIn([run.address ?? server, server], run);
  const token =
    signIn === undefined
      ? undefined
      : run.dryRun === true
        ? (await signIn.stored())?.access_token
        : await signIn.accessToken();
  if (token === undefined && given.withheld && source !== undefined) {
    refuseGivenTokenTo(server, source);
  }
  return token === undefined ? undefined : { token, via: "sign-in" };
}

/**
 * The first of `servers` someone signed in at with `zitadel login`, tried in
 * order: the address a request goes to, then the server as named, where the
 * sign-in is kept when `zitadel login` was given that spelling.
 *
 * @param servers - Where to look, nearest first.
 * @param run - The run's environment and signal.
 * @returns The sign-in, or undefined when none of them has one, or the
 *   machine has no config directory to keep one in.
 */
export async function keptSignIn(
  servers: readonly string[],
  run: { env: NodeJS.ProcessEnv; signal: AbortSignal },
): Promise<SignIn | undefined> {
  for (const server of new Set(servers)) {
    const signIn = SignIn.findAt(server, { env: run.env, signal: run.signal });
    if (signIn === undefined) {
      return undefined;
    }
    if ((await signIn.stored()) !== undefined) {
      return signIn;
    }
  }
  return undefined;
}
