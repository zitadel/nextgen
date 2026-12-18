import type { ZitadelSessionSnapshot } from "./session-store.js";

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
