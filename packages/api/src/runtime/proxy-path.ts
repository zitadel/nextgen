/**
 * The proxy path an app uses when it names none.
 */
export const DEFAULT_PROXY_PATH = "/__nextgen";

/**
 * Checks a proxy path that an app passed in and returns it unchanged.
 *
 * An empty path is refused, because it would send requests to the bare API prefix instead of the
 * proxy. Callers that want the default leave the value out before they call this.
 *
 * @param value - The proxy path as passed.
 * @returns The same path.
 * @throws {Error} When the path is empty.
 */
export function parseProxyPath(value: string): string {
  if (value.length === 0) {
    throw new Error(`proxyPath must not be empty; leave it out to use ${DEFAULT_PROXY_PATH}`);
  }
  return value;
}
