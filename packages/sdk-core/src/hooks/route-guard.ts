import { ZitadelRuntimeError } from "../runtime-error.js";
import { sameOriginPath } from "../sign-in.js";
import { type ZitadelSessionSnapshot, sessionStore } from "./session-store.js";
import { onPage } from "./store.js";

/**
 * The query parameters that open the sign-in page with work to finish: an authorization request of
 * another application, and a sign-in coming back from an identity provider.
 *
 * @internal
 */
export const PENDING_SIGN_IN_PARAMS: readonly string[] = ["auth_request", "flow"];

/**
 * Whether any of the queries carries a parameter that opens the sign-in page with work to finish.
 *
 * @param queries - The queries to look in, such as a router's and the page's own.
 * @returns `true` when one of them has `auth_request` or `flow`.
 *
 * @example
 * ```ts
 * hasPendingSignIn(new URLSearchParams("flow=abc")); // true
 * ```
 *
 * @internal
 */
export function hasPendingSignIn(...queries: readonly { has(name: string): boolean }[]): boolean {
  return PENDING_SIGN_IN_PARAMS.some((param) => {
    return queries.some((query) => query.has(param));
  });
}

/**
 * What a guard for signed-in pages does with a session answer.
 *
 * - `open`: a user is signed in.
 * - `sign_in`: the visitor is signed out, so send them to the sign-in page.
 * - `unknown`: no answer exists, so neither opening nor redirecting would be right.
 */
export type ZitadelSignedInVerdict = "open" | "sign_in" | "unknown";

/**
 * Decides what a guard for signed-in pages does with a session answer.
 *
 * An answer that carries an error is not a signed-out answer: a failed read keeps the earlier
 * answer, so a visitor who was signed in stays in, and one who never got an answer is not turned
 * away.
 *
 * @param snapshot - The session's newest answer.
 * @returns The verdict.
 *
 * @example
 * ```ts
 * signedInVerdict(snapshot) === "open";
 * ```
 *
 * @internal
 */
export function signedInVerdict(
  snapshot: Pick<ZitadelSessionSnapshot, "status" | "error">,
): ZitadelSignedInVerdict {
  if (snapshot.status === "authenticated") {
    return "open";
  }
  if (snapshot.status === "unauthenticated" && !snapshot.error) {
    return "sign_in";
  }
  return "unknown";
}

/**
 * What a guard for signed-out pages does with a session answer.
 *
 * - `open`: no user is signed in, or the answer is not known, so the page stays reachable.
 * - `leave`: a user is signed in, so send them away from a page they do not need.
 */
export type ZitadelSignedOutVerdict = "open" | "leave";

/**
 * Decides what a guard for signed-out pages does with a session answer.
 *
 * @param snapshot - The session's newest answer.
 * @returns The verdict.
 *
 * @example
 * ```ts
 * signedOutVerdict(snapshot) === "leave";
 * ```
 *
 * @internal
 */
export function signedOutVerdict(
  snapshot: Pick<ZitadelSessionSnapshot, "status" | "error">,
): ZitadelSignedOutVerdict {
  return snapshot.status === "authenticated" && !snapshot.error ? "leave" : "open";
}

/**
 * Whether a guard reads the session once more instead of trusting the answer the store holds.
 *
 * The store keeps its answer for the page's life, but a session can begin or end without a page
 * load. A guard of signed-in pages reads again for a signed-out answer. A guard of signed-out pages
 * reads again for a signed-in answer, and for a signed-out answer too, because the visitor may have
 * signed in since. Neither reads again after a redirect that just read a signed-out answer, because
 * the page it came back to would otherwise loop.
 *
 * @param guard - Which kind of guard asks.
 * @param status - The status of the answer the store holds.
 * @param signedOutBefore - Whether the redirect that led here had just read a signed-out answer.
 * @returns `true` when the guard reads again.
 *
 * @example
 * ```ts
 * rereadsHeldAnswer("signedIn", "unauthenticated", false); // true
 * ```
 *
 * @internal
 */
export function rereadsHeldAnswer(
  guard: "signedIn" | "signedOut",
  status: ZitadelSessionSnapshot["status"],
  signedOutBefore: boolean,
): boolean {
  return guard === "signedIn"
    ? status === "unauthenticated" && !signedOutBefore
    : status === "authenticated" || !signedOutBefore;
}

/**
 * The options of `signedIn()`.
 *
 * @example
 * ```ts
 * const options: ZitadelSignedInOptions = { loginPath: "/sign-in" };
 * ```
 */
