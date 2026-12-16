import { RETURN_PATH_PARAM, safeReturnPath } from "@zitadel/api/runtime/return-path";

export { safeReturnPath };

/**
 * The path the page's `next` query parameter names, when it is a safe one to
 * return to ({@link safeReturnPath}).
 */
export function returnPathFromLocation(): string | undefined {
  if (typeof window === "undefined") return undefined;
  const value = new URLSearchParams(window.location.search).get(RETURN_PATH_PARAM);
  return safeReturnPath(value, window.location.href);
}
