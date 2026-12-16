import { DEFAULT_PROXY_PATH, getClient, getZitadelConfig } from "@zitadel/api/config";
import { endSession, isHttpUrl } from "@zitadel/api/runtime/session-end";

import type { ZitadelConfig } from "./config.js";
import { sessionStore, type ZitadelSessionSnapshot } from "./hooks/session-store.js";
import { onPage, storeControl, type ZitadelStoreControl } from "./hooks/store.js";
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

  /**
   * The project to sign out of, for an app that configures its widgets with `projectId` and
   * `proxyPath` instead of calling `configureZitadel()`, or that uses more than one project.
   *
   * It wins over `configureZitadel()`. The session and user hooks read the project of
   * `configureZitadel()`, so a sign-out of another project leaves them as they are.
   *
   * @defaultValue the project of `configureZitadel()`
   */
  project?: ZitadelConfig & { readonly platform?: boolean };
}

/**
 * How long a sign-out waits to learn who is signed in, for the detail of `zitadel-signout`.
 */
const IDENTITY_WAIT_MS = 2000;

/**
 * Waits for the page's store to have an answer, for a bounded time.
 */
async function answerOrTimeout(settled: Promise<unknown>): Promise<void> {
  let timeout: ReturnType<typeof setTimeout> | undefined;
  const expired = new Promise<void>((resolve) => {
    timeout = setTimeout(resolve, IDENTITY_WAIT_MS);
  });
  await Promise.race([settled, expired]);
  clearTimeout(timeout);
}

/**
 * Whether navigating to `target` loads a document, as opposed to moving to a fragment of this one.
 */
function leavesDocument(target: string): boolean {
  const next = new URL(target, document.baseURI);
  const current = new URL(window.location.href);
  next.hash = "";
  current.hash = "";
  return !target.includes("#") || next.href !== current.href;
}

/**
 * Signs the user out of the configured project.
 *
 * It is a plain function and not a hook, so it can be called from an event handler or code outside
 * any component. It does what `<zitadel-logout>` does: it revokes the session, tells the other tabs
 * of the site, and fires `zitadel-signout`, here on `document`, waiting a bounded time for work that
 * listeners pass to `detail.waitUntil()`. Once the server has revoked the session, {@link sessionStore}
 * shows signed out without another request, and a `<zitadel-session>` or `<zitadel-logout>` on the
 * page reads the session again. With a `redirectTo` that leaves the page, the hooks keep their
 * answer until the next page loads, so a guard for signed-out visitors does not navigate first.
 *
 * A user who is already signed out counts as success. The `display` and `identifier` of the event
 * are empty when the session could not be read within two seconds.
 *
 * It runs in the browser only, after `configureZitadel()` or with a `project`.
 *
 * @param options - Where to go once signed out.
 * @returns Once the user is signed out and any navigation has started.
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
 * try {
 *   await signOut({ redirectTo: "/" });
 * } catch (error) {
 *   console.error("Still signed in:", error);
 * }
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
  if (redirectTo !== undefined && !isHttpUrl(redirectTo, document.baseURI)) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      "signOut() refused to navigate: redirectTo must use http or https.",
    );
  }

  const configured = getZitadelConfig();
  const project = options.project
    ? { ...options.project, proxyPath: options.project.proxyPath ?? DEFAULT_PROXY_PATH }
    : configured;
  if (!project?.projectId) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SIGN_OUT_NO_PROJECT",
      "No project id is known: call configureZitadel() first, or pass `project` to signOut().",
    );
  }

  // The hooks read the configured project, so only a sign-out of that project changes them.
  const store =
    configured?.projectId === project.projectId && configured.platform === project.platform
      ? sessionStore()
      : undefined;
  if (store?.getSnapshot().status === "loading") {
    await answerOrTimeout(store.settled());
  }
  const session = store?.getSnapshot().session;
  const leaving = Boolean(redirectTo) && leavesDocument(redirectTo ?? "");
  try {
    await endSession({
      client: getClient(project),
      project,
      target: document,
      detail: {
        display: session?.display ?? "",
        identifier: session?.identifier ?? "",
      },
      onRevoked: () => {
        const control: ZitadelStoreControl<ZitadelSessionSnapshot> | undefined =
          store && storeControl<ZitadelSessionSnapshot>(store);
        if (leaving) {
          // A guard that sends signed-out visitors to the login page must not beat `redirectTo`.
          control?.hold();
        } else {
          control?.answer({
            status: "unauthenticated",
            session: null,
            error: null,
            isRefreshing: false,
          });
        }
      },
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
