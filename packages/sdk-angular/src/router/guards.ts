import {
  DOCUMENT,
  HashLocationStrategy,
  isPlatformBrowser,
  Location,
  LocationStrategy,
} from "@angular/common";
import { ErrorHandler, inject, PLATFORM_ID } from "@angular/core";
import {
  type CanActivateChildFn,
  type CanActivateFn,
  RedirectCommand,
  Router,
  type RouterStateSnapshot,
  UrlTree,
} from "@angular/router";
import { ZitadelSessionService } from "../lib/zitadel-session.service.js";
import { ZitadelRuntimeError, type ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

/**
 * A guard that fits both `canActivate` and `canActivateChild`.
 *
 * @param state - The router state the navigation is going to.
 * @returns Whether the navigation may continue, or where it goes instead.
 */
type Guard = (state: RouterStateSnapshot) => Promise<boolean | RedirectCommand>;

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
 * What a navigation knows about the redirects of these guards that led to it.
 */
interface GuardRedirects {
  /**
   * The guards that redirected, by key. A key comes from a guard's kind and target, so a guard that
   * an application builds again on every run is still the same guard.
   */
  readonly guards: ReadonlySet<string>;

  /**
   * Whether the last of them had just read a signed-out answer.
   */
  readonly signedOut: boolean;
}

/**
 * The navigation each router starts for the latest redirect of these guards, and the redirects
 * behind it.
 *
 * The router numbers its navigations and starts a redirect as the next one, and a route's
 * `redirectTo` stays inside that navigation. The number is used instead of the URL tree, which a
 * custom `UrlHandlingStrategy` can replace, and instead of the navigation's `info`, which belongs to
 * the application. The record also holds the serialized target, because another guard of the same
 * route can still turn the redirect into a refusal: only a navigation that starts at that target
 * came from the redirect.
 */
const redirects = new WeakMap<
  Router,
  GuardRedirects & { readonly navigation: number; readonly target: string }
>();

/**
 * The redirects of these guards that led to the navigation that is running.
 *
 * @param router - The application's router.
 * @returns The redirects so far, none for a navigation that no guard here caused.
 */
function redirectsSoFar(router: Router): GuardRedirects {
  const navigation = router.getCurrentNavigation();
  const known = redirects.get(router);
  if (
    known &&
    navigation &&
    known.navigation === navigation.id &&
    known.target === router.serializeUrl(navigation.initialUrl)
  ) {
    return known;
  }
  return { guards: new Set(), signedOut: false };
}

/**
 * A redirect that leaves the history entry to the router, which replaces it for a page load and for
 * Back or Forward, and adds one for a link, so the page the visitor came from stays.
 *
 * The target always reaches the address bar, also when the navigation it replaces asked for
 * `skipLocationChange` or another `browserUrl`: the sign-in widget reads `next` from there.
 *
 * @param router - The application's router.
 * @param asked - The id of the navigation that asked the guard, read before the guard waited.
 *   Nothing is recorded once another navigation has taken over, because the router drops the answer.
 * @param target - Where to go.
 * @param before - The redirects that led here.
 * @param guard - The key of the guard that redirects.
 * @param signedOut - Whether that guard just read a signed-out answer.
 * @returns What the guard returns to the router.
 */
function redirect(
  router: Router,
  asked: number | undefined,
  target: UrlTree,
  before: GuardRedirects,
  guard: string,
  signedOut: boolean,
): RedirectCommand {
  if (asked !== undefined && router.getCurrentNavigation()?.id === asked) {
    redirects.set(router, {
      navigation: asked + 1,
      target: router.serializeUrl(target),
      guards: new Set([...before.guards, guard]),
      signedOut,
    });
  }
  return new RedirectCommand(target, { skipLocationChange: false, browserUrl: undefined });
}

/**
 * Waits for the session's answer, and reads once more when the store's kept answer must not decide
 * this navigation: after a failed read, and when the kept answer is the one that would turn the
 * visitor away, because a session can begin or end without a page load.
 *
 * @param session - The application's session service.
 * @param recheck - Whether a kept answer of this status is read again.
 * @returns The answer, which still carries its `error` if the second read failed too.
 */
async function answer(
  session: ZitadelSessionService,
  recheck: (status: ZitadelSessionSnapshot["status"]) => boolean,
): Promise<ZitadelSessionSnapshot> {
  const held = session.status() !== "loading";
  const snapshot = await session.settled();
  if (snapshot.error || (held && recheck(snapshot.status))) {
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
   * The path of the app's sign-in route, as a router URL: without the base href, unlike the
   * `loginPath` of `signIn()`, which navigates the browser and includes it. It may carry a query of
   * its own.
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
 * The redirect leaves the history entry to the router, so Back returns to the page the visitor
 * came from. A sign-in route that is itself behind this guard, directly or through a route's
 * `redirectTo`, does not open: the guard cancels the navigation and reports the mistake to
 * Angular's `ErrorHandler`. It does not throw there, because the router leaves the error of a
 * navigation that follows a redirect as an unhandled promise rejection. When the read
 * fails, the guard reads once more and, if that fails too, the navigation fails with an error: an
 * unknown session is never treated as signed out, and a visitor who was signed in before the reads
 * started to fail keeps the route. Handle it with the router's
 * `withNavigationErrorHandler` to show your own message: without a handler that redirects, the
 * router puts the last working URL back in the address bar.
 *
 * It runs in the browser only, because the session is read there. An app with server rendering
 * needs Angular's server routing to use it: give every protected route `renderMode: RenderMode.Client` in `app.routes.server.ts`; on a server
 * the guard throws an error that says so. The guard decides what the router shows and protects no
 * data: the API still authorizes every request.
 *
 * It needs path routing. With `withHashLocation()` the page to return to cannot reach the sign-in
 * widget, so the guard throws an error that says so.
 *
 * @param options - Where the sign-in route is.
 * @returns A guard for `canActivate` or `canActivateChild`.
 * @throws {ZitadelRuntimeError} When the session stays unknown after a second read, on a server, and with hash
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
  const guard = `signedIn:${loginPath}`;
  return routeGuard(async (state) => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      throw new ZitadelRuntimeError(
        "E_ZITADEL_GUARD_SERVER_RENDER",
        `signedIn() cannot protect "${state.url}" during server rendering, because the session is read in the browser. Give this route renderMode: RenderMode.Client in app.routes.server.ts. An app without Angular's server routing has to add it, or not server-render this route.`,
      );
    }
    if (inject(LocationStrategy) instanceof HashLocationStrategy) {
      throw new ZitadelRuntimeError(
        "E_ZITADEL_GUARD_HASH_ROUTING",
        "signedIn() does not support hash routing, because <zitadel-auth-login> returns to a path and cannot read a next parameter from the fragment. Use path routing, or write a guard of your own on ZitadelSessionService.",
      );
    }
    const router = inject(Router);
    const location = inject(Location);
    const document = inject(DOCUMENT);
    const errors = inject(ErrorHandler);
    const asked = router.getCurrentNavigation()?.id;
    const before = redirectsSoFar(router);
    const snapshot = await answer(inject(ZitadelSessionService), (status) => {
      return status === "unauthenticated" && !before.signedOut;
    });
    if (snapshot.status === "authenticated") {
      return true;
    }
    if (snapshot.status === "unauthenticated" && !snapshot.error) {
      if (before.guards.has(guard)) {
        errors.handleError(
          new ZitadelRuntimeError(
            "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
            `signedIn() sent a signed-out visitor to "${loginPath}" and was asked again for "${state.url}", so the sign-in route is behind this guard. Move the sign-in route out of the guarded routes, or set loginPath to it.`,
          ),
        );
        return false;
      }
      const login = router.parseUrl(loginPath);
      const target = new UrlTree(
        login.root,
        { ...login.queryParams, ...returnQuery(location, document, state.url) },
        login.fragment,
      );
      return redirect(router, asked, target, before, guard, true);
    }
    throw new ZitadelRuntimeError(
      "E_ZITADEL_GUARD_SESSION_UNKNOWN",
      `signedIn() could not tell whether a user is signed in, so it did not open "${state.url}"${snapshot.error ? `: ${snapshot.error.message}` : "."}`,
    );
  });
}

