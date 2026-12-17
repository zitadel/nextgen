import { getZitadelConfig } from "@zitadel/api/config";
import { pageSession } from "@zitadel/components/session";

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
 * Whether `target` is an `http:` or `https:` URL once resolved against `base`.
 */
function isHttpUrl(target: string, base: string): boolean {
  return URL.canParse(target, base) && /^https?:$/.test(new URL(target, base).protocol);
}

/**
 * Signs the user out of the project of `configureZitadel()`, and then navigates to `redirectTo` when
 * you pass one.
 *
 * When the call ends a session, it tells the other tabs of the site and fires `zitadel-signout` on
 * `document`. The event bubbles to `window`, and its `display` and `identifier` are empty. The call
 * that navigates waits for work that a listener passes to `detail.waitUntil()`, for two seconds per
 * event at most.
 *
 * A user who is already signed out counts as success. `zitadel-signout` does not fire then, so a
 * listener for it can call `signOut()` without starting a loop. This differs from the sign-out
 * button of `<zitadel-logout>` and `<zitadel-session>`, which fires the event on every click.
 *
 * Afterwards the session hooks and the widgets on the page show the user as signed out. A call that
 * ends nothing gets there without reading the session, so a call from a session subscriber does not
 * loop, also not while the session cannot be read.
 *
 * Calls made while a revoke is in flight share it. A call made while the first one still waits for
 * listener work resolves without waiting for that work, and leaves the navigation to the first
 * call, which goes to the `redirectTo` that was passed last by a call that succeeded.
 *
 * It runs in the browser only.
 *
 * @param options - Where to go once signed out.
 * @returns Once the session is revoked and, for the first of overlapping calls, any navigation has
 * started.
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
  if (redirectTo && !isHttpUrl(redirectTo, document.baseURI)) {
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
    await pageSession(project).signOut({
      redirectTo,
      // Calls made meanwhile share the revoke, so one that never answered would otherwise block
      // every sign-out on the page.
      init: { signal: AbortSignal.timeout(10_000) },
    });
  } catch (error) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_FAILED",
      "Sign-out failed. Please try again.",
      { cause: error },
    );
  }
}
