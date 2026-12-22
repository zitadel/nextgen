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
} from "@angular/router";
import { ZitadelSessionService } from "../lib/zitadel-session.service.js";
import {
  guardRoute,
  type ZitadelGuardChain,
  type ZitadelGuardSession,
  ZitadelRuntimeError,
  type ZitadelSignedInOptions,
  type ZitadelSignedOutOptions,
} from "@zitadel/sdk-core/session";

export type { ZitadelSignedInOptions, ZitadelSignedOutOptions };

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
  ZitadelGuardChain & { readonly navigation: number; readonly target: string }
>();

/**
 * The redirects of these guards that led to the navigation that is running.
 *
 * @param router - The application's router.
 * @returns The redirects so far, none for a navigation that no guard here caused.
 */
function redirectsSoFar(router: Router): ZitadelGuardChain | undefined {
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
  return undefined;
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
 * @param to - Where to go, as a router URL.
 * @param chain - The redirects behind the navigation the redirect starts.
 * @returns What the guard returns to the router.
 */
function redirect(
  router: Router,
  asked: number | undefined,
  to: string,
  chain: ZitadelGuardChain,
): RedirectCommand {
  const target = router.parseUrl(to);
  if (asked !== undefined && router.getCurrentNavigation()?.id === asked) {
    redirects.set(router, {
      ...chain,
      navigation: asked + 1,
      target: router.serializeUrl(target),
    });
  }
  return new RedirectCommand(target, { skipLocationChange: false, browserUrl: undefined });
}

/**
 * The application's session service as the shared decision reads it.
 *
 * @param service - The session service.
 * @returns The read.
 */
function sessionOf(service: ZitadelSessionService): ZitadelGuardSession {
  return {
    getSnapshot: () => {
      return { status: service.status() };
    },
    settled: () => {
      return service.settled();
    },
    refresh: () => {
      return service.refresh();
    },
  };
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
 * Use path routing; hash routing is not supported. With `withHashLocation()` the page to return to cannot reach the sign-in
 * widget, so the guard throws an error that says so.
 *
 * @param options - Where the sign-in route is, and the account name, screen and team to open it
 *   with, passed on its URL as `account_name`, `flow_purpose` and `team_id`. An invalid
 *   `flowPurpose`, `accountName` or `teamId` is refused and nothing is navigated.
 * @returns A guard for `canActivate` or `canActivateChild`.
 * @throws {ZitadelRuntimeError} When the session stays unknown after a second read, on a server, and with hash
 *   routing.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 *   purpose or `accountName` is too long or holds a control character.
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
  return routeGuard(async (state) => {
    const server = !isPlatformBrowser(inject(PLATFORM_ID));
    const router = inject(Router);
    const location = inject(Location);
    const errors = inject(ErrorHandler);
    const asked = router.getCurrentNavigation()?.id;
    try {
      const result = await guardRoute("signedIn", {
        options,
        url: state.url,
        href: location.prepareExternalUrl(state.url),
        chain: redirectsSoFar(router),
        hashRouting: inject(LocationStrategy) instanceof HashLocationStrategy,
        server,
        serverHint:
          "Give this route renderMode: RenderMode.Client in app.routes.server.ts. An app without Angular's server routing has to add it",
        session: sessionOf(inject(ZitadelSessionService)),
      });
      return result.action === "open" ? true : redirect(router, asked, result.to, result.chain);
    } catch (error) {
      if (
        error instanceof ZitadelRuntimeError &&
        (error.code === "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD" ||
          error.code === "E_ZITADEL_NAVIGATION_REFUSED")
      ) {
        errors.handleError(error);
        return false;
      }
      throw error;
    }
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
 * URL carries `auth_request`, `flow` or `flow_purpose`, because the sign-in component has a request
 * to answer.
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
  return routeGuard(async (state) => {
    if (!isPlatformBrowser(inject(PLATFORM_ID))) {
      return true;
    }
    const router = inject(Router);
    const location = inject(Location);
    const document = inject(DOCUMENT);
    const hashRouting = inject(LocationStrategy) instanceof HashLocationStrategy;
    const asked = router.getCurrentNavigation()?.id;
    const result = await guardRoute("signedOut", {
      options,
      url: state.url,
      href: location.prepareExternalUrl(state.url),
      chain: redirectsSoFar(router),
      hashRouting,
      pageQuery:
        hashRouting && !router.navigated
          ? new URLSearchParams(document.location.search)
          : undefined,
      server: false,
      session: sessionOf(inject(ZitadelSessionService)),
    });
    return result.action === "open" ? true : redirect(router, asked, result.to, result.chain);
  });
}
