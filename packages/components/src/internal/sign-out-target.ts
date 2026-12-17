/**
 * Shown when a `post-sign-out-url` may not be opened.
 */
export const REFUSED = "Refused to navigate: the target URL must use http or https.";

/**
 * Whether an app-supplied URL may be navigated to.
 *
 * @param target - The URL, resolved against the document base.
 * @returns Whether it is an `http:` or `https:` URL, which rules out `javascript:` and `data:`.
 */
export function isHttpUrl(target: string): boolean {
  return (
    URL.canParse(target, document.baseURI) &&
    /^https?:$/.test(new URL(target, document.baseURI).protocol)
  );
}