export interface ZitadelSignedInOptions {
  /**
   * The path of the app's sign-in route, as a router URL: without the base path, unlike the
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
 * The options of `signedOut()`.
 *
 * @example
 * ```ts
 * const options: ZitadelSignedOutOptions = { redirectTo: "/profile" };
 * ```
 */
export interface ZitadelSignedOutOptions {
  /**
   * Where a signed-in visitor goes instead, as a router URL: without the base path.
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
 * What a route guard does with a navigation.
 *
 * - `open`: the navigation goes on.
 * - `redirect`: the navigation goes to `to`, a router URL without the base path.
 */
export type ZitadelGuardResult = ZitadelGuardOpen | ZitadelGuardRedirect;

/**
 * The navigation goes on.
 */
export interface ZitadelGuardOpen {
  /**
   * The decision.
   */
  readonly action: "open";
}

/**
 * The navigation goes to another router URL.
 */
export interface ZitadelGuardRedirect {
  /**
   * The decision.
   */
  readonly action: "redirect";

  /**
   * Where the navigation goes, as a router URL without the base path.
   */
  readonly to: string;
}

/**
 * A guard call that starts this soon after the same guard redirected was caused by that redirect:
 * a router asks again at once, and a person needs longer to navigate.
 */
const REDIRECT_STREAK_GAP_MS = 500;

/**
 * How many redirects in a row, each asked again at once, make a redirect loop.
 */
const REDIRECT_LOOP_LIMIT = 10;

/**
 * The redirects in a row of one guard with one target.
 */
interface RedirectStreak {
  /**
   * How many redirects the streak holds.
   */
  readonly count: number;

  /**
   * When the last of them was returned to the router, in milliseconds.
   */
  readonly at: number;
}

/**
 * The redirect streak of each guard, by its kind and target, which is how a loop is noticed
 * without knowing the router's base path or its own redirects.
 */
const redirectStreaks = new Map<string, RedirectStreak>();

/**
 * How many redirects in a row a guard has made up to now.
 *
 * @param key - The guard's kind and target.
 * @returns The length of the streak, `0` when the last redirect is not recent.
 */
function redirectsInARow(key: string): number {
  const streak = redirectStreaks.get(key);
  return streak && Date.now() - streak.at < REDIRECT_STREAK_GAP_MS ? streak.count : 0;
}

/**
 * The path of a router URL, without its query, fragment and trailing slashes, so a router that
 * writes the root under a base path as `/app` and not `/app/` still matches `/`.
 *
 * @param url - The router URL.
 * @returns The path.
 */
function pathOf(url: string): string {
  const path = url.split(/[?#]/, 1)[0] ?? "";
  let end = path.length;
  while (end > 0 && path[end - 1] === "/") {
    end -= 1;
  }
  return path.slice(0, end);
}

/**
 * Makes sure that an option is a router path, which starts with a single slash.
 *
 * @param name - The option's name, for the error.
 * @param value - The option's value.
 * @returns The value.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when it is a full URL or `//host`.
 */
function routerPath(name: "loginPath" | "redirectTo", value: string): string {
  if (!value.startsWith("/") || value.startsWith("//")) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NAVIGATION_REFUSED",
      `The guard refused ${name} "${value}": it must be a router path starting with a single "/", such as "/login".`,
    );
  }
  return value;
}

/**
 * Waits for the session's answer, and reads once more when the store's kept answer must not decide
 * this navigation: after a failed read, and when the kept answer is the one that would turn the
 * visitor away, because a session can begin or end without a page load.
 *
 * @param recheck - Whether a kept answer of this status is read again.
 * @returns The answer, which still carries its `error` if the second read failed too.
 */
async function answer(
  recheck: (status: ZitadelSessionSnapshot["status"]) => boolean,
): Promise<ZitadelSessionSnapshot> {
  const store = sessionStore();
  const held = store.getSnapshot().status !== "loading";
  const snapshot = await store.settled();
  if (snapshot.error || (held && recheck(snapshot.status))) {
    return store.refresh();
  }
  return snapshot;
}

/**
 * Decides what a route guard does with a navigation, for every router.
 *
 * `signedIn` lets a signed-in visitor through and redirects a signed-out one to
 * {@link ZitadelSignedInOptions.loginPath} with the page they asked for in `next`, base path
 * included, when that is a path on the app's own origin. `signedOut` redirects a signed-in visitor
 * to {@link ZitadelSignedOutOptions.redirectTo} and lets everyone else through, including when the
 * session cannot be read, so a sign-in page stays reachable. Both read the session once more when
 * the kept answer would turn the visitor away, or when the read failed.
 *
 * The guard runs in the browser only. It throws on a server for `signedIn`, and opens the page for
 * `signedOut`.
 *
 * @param kind - Which guard decides.
 * @param input - The guard's options, and the router URL being visited: path, query and fragment,
 *   with the router's base path.
 * @returns Whether the navigation opens, or where it redirects.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_GUARD_SERVER_RENDER` for `signedIn` on a server,
 *   `E_ZITADEL_GUARD_HASH_ROUTING` when the URL is a fragment, `E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD`
 *   when the sign-in route is behind the guard, and `E_ZITADEL_GUARD_SESSION_UNKNOWN` when the
 *   session stays unknown after a second read.
 *
 * @example
 * ```ts
 * import { guardRoute } from "@zitadel/sdk-core/session";
 *
 * const result = await guardRoute("signedIn", { options: {}, url: "/profile?tab=keys" });
 * // { action: "redirect", to: "/login?next=%2Fprofile%3Ftab%3Dkeys" } for a signed-out visitor
 * ```
 *
 * @internal
 */
export async function guardRoute(
  kind: "signedIn",
  input: { readonly options: ZitadelSignedInOptions; readonly url: string },
): Promise<ZitadelGuardResult>;
export async function guardRoute(
  kind: "signedOut",
  input: { readonly options: ZitadelSignedOutOptions; readonly url: string },
): Promise<ZitadelGuardResult>;
export async function guardRoute(
  kind: "signedIn" | "signedOut",
  input: {
    readonly options: ZitadelSignedInOptions & ZitadelSignedOutOptions;
    readonly url: string;
  },
): Promise<ZitadelGuardResult> {
  const { options, url } = input;
  const server = !onPage();
  if (kind === "signedIn") {
    return decideSignedIn(options, url, server);
  }
  return decideSignedOut(options, url, server);
}

/**
 * The decision of `signedIn`.
 *
 * @param options - The guard's options.
 * @param url - The router URL being visited.
 * @param server - Whether the guard runs on a server.
 * @returns Whether the navigation opens, or where it redirects.
 */
async function decideSignedIn(
  options: ZitadelSignedInOptions,
  url: string,
  server: boolean,
): Promise<ZitadelGuardResult> {
  if (server) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_GUARD_SERVER_RENDER",
      `signedIn() cannot protect "${url}" during server rendering, because the session is read in the browser. Run this route's guard in the browser only, or protect the route on the server.`,
    );
  }
  if (url.startsWith("#")) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_GUARD_HASH_ROUTING",
      "signedIn() does not support hash routing, because <zitadel-login> returns to a path and cannot read a next parameter from the fragment. Use path routing, or write a guard of your own on sessionStore().",
    );
  }
  const loginPath = routerPath("loginPath", options.loginPath ?? "/login");
  const key = `signedIn:${loginPath}`;
  const redirects = redirectsInARow(key);
  const snapshot = await answer((status) => {
    return rereadsHeldAnswer("signedIn", status, false);
  });
  const verdict = signedInVerdict(snapshot);
  if (verdict === "open") {
    return { action: "open" };
  }
  if (verdict === "sign_in") {
    const { origin } = window.location;
    const login = new URL(loginPath, origin);
    if (pathOf(url) === pathOf(login.pathname) || redirects >= REDIRECT_LOOP_LIMIT) {
      redirectStreaks.delete(key);
      throw new ZitadelRuntimeError(
        "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
        `signedIn() sent a signed-out visitor to "${loginPath}" and was asked again for "${url}", so the sign-in route is behind this guard. Move the sign-in route out of the guarded routes, or set loginPath to it.`,
      );
    }
    const next = sameOriginPath(new URL(url, origin), origin);
    if (next !== undefined) {
      login.searchParams.set("next", next);
    }
    redirectStreaks.set(key, { count: redirects + 1, at: Date.now() });
    return { action: "redirect", to: `${login.pathname}${login.search}${login.hash}` };
  }
  throw new ZitadelRuntimeError(
    "E_ZITADEL_GUARD_SESSION_UNKNOWN",
    `signedIn() could not tell whether a user is signed in, so it did not open "${url}"${snapshot.error ? `: ${snapshot.error.message}` : "."}`,
  );
}

