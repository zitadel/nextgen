/**
 * The query parameters that open the sign-in page with work to finish: an authorization request of
 * another application, a sign-in coming back from an identity provider, and a screen that an app
 * asked for with `flowPurpose`, such as re-authentication, which a signed-in visitor must reach.
 *
 * @internal
 */
export const PENDING_SIGN_IN_PARAMS: readonly string[] = ["auth_request", "flow", "flow_purpose"];

/**
 * Whether any of the queries carries a parameter that opens the sign-in page with work to finish.
 *
 * @param queries - The queries to look in, such as a router's and the page's own. A missing one is skipped.
 * @returns `true` when one of them has `auth_request`, `flow` or `flow_purpose`.
 *
 * @example
 * ```ts
 * hasPendingSignIn(new URLSearchParams("flow=abc")); // true
 * ```
 *
 * @internal
 */
export function hasPendingSignIn(
  ...queries: readonly ({ has(name: string): boolean } | undefined)[]
): boolean {
  return PENDING_SIGN_IN_PARAMS.some((param) => {
    return queries.some((query) => query?.has(param));
  });
}
