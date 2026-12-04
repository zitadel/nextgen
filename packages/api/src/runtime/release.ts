/**
 * The header a flow start pins a release with, and every flow response names
 * the release that serves the flow in.
 */
export const RELEASE_HEADER = "X-Zitadel-Release";

/**
 * Whether a request starts a flow (`POST /flows`), the one call a pin rides on.
 *
 * @param method - The HTTP method, in any case.
 * @param path - The path, with or without the API prefix.
 * @returns `true` for a flow start.
 */
export function startsFlow(method: string, path: string): boolean {
  return method.toUpperCase() === "POST" && /(?:^|\/)flows\/?$/.test(path);
}

/**
 * Pins a flow start to `release`, sent as given, unless `headers` already
 * carry a pin, which wins. A blank release pins nothing, and one no header can
 * carry, such as one with a line break, is dropped with a warning so it never
 * fails the flow start.
 *
 * @param headers - The request's headers, changed in place.
 * @param release - The release id the app was built against, or `undefined`.
 */
export function pinRelease(headers: Headers, release: string | undefined): void {
  if (release === undefined || release.trim() === "" || headers.has(RELEASE_HEADER)) {
    return;
  }
  try {
    headers.set(RELEASE_HEADER, release);
  } catch {
    console.warn(
      "[zitadel] The release is not a valid header value, so this flow start goes unpinned.",
    );
  }
}
