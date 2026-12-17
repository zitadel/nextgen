import { getZitadelConfig, type ZitadelProject } from "@zitadel/api/config";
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
 * Fires `zitadel-signout` on the document before it returns, as the widgets do. The promise waits
 * for the work the listeners pass to `detail.waitUntil()`, for two seconds at most.
 */
async function fireSignout(): Promise<void> {
  const pending: unknown[] = [];
  document.dispatchEvent(
    new CustomEvent("zitadel-signout", {
      bubbles: true,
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
 * What a revoke leaves to wait for: the work of the `zitadel-signout` listeners. It is wrapped in an
 * object, because a promise that resolves with a promise waits for it, and only the call that
 * navigates waits for this work.
 */
type Revoked = { work: Promise<void> };

/**
 * Signs out through the page's session of the project, which every hook and widget shows, or rejects
 * with the error `signOut()` documents.
 *
 * `zitadel-signout` fires only for a session that was ended, so a listener for it can call
 * `signOut()` without starting a loop. It fires before the page shows the user as signed out,
 * because that removes the components, and their listeners, which show only to a signed-in user.
 *
 * Both requests share a ten-second limit. Calls made meanwhile share the revoke, so one that never
 * answered would otherwise block every sign-out on the page.
 */
function endSession(project: ZitadelProject): Promise<Revoked> {
  // Resolves as soon as the event has fired. Waiting for the page session too would wait for the
  // listeners' work, and a listener may be waiting for this very call.
  return new Promise((resolve, reject) => {
    pageSession(project)
      .signOut(
        { signal: AbortSignal.timeout(10_000) },
        {
          beforePublish: (ended) => {
            const work = ended ? fireSignout() : Promise.resolve();
            resolve({ work });
            return work;
          },
        },
      )
      .catch((error: unknown) => {
        reject(
          new ZitadelRuntimeError(
            "E_ZITADEL_SIGN_OUT_FAILED",
            "Sign-out failed. Please try again.",
            {
              cause: error,
            },
          ),
        );
      });
  });
}

/**
 * The revoke whose requests are in flight. Calls made meanwhile share it, so a double click sends
 * one revoke and fires one event. A call made after it sends its own, because the user may have
 * signed in again.
 */
let revoking: Promise<Revoked> | undefined;

/**
 * Where a navigating call will go, and what it waits for first.
 */
type Leaving = { redirectTo: string | undefined; work: Promise<unknown> };

/**
 * The call that navigates: the first one, until every revoke made meanwhile has answered and the
 * work of its listeners is done. A call made meanwhile leaves its `redirectTo` here once its revoke
 * succeeded, and does not wait for any of that work, so it can be awaited from inside it.
 */
let leaving: Leaving | undefined;

/**
 * Returns the revoke that is in flight, or starts one and adds it, with the work of its listeners,
 * to what `first` waits for before it navigates.
 */
function revoke(project: ZitadelProject, first: Leaving): Promise<Revoked> {
  if (!revoking) {
    revoking = endSession(project).finally(() => {
      revoking = undefined;
    });
    first.work = Promise.allSettled([first.work, revoking.then(({ work }) => work)]);
  }
  return revoking;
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

  if (leaving) {
    const first = leaving;
    await revoke(project, first);
    first.redirectTo = redirectTo || first.redirectTo;
    return;
  }

  const first: Leaving = { redirectTo, work: Promise.resolve() };
  leaving = first;
  try {
    await revoke(project, first);
    let work: Promise<unknown>;
    do {
      work = first.work;
      await work;
    } while (work !== first.work);
  } finally {
    leaving = undefined;
  }

  if (first.redirectTo) {
    window.location.href = first.redirectTo;
  }
}
