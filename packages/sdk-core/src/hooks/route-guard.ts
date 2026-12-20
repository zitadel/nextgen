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

  /**
   * The redirects behind the navigation that `to` starts. The adapter keeps it and passes it back
   * when that navigation asks a guard.
   */
  readonly chain: ZitadelGuardChain;
}

/**
 * The redirects of these guards that led to a navigation.
 */
export interface ZitadelGuardChain {
  /**
   * The guards that redirected, each by its kind and target, so that a guard an application builds
   * again on every run is still the same guard.
   */
  readonly guards: ReadonlySet<string>;

  /**
   * Whether the last of them had just read a signed-out answer.
   */
  readonly signedOut: boolean;
}

/**
 * The session read a guard decides from. A `ZitadelSessionStore` is one.
 */
export interface ZitadelGuardSession {
  /**
   * The answer held now.
   */
  getSnapshot(): Pick<ZitadelSessionSnapshot, "status">;

  /**
   * The newest answer once no read is running.
   */
  settled(): Promise<ZitadelSessionSnapshot>;

  /**
   * Reads the session again.
   */
  refresh(): Promise<ZitadelSessionSnapshot>;
}

/**
 * What a router's adapter tells {@link guardRoute} about one navigation.
 */
export interface ZitadelGuardNavigation {
  /**
   * The URL being visited, as the router knows it: path, query and fragment.
   */
  readonly url: string;

  /**
   * The same URL with the router's base path, which is the page a sign-in returns to. Defaults to
   * `url`.
   */
  readonly href?: string;

  /**
   * The redirects of these guards that led here. Leave it out for a navigation they did not cause.
   */
  readonly chain?: ZitadelGuardChain | undefined;

  /**
   * Whether the router keeps its route in the URL's fragment.
   */
  readonly hashRouting?: boolean;

  /**
   * The query of the page itself, which a hash router's URL does not carry. Pass it for the page
   * load only.
   */
  readonly pageQuery?: URLSearchParams | undefined;

  /**
   * Whether the guard runs on a server. Defaults to whether there is no page.
   */
  readonly server?: boolean;

  /**
   * What an app of this framework does to run the guard in the browser, for the server error.
   */
  readonly serverHint?: string;

  /**
   * Where the session is read. Defaults to the page's session store.
   */
  readonly session?: ZitadelGuardSession;
}

/**
 * The path of a router URL, without its query, fragment and trailing slashes, so `/app/` and `/app`
 * are the same page.
 *
 * @param url - The router URL.
 * @returns The path.
 *
 * @internal
 */
