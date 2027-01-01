/**
 * The query parameters that open the sign-in page with work to finish: an authorization request of
 * another application, and a sign-in coming back from an identity provider.
 *
 * @internal
 */
export const PENDING_SIGN_IN_PARAMS: readonly string[] = ["auth_request", "sign_in"];

/**
 * Whether any of the queries opens the sign-in page with work to finish.
 *
 * @param queries - The queries to look in, such as a router's and the page's own. A missing one is skipped.
 * @returns `true` when one of them has `auth_request` or `sign_in`.
 *
 * @example
 * ```ts
 * hasPendingSignIn(new URLSearchParams("sign_in=att_123")); // true
 * ```
 *
 * @internal
 */
export function hasPendingSignIn(...queries: readonly (URLSearchParams | undefined)[]): boolean {
  return queries.some((query) => {
    return PENDING_SIGN_IN_PARAMS.some((param) => {
      return query?.has(param) === true;
    });
  });
}
