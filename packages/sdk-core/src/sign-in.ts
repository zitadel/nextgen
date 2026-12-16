import { RETURN_PATH_PARAM, safeReturnPath } from "@zitadel/api/runtime/return-path";
import { isHttpUrl } from "@zitadel/api/runtime/session-end";

import { onPage } from "./hooks/store.js";
import { ZitadelRuntimeError } from "./runtime-error.js";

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
 * const options: ZitadelSignInOptions = { redirectTo: "/reports?tab=open", loginPath: "/login" };
 * ```
 */
export interface ZitadelSignInOptions {
  /**
   * The path to return to after sign-in, such as `/reports?tab=open`.
   *
   * It travels to the login page in the `next` query parameter, which `<zitadel-login>` follows. It
   * must be a path on the app's own origin, starting with a single `/`: a full URL, another origin
   * and `//host` are refused, because the login page would not follow them. When unset, the login
   * page decides where the user goes.
   */
  redirectTo?: string;

  /**
   * The page of the app that renders `<zitadel-login>`.
   *
   * Set it to the same value as the `loginPath` of the server middleware, if the app has one. A
   * query string of its own is kept. It must be on the app's own origin. It is used as written, so
   * an app served under a base path includes it, as in `"/app/login"`.
   *
   * @defaultValue "/login"
   */
  loginPath?: string;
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
 * @param options - Where the login page is, and where to return to afterwards.
 * @throws `ZitadelRuntimeError` with the code `E_ZITADEL_NO_BROWSER` when called on a server, or
 * `E_ZITADEL_NAVIGATION_REFUSED` when `loginPath` is not an http(s) URL on this origin or `redirectTo` is not a
 * path on this origin. Nothing is navigated then.
 *
 * @example
 * ```ts
 * import { signIn } from "@zitadel/sdk-core/session";
 *
 * signIn({ redirectTo: "/reports?tab=open" });
 * // the browser goes to /login?next=%2Freports%3Ftab%3Dopen
 * ```
 */
export function signIn(options: ZitadelSignInOptions = {}): void {
  if (!onPage()) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NO_BROWSER",
      "signIn() navigates the browser; on a server, redirect with your framework's response.",
    );
  }

  const { loginPath = DEFAULT_LOGIN_PATH, redirectTo } = options;
  if (
    !isHttpUrl(loginPath, document.baseURI) ||
    new URL(loginPath, document.baseURI).origin !== new URL(window.location.href).origin
  ) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      "signIn() refused to navigate: loginPath must be an http or https URL on this origin.",
    );
  }

  const url = new URL(loginPath, document.baseURI);
  if (redirectTo !== undefined) {
    const path = safeReturnPath(redirectTo, window.location.href);
    if (path === undefined) {
      throw new ZitadelRuntimeError(
        "E_ZITADEL_NAVIGATION_REFUSED",
        "signIn() refused to navigate: redirectTo must be a path on this origin, such as /reports.",
      );
    }
    url.searchParams.set(RETURN_PATH_PARAM, path);
  }

  window.location.href = url.href;
}
