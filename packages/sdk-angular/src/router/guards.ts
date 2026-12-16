import {
  DOCUMENT,
  HashLocationStrategy,
  isPlatformBrowser,
  Location,
  LocationStrategy,
} from "@angular/common";
import { inject, PLATFORM_ID } from "@angular/core";
import {
  type CanActivateChildFn,
  type CanActivateFn,
  RedirectCommand,
  Router,
  type RouterStateSnapshot,
  UrlTree,
} from "@angular/router";
import { ZitadelSessionService } from "../lib/zitadel-session.service.js";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

/**
 * A guard that fits both `canActivate` and `canActivateChild`.
 *
 * @param state - The router state the navigation is going to.
 * @returns Whether the navigation may continue, or where it goes instead.
 */
type Guard = (state: RouterStateSnapshot) => Promise<true | RedirectCommand>;

/**
 * Gives a guard the call shape of both router hooks, which pass the state second.
 *
 * @param guard - The decision, from the target state.
 * @returns The function to list in `canActivate` or `canActivateChild`.
 */
function routeGuard(guard: Guard): CanActivateFn & CanActivateChildFn {
  return (_route: unknown, state: RouterStateSnapshot) => {
    return guard(state);
  };
}

/**
 * Waits for the session's answer, and reads once more in the two cases where the store's kept answer
 * must not decide a navigation: a failed read, or one outage would last until a page load, and a
 * signed-out answer from before this navigation, because a visitor can sign in without a page load.
 *
 * @param session - The application's session service.
 * @returns The answer, which still carries its `error` if the second read failed too.
 */
async function answer(session: ZitadelSessionService): Promise<ZitadelSessionSnapshot> {
  const held = session.status() !== "loading";
  const snapshot = await session.settled();
  if (snapshot.error || (held && snapshot.status === "unauthenticated")) {
    return session.refresh();
  }
  return snapshot;
}

/**
 * The query of the sign-in URL that brings the visitor back to a router URL.
 *
 * `Location` adds the base href, and answers with an absolute URL in an app that has none. Only a
 * path on the app's own origin is a place to return to; anything else gets no `next` at all.
 *
 * @param location - The application's location.
 * @param document - The application's document.
 * @param url - The router URL the visitor asked for.
 * @returns `next` with the path, query and fragment to return to, or nothing.
 */
function returnQuery(location: Location, document: Document, url: string): { next?: string } {
  const { origin } = document.location;
  const target = new URL(location.prepareExternalUrl(url), origin);
  if (target.origin !== origin || target.pathname.startsWith("//")) {
    return {};
  }
  return { next: `${target.pathname}${target.search}${target.hash}` };
}

/**
 * Whether a redirect target is the page that was asked for, whatever their queries. Redirecting
 * there would run the same guard again, forever.
 *
 * @param router - The application's router.
 * @param target - Where the guard would redirect to.
 * @param state - The router state the navigation is going to.
 * @returns `true` when both have the same path.
 */
function isRequested(router: Router, target: UrlTree, state: RouterStateSnapshot): boolean {
  const requested = router.parseUrl(state.url);
  return (
    router.serializeUrl(new UrlTree(target.root)) ===
    router.serializeUrl(new UrlTree(requested.root))
  );
}

/**
 * The query parameters that open the sign-in page with work to finish: an authorization request of
 * another application, and a sign-in coming back from an identity provider.
 */
const PENDING_SIGN_IN_PARAMS = ["auth_request", "flow"];

/**
 * The options of {@link signedIn}.
 *
 * @example
 * ```ts
 * const options: ZitadelSignedInOptions = { loginPath: "/sign-in" };
 * ```
 */
export interface ZitadelSignedInOptions {
  /**
   * The path of the app's sign-in route, as a router URL: without the base href. It may carry a
   * query of its own.
   *
   * @defaultValue `"/login"`
   * @example
   * ```ts
   * signedIn({ loginPath: "/sign-in" });
   * ```
   */
  readonly loginPath?: string;
}

/**
 * The options of {@link signedOut}.
 *
 * @example
 * ```ts
 * const options: ZitadelSignedOutOptions = { redirectTo: "/profile" };
 * ```
 */
export interface ZitadelSignedOutOptions {
  /**
   * Where a signed-in visitor goes instead, as a router URL: without the base href.
   *
   * @defaultValue `"/"`
   * @example
   * ```ts
   * signedOut({ redirectTo: "/profile" });
   * ```
   */
  readonly redirectTo?: string;
}

