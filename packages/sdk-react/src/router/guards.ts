import {
  guardPath,
  guardRoute,
  type ZitadelGuardChain,
  type ZitadelGuardResult,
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

  /**
   * The pattern of the matched routes without the router's base path, such as `/teams/:team`.
   * React Router before version 8 names it `unstable_pattern` or does not pass it.
   */
  readonly pattern?: string;

  /**
   * The earlier name of `pattern`.
   */
  readonly unstable_pattern?: string;

  /**
   * The values of the pattern's dynamic segments.
   */
  readonly params?: Readonly<Record<string, string | undefined>>;
}

/**
 * The last redirect of these guards. React Router does not tell a loader what led to it, so the
 * guards remember it until the next navigation reaches them, the browser's history entry changes,
 * or the visitor clicks or goes Back or Forward.
 */
interface Redirected {
  /**
   * The chain behind the navigation the redirect started.
   */
  readonly chain: ZitadelGuardChain;

  /**
   * The path of the page it redirected away from.
   */
  readonly from: string;

  /**
   * The path it redirected to, without the router's base path.
   */
  readonly to: string;

  /**
   * The browser's history entry when it was made, which stays until the router commits.
   */
  readonly page: string;

  /**
   * Whether the redirect replaced the history entry.
   */
  readonly replace: boolean;
}

/**
 * The last redirect.
 */
let last: Redirected | undefined;

/**
 * Whether the listeners that forget the last redirect are on the window.
 */
let listening = false;

/**
 * Forgets the last redirect on a click and on Back or Forward, which start something new. A second
 * click while a redirect is still loading would otherwise read as its chain, and so would Back to the
 * entry the redirect was made on. The listeners are added by the first guard that runs, so an app
 * without guards has none.
 */
function forgetOnUserNavigation(): void {
  if (listening) {
    return;
  }
  listening = true;
  for (const type of ["click", "popstate"]) {
    window.addEventListener(
      type,
      () => {
        last = undefined;
      },
      true,
    );
  }
}

/**
 * The browser's history entry. React Router gives every entry it adds a key of its own, so this
 * changes with each navigation it commits, also one to the same URL.
 *
 * @returns The URL and the entry's state.
 */
function entry(): string {
  return `${window.location.href} ${JSON.stringify(window.history.state)}`;
}

/**
 * The path as the router knows it, without its base path. A loader's request carries the base path,
 * and React Router does not tell a loader what it is, so the path is cut to as many segments as the
 * matched pattern has.
 *
 * @param args - The loader's argument.
 * @param pathname - The path of its request.
 * @returns The path without the base path, or `pathname` when the pattern does not tell.
 */
function routerPathname(args: ZitadelLoaderArgs, pathname: string): string {
  const pattern = args.pattern ?? args.unstable_pattern;
  if (pattern === undefined) {
    return pathname;
  }
  let count = 0;
  for (const segment of pattern.split("/")) {
    const name = segment.replace(/^:|\?$/g, "");
    if (segment === "*") {
      count += (args.params?.["*"] ?? "").split("/").filter(Boolean).length;
    } else if (segment.endsWith("?")) {
      // A static optional segment does not say whether the path has it.
      if (!segment.startsWith(":")) {
        return pathname;
      }
      count += args.params?.[name] === undefined ? 0 : 1;
    } else if (segment !== "") {
      count += 1;
    }
  }
  const segments = pathname.split("/").filter(Boolean);
  const path = `/${segments.slice(segments.length - count).join("/")}`;
  if (count === 0) {
    return "/";
  }
  return pathname.endsWith("/") ? `${path}/` : path;
}

/**
 * Whether a visit comes from a redirect: the page it left, or where it led, which carries the
 * router's base path. The base path is taken to be a part of the path of the page left, cut at a
 * `/`.
 *
 * @param visited - The path being visited.
 * @param redirected - The redirect.
 * @returns `true` when the visit belongs to its chain.
 */
function follows(visited: string, redirected: Redirected): boolean {
  const { from, to } = redirected;
  if (visited === from) {
    return true;
  }
  if (!visited.endsWith(to)) {
    return false;
  }
  const base = visited.slice(0, visited.length - to.length);
  return base === "" || base === from || from.startsWith(`${base}/`);
}

