import { getClient, getZitadelConfig, type ZitadelProject } from "@zitadel/api/config";
import {
  getMySessionCsrfToken,
  revokeMySession,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { AuthUnauthorizedError, SessProjectMismatchError } from "@zitadel/api/generated/errors";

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
 * Revokes the session. Resolves `false` when there was none of this project's to revoke.
 */
async function revokeSession(project: ZitadelProject): Promise<boolean> {
  const client = getClient(project);
  const init: RequestInit = { credentials: "include" };
  try {
    const { csrf_token } = await getMySessionCsrfToken(client, project.projectId, init);
    await revokeMySession(client, project.projectId, {
      ...init,
      headers: { "X-Zitadel-CSRF": csrf_token },
    });
    return true;
  } catch (error) {
    if (error instanceof AuthUnauthorizedError || error instanceof SessProjectMismatchError) {
      return false;
    }
    throw error;
  }
}

/**
 * Whether the last `zitadel-signout` fired here was for a session that was already gone. Another one
 * is not fired, or a listener that calls `signOut()` would call itself for as long as the page is
 * open.
 */
let firedWithoutSession = false;

/**
 * Settles once the listeners of the last `zitadel-signout` fired here are done. Every `signOut()`
 * waits for it before it navigates, including one that fired no event of its own.
 */
let listeners: Promise<void> = Promise.resolve();

/**
 * Fires `zitadel-signout` on the document, and waits up to two seconds for the work its listeners
 * pass to `detail.waitUntil()`.
 */
async function dispatchSignOut(): Promise<void> {
  const pending: unknown[] = [];
  document.dispatchEvent(
    new CustomEvent("zitadel-signout", {
      bubbles: true,
      composed: true,
      detail: {
        display: "",
        identifier: "",
        waitUntil: (work: unknown) => {
          pending.push(work);
        },
      },
    }),
  );
  let timeout: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([
    Promise.allSettled(pending),
    new Promise<void>((resolve) => {
      timeout = setTimeout(resolve, 2000);
    }),
  ]);
  clearTimeout(timeout);
}

/**
 * Where `@zitadel/components` keeps the page's session broadcast.
 */
const PAGE_BROADCAST = Symbol.for("@zitadel/components/session-broadcast");

/**
 * Tells the other tabs of the site, on the channel the components listen to.
 *
 * With the components on the page, it posts through their broadcast: a channel never delivers to
 * the object that posted, while one opened here would reach their listener and make this tab read
 * the session a second time.
 */
function tellOtherTabs(): void {
  const page = (globalThis as Record<symbol, { announce(change: "signed-out"): void } | undefined>)[
    PAGE_BROADCAST
  ];
  if (page) {
    page.announce("signed-out");
    return;
  }
  if (typeof BroadcastChannel === "undefined") {
    return;
  }
  try {
    const channel = new BroadcastChannel("zitadel-session");
    channel.postMessage({ change: "signed-out" });
    channel.close();
  } catch {
    return;
  }
}

/**
 * Signs the user out of the project of `configureZitadel()`.
 *
 * It does what `<zitadel-logout>` does: it revokes the session, tells the other tabs of the site and
 * fires `zitadel-signout`, here on `document`, waiting a bounded time for work that listeners pass
 * to `detail.waitUntil()`. The session hooks and the widgets on the page read the session again on
 * that event. The `display` and `identifier` of the event are empty.
 *
 * A user who is already signed out counts as success. A call that finds no session to end fires the
 * event once, and not again until a call has ended one, so a listener may call `signOut()`. It runs
 * in the browser only.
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

  let revoked: boolean;
  try {
    revoked = await revokeSession(project);
  } catch (error) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_FAILED",
      "Sign-out failed. Please try again.",
      { cause: error },
    );
  }

  if (revoked) {
    tellOtherTabs();
  }
  if (revoked || !firedWithoutSession) {
    firedWithoutSession = !revoked;
    listeners = dispatchSignOut();
  }
  await listeners;

  if (redirectTo) {
    window.location.href = redirectTo;
  }
}