/**
 * A route guard for pages that only a signed-out visitor needs, such as the sign-in page.
 *
 * It waits for the session's answer and sends a signed-in visitor to
 * {@link ZitadelSignedOutOptions.redirectTo}. It does not read `next`, which belongs to the sign-in
 * widget. It reads again before it turns
 * a visitor away, so an expired session gets the page. If the redirect leads back to the guarded
 * page, for example through a route's `redirectTo`, the page opens. Everyone else gets the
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
  const guard = `signedOut:${redirectTo}`;
  return routeGuard(async (state) => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      return true;
    }
    const router = inject(Router);
    const document = inject(DOCUMENT);
    const hash = inject(LocationStrategy) instanceof HashLocationStrategy;
    const query = state.root.queryParamMap;
    const pageQuery = new URLSearchParams(
      hash && !router.navigated ? document.location.search : "",
    );
    if (PENDING_SIGN_IN_PARAMS.some((param) => query.has(param) || pageQuery.has(param))) {
      return true;
    }
    const asked = router.getCurrentNavigation()?.id;
    const before = redirectsSoFar(router);
    if (before.guards.has(guard)) {
      return true;
    }
    const snapshot = await answer(inject(ZitadelSessionService), (status) => {
      return status === "authenticated" || !before.signedOut;
    });
    if (snapshot.status === "authenticated" && !snapshot.error) {
      return redirect(router, asked, router.parseUrl(redirectTo), before, guard, false);
    }
    return true;
  });
}
