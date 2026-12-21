import { SIGNED_IN_FLOW_PURPOSES, SIGN_IN_PARAMS } from "@zitadel/api/runtime/sign-in-options";

/**
 * The query parameters that open the sign-in page with work to finish: an authorization request of
 * another application, a sign-in coming back from an identity provider, and a screen that an app
 * asked for with `flowPurpose` that needs a signed-in visitor: `profiling`, `reauth` or `link_account`.
 * Any other `flow_purpose` is not pending.
 *
 * @internal
 */
export const PENDING_SIGN_IN_PARAMS: readonly string[] = [
  "auth_request",
  "flow",
  SIGN_IN_PARAMS.flowPurpose,
];

/**
 * Whether any of the queries carries a parameter that opens the sign-in page with work to finish.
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
export function hasPendingSignIn(
  ...queries: readonly (
    | { has(name: string): boolean; get?(name: string): string | null }
    | undefined
  )[]
): boolean {
  return PENDING_SIGN_IN_PARAMS.some((param) => {
    return queries.some((query) => {
      if (param !== SIGN_IN_PARAMS.flowPurpose) {
        return query?.has(param);
      }
      if (!query?.has(param)) {
        return false;
      }
      if (!query.get) {
        return true;
      }
      return SIGNED_IN_FLOW_PURPOSES.some((purpose) => purpose === query.get?.(param));
    });
  });
}
