import {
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
 * Waits for the session's answer. A failed read is kept by the store, so a navigation that finds one
 * reads once more; otherwise one outage would block the route until a page load.
 *
 * @param session - The application's session service.
 * @returns The answer, which is still `error` if the second read failed too.
 */
async function answer(session: ZitadelSessionService): Promise<ZitadelSessionSnapshot> {
  const snapshot = await session.settled();
  if (snapshot.status === "error") {
    return session.refresh();
  }
  return snapshot;
}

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
 * parameter, base href included, which is where `<zitadel-auth-login>` returns after the sign-in.
 * The redirect replaces the history entry, so Back does not bounce off the guard. When the read
 * fails, the guard reads once more and, if that fails too, the navigation fails with an error: an
 * unknown session is never treated as signed out. Handle it with the router's
 * `withNavigationErrorHandler` to show your own message.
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
    const snapshot = await answer(inject(ZitadelSessionService));
    if (snapshot.status === "authenticated") {
      return true;
    }
    if (snapshot.status === "unauthenticated") {
      const login = router.parseUrl(loginPath);
      const target = new UrlTree(
        login.root,
        { ...login.queryParams, next: location.prepareExternalUrl(state.url) },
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
 * reachable when nobody can tell who is signed in.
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
  return routeGuard(async () => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      return true;
    }
    const router = inject(Router);
    const snapshot = await answer(inject(ZitadelSessionService));
    if (snapshot.status === "authenticated") {
      return new RedirectCommand(router.parseUrl(redirectTo), { replaceUrl: true });
    }
    return true;
  });
}
