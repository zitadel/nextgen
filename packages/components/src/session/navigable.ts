/**
 * The text a session element shows when it refuses to follow an app-supplied URL.
 */
export const REFUSED_NAVIGATION_MESSAGE =
  "Refused to navigate: the target URL must use http or https.";

/**
 * Tells whether a session element may send the browser to a URL.
 *
 * @remarks
 * Only `http:` and `https:` are allowed, so a `javascript:` or `data:` URL an app passes is never
 * followed. A relative URL resolves against `base` first.
 *
 * @param target - The app-supplied URL.
 * @param base - The URL a relative target resolves against, usually the document's base URI.
 * @returns Whether the target resolves to an `http:` or `https:` URL.
 */
export function isNavigable(target: string, base: string): boolean {
  try {
    const { protocol } = new URL(target, base);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false;
  }
}
