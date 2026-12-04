/**
 * The header a flow start requests a release with, and every flow response names
 * the release that serves the flow in.
 */
export const RELEASE_HEADER = "X-Zitadel-Release";

/**
 * Whether a request starts a flow (`POST /flows`), the one call a requested release rides on.
 *
 * @param method - The HTTP method, in any case.
 * @param path - The path, with or without the API prefix.
 * @returns `true` for a flow start.
 */
export function startsFlow(method: string, path: string): boolean {
  return method.toUpperCase() === "POST" && /(?:^|\/)flows\/?$/.test(path);
}

/**
 * Requests `release` on a flow start, unless `headers` already request one,
 * which wins. Surrounding whitespace is trimmed, as a header value is anyway. A
 * blank release requests nothing, and one with a character outside visible
 * ASCII and the space (`\x20`-`\x7e`), which a runtime may refuse only once
 * the request is sent, is dropped with a warning so it never fails the flow
 * start.
 *
 * @param headers - The request's headers, changed in place.
 * @param release - The release id the app was built against, or `undefined`.
 */
export function requestRelease(headers: Headers, release: string | undefined): void {
  const value = release?.trim();
  if (value === undefined || value === "" || headers.has(RELEASE_HEADER)) {
    return;
  }
  if (!/^[\x20-\x7e]+$/.test(value)) {
    warnUnsendable();
    return;
  }
  try {
    headers.set(RELEASE_HEADER, value);
  } catch {
    warnUnsendable();
  }
}

/** Says, without echoing the value, that a release was dropped. */
function warnUnsendable(): void {
  console.warn(
    "[zitadel] The release is not a valid header value, so this flow start requests no release.",
  );
}
