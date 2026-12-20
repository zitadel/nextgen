import {
  guardRoute,
  ZitadelRuntimeError,
  type ZitadelSignedInOptions,
  type ZitadelSignedOutOptions,
} from "@zitadel/sdk-core/session";

/**
 * The part of a Vue Router route location that the guards read.
 *
 * A route location has this property, so `vue-router` stays out of this package's dependencies.
 */
interface ZitadelRouteLocation {
  /**
   * The path of the location, which every route location has. The guard does not read it: it
   * makes the type a shape that a route location fits.
   */
  readonly path: string;

  /**
   * The full URL of the location, with the router's base path. The router sets it on the location
   * a guard receives, but its type for a route's `beforeEnter` leaves it out, so the guard throws
   * when it is missing.
   */
  readonly href?: string;
}

/**
 * The full URL of a route location, with the router's base path.
 *
 * @param to - The location the router passes to a guard.
 * @returns Its `href`.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_CONFIG` when the location has no `href`, because a URL
 *   without the base path would send the visitor back to the wrong page.
 */
function hrefOf(to: ZitadelRouteLocation): string {
  if (to.href === undefined) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_CONFIG",
      "The route guard needs the href of the route location, which this version of the router does not set.",
    );
  }
  return to.href;
}

/**
 * A route guard that lets only a signed-in visitor through.
 *
 * It waits for the session's answer. A signed-out visitor is redirected to
 * {@link ZitadelSignedInOptions.loginPath} with the page they asked for in the `next` query
 * parameter, base path included. `<zitadel-login>` returns there when it has a `postSignInUrl` and
 * the sign-in finishes on the page. When the read fails, the guard reads once more and, if that fails too, the navigation
 * fails with an error: an unknown session is never treated as signed out, and a visitor who was
 * signed in before the reads started to fail keeps the route. A sign-in route that is itself behind
 * this guard does not open: the guard throws an error that says so.
 *
 * It runs in the browser only, because the session is read there, and throws on a server. The guard
 * decides what the router shows and protects no data: the API still authorizes every request.
 *
 * Use path routing; hash routing is not supported.
 *
 * @param options - Where the sign-in route is.
 * @returns A guard for a route's `beforeEnter`. Vue Router does not run it again when only the
 *   route's params or query change.
 * @throws {ZitadelRuntimeError} When the session stays unknown after a second read, on a server,
 *   with hash routing, and when the sign-in route is behind the guard.
 * @example
 * ```ts
 * import { signedIn } from "@zitadel/sdk-vue";
 * import { createRouter, createWebHistory } from "vue-router";
 *
 * export const router = createRouter({
 *   history: createWebHistory(),
 *   routes: [
 *     { path: "/dashboard", component: Dashboard, beforeEnter: signedIn() },
 *     { path: "/admin", component: Admin, beforeEnter: signedIn({ loginPath: "/sign-in" }) },
 *   ],
 * });
 * ```
 */
export function signedIn(
  options: ZitadelSignedInOptions = {},
): (to: ZitadelRouteLocation) => Promise<true | string> {
  return async (to) => {
    const result = await guardRoute("signedIn", { options, url: hrefOf(to) });
    return result.action === "redirect" ? result.to : true;
  };
}

/**
 * A route guard for pages that only a signed-out visitor needs, such as the sign-in page.
 *
 * It waits for the session's answer and sends a signed-in visitor to
 * {@link ZitadelSignedOutOptions.redirectTo}. It does not read `next`, which belongs to the sign-in
 * widget. It reads the session again, so a session that ended or began since is seen. If
 * the redirect leads back to the guarded page, the page opens. Everyone else gets the page,
 * including when the read fails twice and during server rendering: a sign-in page must stay
 * reachable when nobody can tell who is signed in. A signed-in visitor also gets the page when its
 * URL carries `auth_request` or `flow`, because the sign-in component has a request to answer.
 *
 * @param options - Where a signed-in visitor goes.
 * @returns A guard for a route's `beforeEnter`. Vue Router does not run it again when only the
 *   route's params or query change.
 * @example
 * ```ts
 * import { signedOut } from "@zitadel/sdk-vue";
 * import { createRouter, createWebHistory } from "vue-router";
 *
 * export const router = createRouter({
 *   history: createWebHistory(),
 *   routes: [
 *     { path: "/login", component: Login, beforeEnter: signedOut({ redirectTo: "/dashboard" }) },
 *   ],
 * });
 * ```
 */
export function signedOut(
  options: ZitadelSignedOutOptions = {},
): (to: ZitadelRouteLocation) => Promise<true | string> {
  return async (to) => {
    const result = await guardRoute("signedOut", { options, url: hrefOf(to) });
    return result.action === "redirect" ? result.to : true;
  };
}
