import type { LocalPath } from "@zitadel/api/runtime/localpath";
import { SIGN_IN_PARAMS, signInOptionsProblem } from "@zitadel/api/runtime/sign-in-options";

import { ZitadelRuntimeError } from "./runtime-error.js";
import type { ZitadelFlowPurpose } from "./types.js";

/**
 * The options that shape the login page a visitor is sent to. They are shared by `signIn()`, by the
 * server `ensureAuthenticated()` and by the `signedIn()` route guard, which put them on the URL of
 * the login page, where `<zitadel-login>` reads them. They shape only the redirect of a signed-out
 * visitor: a signed-in visitor is never checked against them.
 *
 * Only `login` and `register` run on the default flow. The other purposes are reserved, so a
 * project needs a flow definition that serves one before `flowPurpose` can open it.
 *
 * The account name is visible in the URL, in server logs and in the browser history. It carries no
 * secret, and the server never trusts it: the login page only pre-fills the field and never submits
 * it for the user. Pass an address, never a password or a token.
 *
 * @example
 * ```ts
 * import type { ZitadelLoginPageOptions } from "@zitadel/sdk-core/session";
 *
 * const options: ZitadelLoginPageOptions = {
 *   accountName: "ada@example.com",
 *   flowPurpose: "register",
 *   teamId: "team-1",
 * };
 * ```
 */
export interface ZitadelLoginPageOptions {
  /**
   * The account name to pre-fill in the sign-in field, such as an email address.
   *
   * It must have at most 254 characters and no control or bidirectional control character. It is never submitted for the
   * user and never looked up, and an authorization request's own login hint takes its place.
   *
   * @defaultValue unset, the field starts empty
   * @example "ada@example.com"
   */
  readonly accountName?: string;

  /**
   * The screen to open, such as `"register"` for the sign-up screen.
   *
   * It must be one of the known purposes. The server may add purposes, so a purpose it does not
   * know is refused here and ignored on the login page.
   *
   * @defaultValue unset, nothing is sent and the login page's own purpose applies
   * @example "register"
   */
  readonly flowPurpose?: ZitadelFlowPurpose;

  /**
   * The team to scope the sign-in to. At most 128 characters and no control or bidirectional control character.
   *
   * @defaultValue unset, the sign-in is not scoped to a team
   * @example "team-1"
   */
  readonly teamId?: string;
}

/**
 * The login page path with the sign-in options on its query, ready for the `next` parameter.
 *
 * Every place that sends a visitor to the login page builds the URL here, so `signIn()`, the
 * server guards and the route guards give the same one. An omitted option adds nothing.
 *
 * @param login - The login page.
 * @param options - The sign-in options.
 * @param caller - The name of the function that refuses a bad option, such as `"signIn()"`.
 * @returns The login page with the options set.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 * purpose, `accountName` is longer than 254 characters or holds a control or bidirectional control character, or `teamId`
 * is longer than 128 characters or holds a control or bidirectional control character. The message
 * never holds the value.
 *
 * @example
 * ```ts
 * withLoginPageOptions(login, { flowPurpose: "register" }, "signIn()").toString();
 * // "/login?flow_purpose=register"
 * ```
 *
 * @internal
 */
export function withLoginPageOptions(
  login: LocalPath,
  options: ZitadelLoginPageOptions,
  caller: string,
): LocalPath {
  const problem = signInOptionsProblem(options);
  if (problem !== undefined) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      `${caller} refused to navigate: ${problem.message}`,
    );
  }
  return login.withParams({
    [SIGN_IN_PARAMS.accountName]: options.accountName,
    [SIGN_IN_PARAMS.flowPurpose]: options.flowPurpose,
    [SIGN_IN_PARAMS.teamId]: options.teamId,
  });
}

/**
 * Refuses sign-in options that the login redirect could not carry.
 *
 * The middleware of every SDK checks its `signInOptions` with this when it is created, so a bad
 * value fails the app at start. Where the middleware is one function that runs on every request, as
 * in Next.js and TanStack Start, that is on every request. The redirect checks the options again
 * when it is built.
 *
 * @param options - The sign-in options of the middleware, or `undefined` when none are set.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 * purpose, or `accountName` or `teamId` is too long or holds a control character. The message never
 * holds the value.
 *
 * @example
 * ```ts
 * assertSignInOptions({ teamId: "team-1" });
 * ```
 *
 * @internal
 */
export function assertSignInOptions(options?: ZitadelLoginPageOptions): void {
  const problem = options === undefined ? undefined : signInOptionsProblem(options);
  if (problem !== undefined) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      `protectedRoutes refused to navigate: ${problem}`,
    );
  }
}
