import {
  guardRoute,
  type ZitadelSignedInOptions,
  type ZitadelSignedOutOptions,
} from "@zitadel/sdk-core/session";

/**
 * The part of a React Router loader's argument that the guards read.
 *
 * It is the loader's own argument, so `react-router` stays out of this package's dependencies.
 */
interface ZitadelLoaderArgs {
  /**
   * The request of the navigation. Its URL carries the router's base path.
   */
  readonly request: Request;
}

/**
 * A route guard that lets only a signed-in visitor through.
 *
 * It waits for the session's answer. A signed-out visitor is redirected to
 * {@link ZitadelSignedInOptions.loginPath} with the page they asked for in the `next` query
 * parameter, base path included. `<ZitadelLogin>` returns there when it has a `postSignInUrl` and
 * the sign-in finishes on the page. When the read fails, the guard reads once more and, if that fails too, the navigation
 * fails with an error: an unknown session is never treated as signed out, and a visitor who was
 * signed in before the reads started to fail keeps the route. A sign-in route that is itself behind
 * this guard does not open: the guard throws an error that says so.
 *
 * It runs in the browser only, because the session is read there, and throws on a server. In React
 * Router's framework mode a `loader` runs on the server, so use `clientLoader` there, and set
 * `clientLoader.hydrate = true` when the route also has a server `loader`, because React Router
 * skips a `clientLoader` while it hydrates otherwise. The guard
 * decides what the router shows and protects no data: the API still authorizes every request.
 *
 * The page to return to carries its path and query but not its fragment, because a loader's request has none.
 *
 * Use path routing; hash routing is not supported.
 *
 * @param options - Where the sign-in route is.
 * @returns A loader that returns `null` to open the route, or a redirect response.
 * @throws {ZitadelRuntimeError} When the session stays unknown after a second read, on a server,
 *   and when the sign-in route is behind the guard.
 * @example
 * ```tsx
 * import { signedIn } from "@zitadel/sdk-react";
 * import { createBrowserRouter } from "react-router";
 *
 * export const router = createBrowserRouter([
 *   { path: "dashboard", Component: Dashboard, loader: signedIn() },
 *   { path: "admin", Component: Admin, loader: signedIn({ loginPath: "/sign-in" }) },
 * ]);
 * ```
 */
export function signedIn(
  options: ZitadelSignedInOptions = {},
): (args: ZitadelLoaderArgs) => Promise<Response | null> {
  return async ({ request }) => {
    const { pathname, search } = new URL(request.url);
    const result = await guardRoute("signedIn", { options, url: pathname + search });
    return result.action === "redirect"
      ? new Response(null, { status: 302, headers: { Location: result.to } })
      : null;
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
 * @returns A loader that returns `null` to open the route, or a redirect response.
 * @example
 * ```tsx
 * import { signedOut } from "@zitadel/sdk-react";
 * import { createBrowserRouter } from "react-router";
 *
 * export const router = createBrowserRouter([
 *   { path: "login", Component: Login, loader: signedOut({ redirectTo: "/dashboard" }) },
 * ]);
 * ```
 */
export function signedOut(
  options: ZitadelSignedOutOptions = {},
): (args: ZitadelLoaderArgs) => Promise<Response | null> {
  return async ({ request }) => {
    const { pathname, search } = new URL(request.url);
    const result = await guardRoute("signedOut", { options, url: pathname + search });
    return result.action === "redirect"
      ? new Response(null, { status: 302, headers: { Location: result.to } })
      : null;
  };
}
