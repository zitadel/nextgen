import { getClient, getZitadelConfig } from "@zitadel/api/config";
import { endSession, isHttpUrl } from "@zitadel/api/runtime/session-end";

import { sessionStore } from "./hooks/session-store.js";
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
 * Signs the user out of the project of `configureZitadel()`.
 *
 * It does what `<zitadel-logout>` does: it revokes the session, tells the other tabs of the site and
 * fires `zitadel-signout`, here on `document`, waiting a bounded time for work that listeners pass
 * to `detail.waitUntil()`. {@link sessionStore} and the widgets on the page read the session again
 * on that event. The `display` and `identifier` of the event come from {@link sessionStore}, and are
 * empty if the page has not read the session.
 *
 * A user who is already signed out counts as success. It runs in the browser only.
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

  const { session } = sessionStore().getSnapshot();
  try {
    await endSession({
      client: getClient(project),
      project,
      target: document,
      detail: { display: session?.display ?? "", identifier: session?.identifier ?? "" },
    });
  } catch (error) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_FAILED",
      "Sign-out failed. Please try again.",
      { cause: error },
    );
  }

  if (redirectTo) {
    window.location.href = redirectTo;
  }
}
