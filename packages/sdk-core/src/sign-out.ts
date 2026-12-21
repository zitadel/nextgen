import { getZitadelConfig } from "@zitadel/api/config";
import { Session } from "@zitadel/components/session";

import { onPage } from "./hooks/store.js";
import { ZitadelRuntimeError } from "./runtime-error.js";

/**
 * The options of {@link signOut}.
 *
 * @example
 * ```ts
 * import type { ZitadelSignOutOptions } from "@zitadel/sdk-core/session";
 *
 * const options: ZitadelSignOutOptions = { redirectTo: "/" };
 * ```
 */
export interface ZitadelSignOutOptions {
  /**
   * The path or URL to navigate to once the user is signed out.
   *
   * It must resolve to an `http:` or `https:` URL; anything else is refused before the session is
   * touched. It is chosen by the app, so another origin is allowed: never pass a value read from
   * the page URL without checking it. When unset or empty, the page stays where it is.
   */
  redirectTo?: string;
}

/**
 * Signs the user out of the project of `configureZitadel()`, and then navigates to `redirectTo` when
 * you pass one.
 *
 * When the call ends a session, it tells the other tabs of the site and fires `zitadel-signout` on
 * `document`. The event bubbles to `window`, and its `display` and `identifier` name the user the page
 * showed. Nothing
 * waits for its listeners: if something must finish before the user is signed out, do it before
 * you call `signOut()`.
 *
 * A user who is already signed out counts as success. `zitadel-signout` does not fire when the page
 * showed nobody, so a listener for it can call `signOut()` without starting a loop. It does fire when
 * the page showed a user whose session had already ended, once for each shown session. This differs from the sign-out
 * button of `<zitadel-logout>` and `<zitadel-session>`, which fires the event on every click.
 *
 * Afterwards the session hooks and the widgets on the page show the user as signed out, unless
 * `redirectTo` leaves the page: they then keep what they showed until the page is gone. A call that
 * ends nothing gets there without reading the session again, so a call from a session subscriber does not
 * loop, also not while the session cannot be read.
 *
 * Calls made at the same time share one revoke.
 *
 * It runs in the browser only.
 *
 * @param options - Where to go once signed out.
 * @returns Once the session is revoked and any navigation has started.
 * @throws `ZitadelRuntimeError`, as a rejection, with the code `E_ZITADEL_SIGN_OUT_FAILED` when the
 * session could not be revoked (the `cause` says why), `E_ZITADEL_NAVIGATION_REFUSED` when
 * `redirectTo` is not an http(s) target, `E_ZITADEL_SIGN_OUT_NO_PROJECT` before
 * `configureZitadel()`, or `E_ZITADEL_NO_BROWSER` on a server. It does not navigate in any of these
 * cases.
 *
 * @example
 * ```ts
 * import { signOut } from "@zitadel/sdk-core/session";
 *
 * await signOut({ redirectTo: "/" });
 * ```
 */
export async function signOut(options: ZitadelSignOutOptions = {}): Promise<void> {
  if (!onPage()) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NO_BROWSER",
      "signOut() ends the browser's session; on a server, use your framework SDK's server entry.",
    );
  }

  const { redirectTo } = options;
  if (redirectTo && !Session.allows(redirectTo)) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      "signOut() refused to navigate: redirectTo must use http or https.",
    );
  }

  const project = getZitadelConfig();
  if (!project?.projectId) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_NO_PROJECT",
      "No project id is known: call configureZitadel() before signOut().",
    );
  }

  try {
    await Session.of(project).signOut({ redirectTo });
  } catch (error) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_FAILED",
      "Sign-out failed. Please try again.",
      { cause: error },
    );
  }
}
