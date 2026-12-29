import { SIGNED_IN_FLOW_PURPOSES, SIGN_IN_PARAMS } from "@zitadel/api/runtime/sign-in-options";

/**
 * The query parameters that open the sign-in page with work to finish whatever their value is: an
 * authorization request of another application, and a sign-in coming back from an identity provider.
 *
 * A `flow_purpose` counts only for some values, so {@link hasPendingSignIn} checks it on its own.
 *
 * @internal
 */
export const PENDING_SIGN_IN_PARAMS: readonly string[] = ["auth_request", "flow"];

/**
 * Whether any of the queries opens the sign-in page with work to finish.
 *
 * A `flow_purpose` counts when its screen needs a signed-in visitor: `profiling`, `reauth` or
 * `link_account`. Any other purpose is not pending.
 *
 * @param queries - The queries to look in, such as a router's and the page's own. A missing one is skipped.
 * @returns `true` when one of them has `auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`.
 *
 * @example
 * ```ts
 * hasPendingSignIn(new URLSearchParams("flow=abc")); // true
 * ```
 *
 * @internal
 */
export function hasPendingSignIn(...queries: readonly (URLSearchParams | undefined)[]): boolean {
  return queries.some((query) => {
    if (query === undefined) {
      return false;
    }
    const flowPurpose = query.get(SIGN_IN_PARAMS.flowPurpose);
    return (
      PENDING_SIGN_IN_PARAMS.some((param) => {
        return query.has(param);
      }) ||
      SIGNED_IN_FLOW_PURPOSES.some((purpose) => {
        return purpose === flowPurpose;
      })
    );
  });
}