/**
 * A route guard that lets only a signed-in visitor through.
 *
 * It waits for the session's answer. A signed-out visitor is redirected to
 * {@link ZitadelSignedInOptions.loginPath} with the page they asked for in the `next` query
 * parameter, base href included. `<zitadel-auth-login>` returns there when the sign-in finishes on
 * the page, which needs its `postSignInUrl`; a flow that ends in a redirect goes to the flow's own
 * URL instead.
 * The redirect replaces the history entry, so Back does not bounce off the guard. When the read
 * fails, the guard reads once more and, if that fails too, the navigation fails with an error: an
 * unknown session is never treated as signed out, and a visitor who was signed in before the reads
 * started to fail keeps the route. Handle it with the router's
 * `withNavigationErrorHandler` to show your own message: without a handler that redirects, the
 * router puts the last working URL back in the address bar.
 *
 * It runs in the browser only, because the session is read there. In an app with server rendering,
 * give every protected route `renderMode: RenderMode.Client` in `app.routes.server.ts`; on a server
 * the guard throws an error that says so. The guard decides what the router shows and protects no
 * data: the API still authorizes every request.
 *
 * It needs path routing. With `withHashLocation()` the page to return to cannot reach the sign-in
 * widget, so the guard throws an error that says so.
 *
 * @param options - Where the sign-in route is.
 * @returns A guard for `canActivate` or `canActivateChild`.
 * @throws {Error} When the session stays unknown after a second read, on a server, and with hash
 *   routing.
 * @example
 * ```ts
 * import type { Routes } from "@angular/router";
 * import { signedIn } from "@zitadel/sdk-angular/router";
 *
 * export const routes: Routes = [
 *   { path: "profile", component: Profile, canActivate: [signedIn()] },
 *   { path: "admin", canActivateChild: [signedIn({ loginPath: "/sign-in" })], children: [] },
 * ];
 * ```
 */
export function signedIn(options: ZitadelSignedInOptions = {}): CanActivateFn & CanActivateChildFn {
  const loginPath = options.loginPath ?? "/login";
  return routeGuard(async (state) => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      throw new Error(
        `signedIn() cannot protect "${state.url}" during server rendering, because the session is read in the browser. Give this route renderMode: RenderMode.Client in app.routes.server.ts.`,
      );
    }
    if (inject(LocationStrategy) instanceof HashLocationStrategy) {
      throw new Error(
        "signedIn() does not support hash routing, because <zitadel-auth-login> returns to a path and cannot read a next parameter from the fragment. Use path routing, or write a guard of your own on ZitadelSessionService.",
      );
    }
    const router = inject(Router);
    const location = inject(Location);
    const document = inject(DOCUMENT);
    const snapshot = await answer(inject(ZitadelSessionService));
    if (snapshot.status === "authenticated") {
      return true;
    }
    if (snapshot.status === "unauthenticated" && !snapshot.error) {
      const login = router.parseUrl(loginPath);
      if (isRequested(router, login, state)) {
        return true;
      }
      const target = new UrlTree(
        login.root,
        { ...login.queryParams, ...returnQuery(location, document, state.url) },
        login.fragment,
      );
      return new RedirectCommand(target, { replaceUrl: true });
    }
    throw new Error(
      `signedIn() could not tell whether a user is signed in, so it did not open "${state.url}"${snapshot.error ? `: ${snapshot.error.message}` : "."}`,
    );
  });
}

/**
 * A route guard for pages that only a signed-out visitor needs, such as the sign-in page.
 *
 * It waits for the session's answer and sends a signed-in visitor to
 * {@link ZitadelSignedOutOptions.redirectTo}, replacing the history entry. Everyone else gets the
 * page, including when the read fails twice and during server rendering: a sign-in page must stay
 * reachable when nobody can tell who is signed in. A signed-in visitor also gets the page when its
 * URL carries `auth_request` or `flow`, because the sign-in component has a request to answer.
 *
 * @param options - Where a signed-in visitor goes.
 * @returns A guard for `canActivate` or `canActivateChild`.
 * @example
 * ```ts
 * import type { Routes } from "@angular/router";
 * import { signedOut } from "@zitadel/sdk-angular/router";
 *
 * export const routes: Routes = [
 *   { path: "login", component: Login, canActivate: [signedOut({ redirectTo: "/profile" })] },
 * ];
 * ```
 */
export function signedOut(
  options: ZitadelSignedOutOptions = {},
): CanActivateFn & CanActivateChildFn {
  const redirectTo = options.redirectTo ?? "/";
  return routeGuard(async (state) => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      return true;
    }
    const router = inject(Router);
    const query = state.root.queryParamMap;
    if (PENDING_SIGN_IN_PARAMS.some((param) => query.has(param))) {
      return true;
    }
    const snapshot = await answer(inject(ZitadelSessionService));
    if (snapshot.status === "authenticated" && !snapshot.error) {
      const target = router.parseUrl(redirectTo);
      if (isRequested(router, target, state)) {
        return true;
      }
      return new RedirectCommand(target, { replaceUrl: true });
    }
    return true;
  });
}