/**
 * Takes the redirect a visit comes from. Loaders of nested routes run at the same time and all see
 * it, so it is forgotten only after they started.
 *
 * @param visited - The path being visited.
 * @returns The redirect, if the visit comes from one.
 */
function take(visited: string): Redirected | undefined {
  const redirected = last;
  if (!redirected || redirected.page !== entry() || !follows(visited, redirected)) {
    return undefined;
  }
  queueMicrotask(() => {
    if (last === redirected) {
      last = undefined;
    }
  });
  return redirected;
}

/**
 * Runs a guard for a loader's request.
 *
 * A redirect replaces the history entry when the request is for the page the browser already shows,
 * which is a page load or Back and Forward, so Back does not come to the guarded page again. A link
 * adds an entry.
 *
 * @param args - The loader's argument.
 * @param decide - The shared decision, from what the adapter knows about the navigation.
 * @returns `null` to open the route, or a redirect response.
 */
async function load(
  args: ZitadelLoaderArgs,
  decide: (navigation: {
    url: string;
    href: string;
    chain: ZitadelGuardChain | undefined;
    hashRouting: boolean;
    pageQuery: URLSearchParams | undefined;
  }) => Promise<ZitadelGuardResult>,
): Promise<Response | null> {
  const { request } = args;
  const { pathname, search } = new URL(request.url);
  const href = pathname + search;
  const url = routerPathname(args, pathname) + search;
  const browser = typeof window !== "undefined";
  if (browser) {
    forgetOnUserNavigation();
  }
  const visited = guardPath(url);
  const redirected = browser ? take(visited) : undefined;
  const hash = browser ? window.location.hash : "";
  const hashRouting = hash.startsWith("#/") && window.location.pathname !== pathname;
  const result = await decide({
    url,
    href,
    chain: redirected?.chain,
    hashRouting,
    pageQuery:
      hashRouting && hash.slice(1) === url
        ? new URLSearchParams(window.location.search)
        : undefined,
  });
  if (result.action === "open") {
    return null;
  }
  const headers = new Headers({ Location: result.to });
  if (browser && !request.signal.aborted) {
    const replace =
      redirected?.replace ?? href === window.location.pathname + window.location.search;
    if (replace) {
      headers.set("X-Remix-Replace", "true");
    }
    last = {
      chain: result.chain,
      from: visited,
      to: guardPath(result.to),
      page: entry(),
      replace,
    };
  }
  return new Response(null, { status: 302, headers });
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
 * @param options - Where the sign-in route is, and the account name, screen and team to open it
 *   with, passed on its URL as `account_name`, `flow_purpose` and `team_id`. An invalid
 *   `flowPurpose`, `accountName` or `teamId` is refused and nothing is navigated.
 * @returns A loader that returns `null` to open the route, or a redirect response.
 * @throws {ZitadelRuntimeError} When the session stays unknown after a second read, on a server,
 *   with hash routing, when `loginPath` is not a router path, and when the sign-in route is behind
 *   the guard.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when `flowPurpose` is not a known
 *   purpose, `accountName` has more than 254 characters or a control or bidirectional control
 *   character, or `teamId` has more than 128 characters or a control or bidirectional control
 *   character.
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
  return async (args) => {
    return load(args, (navigation) => {
      return guardRoute("signedIn", { options, ...navigation });
    });
  };
}

/**
 * A route guard for pages that only a signed-out visitor needs, such as the sign-in page.
 *
 * It waits for the session's answer and sends a signed-in visitor to
 * {@link ZitadelSignedOutOptions.redirectTo}. It does not read `next`, which belongs to the sign-in
 * widget. It reads the session again, so a session that ended or began since is seen. If the
 * redirect leads back to the guarded page, the page opens. Everyone else gets the page, including
 * when the read fails twice and during server rendering: a sign-in page must stay reachable when
 * nobody can tell who is signed in. A signed-in visitor also gets the page when its URL carries
 * `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`, because
 * the sign-in component has a request to answer.
 *
 * @param options - Where a signed-in visitor goes.
 * @returns A loader that returns `null` to open the route, or a redirect response.
 * @throws {ZitadelRuntimeError} When `redirectTo` is not a router path.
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
  return async (args) => {
    return load(args, (navigation) => {
      return guardRoute("signedOut", { options, ...navigation });
    });
  };
}
