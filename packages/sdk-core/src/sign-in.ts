import { fail } from "./fail.js";
import { LocalPath } from "@zitadel/api/runtime/localpath";

import { onPage } from "./hooks/store.js";
import { ZitadelRuntimeError } from "./runtime-error.js";
import { type ZitadelLoginPageOptions, withLoginPageOptions } from "./sign-in-options.js";

/**
 * The login page of an app that names none, the same default as the `loginPath` of the server
 * SDKs' middleware.
 */
const DEFAULT_LOGIN_PATH = "/login";

/**
 * The options of {@link signIn}.
 *
 * @example
 * ```ts
 * import type { ZitadelSignInOptions } from "@zitadel/sdk-core/session";
 *
 * const options: ZitadelSignInOptions = {
 *   redirectTo: "/reports?tab=open",
 *   loginPath: "/login",
 *   accountName: "ada@example.com",
 *   flowPurpose: "register",
 *   teamId: "team-1",
 * };
 * ```
 */
export interface ZitadelSignInOptions extends ZitadelLoginPageOptions {
  /**
   * The path to return to after sign-in, such as `/reports?tab=open`.
   *
   * It travels to the login page in the `next` query parameter, which `<zitadel-login>` follows. It
   * must be a path on the app's own origin, starting with a single `/`: a full URL, another origin
   * and `//host` are refused, because the login page would not follow them. When unset or empty, the login
   * page decides where the user goes.
   */
  redirectTo?: string;

  /**
   * The page of the app that renders `<zitadel-login>`.
   *
   * Set it to the same value as the `loginPath` of the server middleware, if the app has one. A
   * query string of its own is kept. It must be a path on the app's own origin. It is used as written, so
   * an app served under a base path includes it, as in `"/app/login"`.
   *
   * @defaultValue "/login"
   */
  loginPath?: string;
}

/**
 * The error for an option that is not a path on the app's origin.
 */
function refused(option: keyof ZitadelSignInOptions, example: string): ZitadelRuntimeError {
  return new ZitadelRuntimeError(
    "E_ZITADEL_NAVIGATION_REFUSED",
    `signIn() refused to navigate: ${option} must be a path on this origin, such as ${example}.`,
  );
}

/**
 * Sends the browser to the app's login page.
 *
 * It is a plain function and not a hook, so it can be called from an event handler, a route guard
 * or code outside any component. It only navigates: the sign-in itself happens in
 * `<zitadel-login>` on the login page. It does not look at the session, so a signed-in user is sent
 * to the login page too.
 *
 * It runs in the browser only. On a server, redirect with the framework's own response instead.
 *
 * @param options - Where the login page is, where to return to afterwards, and the account name,
 * screen and team to open it with. They travel to the login page in the `account_name`,
 * `flow_purpose` and `team_id` query parameters, next to `next`; an omitted one adds nothing.
 * @throws `ZitadelRuntimeError` with the code `E_ZITADEL_NO_BROWSER` when called on a server, or
 * `E_ZITADEL_NAVIGATION_REFUSED` when `loginPath` or `redirectTo` is not a path on this origin,
 * `flowPurpose` is not a known purpose, `accountName` has more than 254 characters or a control or bidirectional control character, or `teamId`
 * has more than 128 characters or a control or bidirectional control character. Nothing is navigated then.
 *
 * @example
 * ```ts
 * import { signIn } from "@zitadel/sdk-core/session";
 *
 * signIn({ redirectTo: "/reports?tab=open" });
 * // the browser goes to /login?next=%2Freports%3Ftab%3Dopen
 *
 * signIn({ accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" });
 * // the browser goes to /login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1
 * ```
 */
export function signIn(options: ZitadelSignInOptions = {}): void {
  if (!onPage()) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NO_BROWSER",
      "signIn() navigates the browser; on a server, redirect with your framework's response.",
    );
  }

  const page = window.location.href;
  const login =
    LocalPath.parse(options.loginPath || DEFAULT_LOGIN_PATH) ??
    fail(refused("loginPath", "/login"));
  const next = options.redirectTo
    ? (LocalPath.of(options.redirectTo, page) ?? fail(refused("redirectTo", "/reports")))
    : undefined;

  withLoginPageOptions(login, options, "signIn()").withNext(next).go();
}