export function guardPath(url: string): string {
  const path = url.split(/[?#]/, 1)[0] ?? "";
  let end = path.length;
  while (end > 0 && path[end - 1] === "/") {
    end -= 1;
  }
  return path.slice(0, end);
}

/**
 * Makes sure that an option is a router path, which starts with a single slash and has no
 * backslash, because a URL parser reads `\` as `/`.
 *
 * @param name - The option's name, for the error.
 * @param value - The option's value.
 * @returns The value.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` when it is anything else.
 */
function routerPath(name: "loginPath" | "redirectTo", value: string): string {
  if (!value.startsWith("/") || value.startsWith("//") || value.includes("\\")) {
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
 * @param session - Where the session is read.
 * @param recheck - Whether a kept answer of this status is read again.
 * @returns The answer, which still carries its `error` if the second read failed too.
 */
async function answer(
  session: ZitadelGuardSession,
  recheck: (status: ZitadelSessionSnapshot["status"]) => boolean,
): Promise<ZitadelSessionSnapshot> {
  const held = session.getSnapshot().status !== "loading";
  const snapshot = await session.settled();
  if (snapshot.error || (held && recheck(snapshot.status))) {
    return session.refresh();
  }
  return snapshot;
}

/**
 * The chain behind a redirect by the guard `key`.
 *
 * @param navigation - The navigation the guard redirects.
 * @param key - The guard's kind and target.
 * @param signedOut - Whether the guard just read a signed-out answer.
 * @returns The chain for the navigation the redirect starts.
 */
function extend(
  navigation: ZitadelGuardNavigation,
  key: string,
  signedOut: boolean,
): ZitadelGuardChain {
  return { guards: new Set([...(navigation.chain?.guards ?? []), key]), signedOut };
}

/**
 * Decides what a route guard does with a navigation, for every router.
 *
 * `signedIn` lets a signed-in visitor through and redirects a signed-out one to
 * {@link ZitadelSignedInOptions.loginPath} with the page they asked for in `next`, base path
 * included, when that is a path on the app's own origin. `signedOut` redirects a signed-in visitor
 * to {@link ZitadelSignedOutOptions.redirectTo} and lets everyone else through, including when the
 * session cannot be read, so a sign-in page stays reachable. Both read the session once more when
 * the read failed. `signedIn` also reads again for a kept signed-out answer, and `signedOut` for any
 * kept answer, except right after a redirect that read a signed-out one.
 *
 * A guard redirects once in a chain of redirects. Asked again, `signedIn` throws, because the
 * sign-in route is behind it, and `signedOut` opens the page.
 *
 * The guard runs in the browser only. It throws on a server for `signedIn`, and opens the page for
 * `signedOut`.
 *
 * @param kind - Which guard decides.
 * @param navigation - The guard's options and what the adapter knows about the navigation.
 * @returns Whether the navigation opens, or where it redirects.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_NAVIGATION_REFUSED` for an option that is not a router
 *   path, `E_ZITADEL_GUARD_SERVER_RENDER` for `signedIn` on a server,
 *   `E_ZITADEL_GUARD_HASH_ROUTING` for `signedIn` with hash routing,
 *   `E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD` when the sign-in route is behind the guard, and
 *   `E_ZITADEL_GUARD_SESSION_UNKNOWN` when the session stays unknown after a second read.
 *
 * @example
 * ```ts
 * import { guardRoute } from "@zitadel/sdk-core/session";
 *
 * const result = await guardRoute("signedIn", { options: {}, url: "/profile?tab=keys" });
 * // { action: "redirect", to: "/login?next=%2Fprofile%3Ftab%3Dkeys", chain } when signed out
 * ```
 *
 * @internal
 */
export async function guardRoute(
  kind: "signedIn",
  navigation: ZitadelGuardNavigation & { readonly options: ZitadelSignedInOptions },
): Promise<ZitadelGuardResult>;
export async function guardRoute(
  kind: "signedOut",
  navigation: ZitadelGuardNavigation & { readonly options: ZitadelSignedOutOptions },
): Promise<ZitadelGuardResult>;
export async function guardRoute(
  kind: "signedIn" | "signedOut",
  navigation: ZitadelGuardNavigation & {
    readonly options: ZitadelSignedInOptions & ZitadelSignedOutOptions;
  },
): Promise<ZitadelGuardResult> {
  return kind === "signedIn" ? decideSignedIn(navigation) : decideSignedOut(navigation);
}

/**
 * The decision of `signedIn`.
 *
 * @param navigation - The guard's options and the navigation.
 * @returns Whether the navigation opens, or where it redirects.
 */
async function decideSignedIn(
  navigation: ZitadelGuardNavigation & { readonly options: ZitadelSignedInOptions },
): Promise<ZitadelGuardResult> {
  const { options, url, chain } = navigation;
  if (navigation.server ?? !onPage()) {
    const hint = navigation.serverHint ?? "Run this route's guard in the browser only";
    throw new ZitadelRuntimeError(
      "E_ZITADEL_GUARD_SERVER_RENDER",
      `signedIn() cannot protect "${url}" during server rendering, because the session is read in the browser. ${hint}, or protect the route on the server.`,
    );
  }
  if (navigation.hashRouting) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_GUARD_HASH_ROUTING",
      "signedIn() does not support hash routing, because the sign-in component returns to a path and cannot read a next parameter from the fragment. Use path routing, or write a guard of your own on sessionStore().",
    );
  }
  const loginPath = routerPath("loginPath", options.loginPath ?? "/login");
  const key = `signedIn:${loginPath}`;
  const snapshot = await answer(navigation.session ?? sessionStore(), (status) => {
    return rereadsHeldAnswer("signedIn", status, chain?.signedOut ?? false);
  });
  const verdict = signedInVerdict(snapshot);
  if (verdict === "open") {
    return { action: "open" };
  }
  if (verdict === "sign_in") {
    const { origin } = window.location;
    const login = new URL(loginPath, origin);
    if (guardPath(url) === guardPath(login.pathname) || chain?.guards.has(key)) {
      throw new ZitadelRuntimeError(
        "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
        `signedIn() sent a signed-out visitor to "${loginPath}" and was asked again for "${url}", so the sign-in route is behind this guard. Move the sign-in route out of the guarded routes, or set loginPath to it.`,
      );
    }
    const page = new URL(navigation.href ?? url, origin);
    if (page.searchParams.has("next")) {
      page.searchParams.delete("next");
    }
    const next = sameOriginPath(page, origin);
    if (next !== undefined) {
      login.searchParams.set("next", next);
    }
    return {
      action: "redirect",
      to: `${login.pathname}${login.search}${login.hash}`,
      chain: extend(navigation, key, true),
    };
  }
  throw new ZitadelRuntimeError(
    "E_ZITADEL_GUARD_SESSION_UNKNOWN",
    `signedIn() could not tell whether a user is signed in, so it did not open "${url}"${snapshot.error ? `: ${snapshot.error.message}` : "."}`,
  );
}

/**
 * The decision of `signedOut`.
 *
 * @param navigation - The guard's options and the navigation.
 * @returns Whether the navigation opens, or where it redirects.
 */
async function decideSignedOut(
  navigation: ZitadelGuardNavigation & { readonly options: ZitadelSignedOutOptions },
): Promise<ZitadelGuardResult> {
  const { options, url, chain } = navigation;
  if (navigation.server ?? !onPage()) {
    return { action: "open" };
  }
  const redirectTo = routerPath("redirectTo", options.redirectTo ?? "/");
  const { origin } = window.location;
  const key = `signedOut:${redirectTo}`;
  if (
    hasPendingSignIn(
      new URL(url, origin).searchParams,
      navigation.pageQuery ?? new URLSearchParams(),
    ) ||
    guardPath(url) === guardPath(new URL(redirectTo, origin).pathname) ||
    chain?.guards.has(key)
  ) {
    return { action: "open" };
  }
  const snapshot = await answer(navigation.session ?? sessionStore(), (status) => {
    return rereadsHeldAnswer("signedOut", status, chain?.signedOut ?? false);
  });
  if (signedOutVerdict(snapshot) === "leave") {
    return { action: "redirect", to: redirectTo, chain: extend(navigation, key, false) };
  }
  return { action: "open" };
}
