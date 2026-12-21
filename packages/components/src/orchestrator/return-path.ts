import { resolveLocalPath } from "@zitadel/api/runtime/redirect";

/**
 * The query parameter a signed-out request for a protected route brings to the
 * login page: every server SDK's middleware sends such a request to its
 * `loginPath` with `?next=<the path it asked for>`.
 */
const RETURN_PATH_PARAM = "next";

/**
 * `value` as a path on `base`'s origin to send the browser to after sign-in,
 * or `undefined` when it is anything else.
 *
 * The value comes from the page URL, so whoever wrote the link chose it, and
 * one that left this origin would make the login page an open redirect. The
 * rule is {@link resolveLocalPath}'s, shared with the SDKs.
 */
export function safeReturnPath(value: string | null | undefined, base: string): string | undefined {
  return resolveLocalPath(value, base);
}

/**
 * The path the page's `next` query parameter names, when it is a safe one to
 * return to ({@link safeReturnPath}).
 */
export function returnPathFromLocation(): string | undefined {
  if (typeof window === "undefined") return undefined;
  const value = new URLSearchParams(window.location.search).get(RETURN_PATH_PARAM);
  return safeReturnPath(value, window.location.href);
}