/**
 * The decision of `signedOut`.
 *
 * @param options - The guard's options.
 * @param url - The router URL being visited.
 * @param server - Whether the guard runs on a server.
 * @returns Whether the navigation opens, or where it redirects.
 */
async function decideSignedOut(
  options: ZitadelSignedOutOptions,
  url: string,
  server: boolean,
): Promise<ZitadelGuardResult> {
  if (server) {
    return { action: "open" };
  }
  const redirectTo = routerPath("redirectTo", options.redirectTo ?? "/");
  const { origin } = window.location;
  const visited = url.startsWith("#") ? url.slice(1) : url;
  const target = new URL(redirectTo, origin);
  if (
    hasPendingSignIn(new URL(visited, origin).searchParams) ||
    pathOf(visited) === pathOf(target.pathname)
  ) {
    return { action: "open" };
  }
  const key = `signedOut:${redirectTo}`;
  const redirects = redirectsInARow(key);
  if (redirects >= REDIRECT_LOOP_LIMIT) {
    redirectStreaks.delete(key);
    return { action: "open" };
  }
  const snapshot = await answer((status) => {
    return rereadsHeldAnswer("signedOut", status, false);
  });
  if (signedOutVerdict(snapshot) === "leave") {
    redirectStreaks.set(key, { count: redirects + 1, at: Date.now() });
    return { action: "redirect", to: redirectTo };
  }
  return { action: "open" };
}
